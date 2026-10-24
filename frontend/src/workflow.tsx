import { useRef, useState, type FormEvent } from 'react';
import {
  api,
  APIError,
  type Detail,
  type Receipt,
  type DeskVisit,
  type FieldVisit,
  type Suspension,
} from './api';
import { useSession } from './session';

export const localNow = () =>
  new Date(Date.now() + 9 * 60 * 60 * 1000).toISOString().slice(0, -1);
// getRandomValues is available on LAN HTTP; randomUUID requires a secure context.
const newKey = () =>
  Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) =>
    b.toString(16).padStart(2, '0'),
  ).join('');
const today = () => localNow().slice(0, 10);
const stamp = (v: string) => new Date(v + '+09:00').toISOString();
const reasonLabels: Record<string, string> = {
  not_present: '対象のごみがない',
  sorting: '分別不備',
  hazard: '危険物の疑い',
  inaccessible: '接近不可',
  other: 'その他',
  weather: '天候',
  route: '経路上の問題',
  suspension: '確定した休止',
};
const methods = [
  ['phone', '電話'],
  ['in_person', '対面'],
  ['paper', '紙'],
];
const format = (v: string) =>
  new Date(v).toLocaleString('ja-JP', { timeZone: 'Asia/Tokyo' });
export const statusText = {
  pending: '窓口で確認中',
  applied: '休止確定',
  rejected: '休止を適用せず',
};
export function useMutation() {
  const session = useSession();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [errorStatus, setErrorStatus] = useState<number | null>(null);
  const lock = useRef(false);
  const retry = useRef(new Map<string, string>());
  async function send(
    path: string,
    method: string,
    body: unknown,
    idempotent = false,
  ) {
    if (lock.current) return null;
    lock.current = true;
    setBusy(true);
    setError('');
    setErrorStatus(null);
    setSuccess('');
    try {
      const json = JSON.stringify(body);
      const identity = JSON.stringify([method, path, json]);
      if (idempotent && !retry.current.has(identity))
        retry.current.set(identity, newKey());
      const result = await api<Detail<Receipt>>(path, {
        method,
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': session.csrf_token,
          ...(idempotent
            ? { 'Idempotency-Key': retry.current.get(identity)! }
            : {}),
        },
        body: json,
      });
      retry.current.delete(identity);
      setSuccess('保存しました。');
      return result.data;
    } catch (e) {
      setErrorStatus(e instanceof APIError ? e.status : null);
      setError(
        e instanceof Error
          ? e.message
          : '保存できませんでした。入力を保持しています。',
      );
      return null;
    } finally {
      lock.current = false;
      setBusy(false);
    }
  }
  return { busy, error, errorStatus, success, send };
}
function Feedback({ m }: { m: ReturnType<typeof useMutation> }) {
  return (
    <div aria-live="polite">
      {m.error && (
        <p role="alert" className="error">
          {m.error}{' '}
          入力は保持しています。内容と最新状態を確認して再送してください。
        </p>
      )}
      {m.success && <p className="notice">{m.success}</p>}
    </div>
  );
}
export function SuspendForm({
  household,
  visits,
}: {
  household: number;
  visits: DeskVisit[];
}) {
  const [visit, setVisit] = useState('');
  const [type, setType] = useState('resident');
  const [name, setName] = useState('');
  const [method, setMethod] = useState('phone');
  const [received, setReceived] = useState(localNow);
  const m = useMutation();
  const eligible = visits.filter(
    (v) =>
      v.visit_date > today() &&
      !v.result &&
      v.schedule_status === 'scheduled' &&
      v.pending_suspension_ids.length === 0,
  );
  async function submit(e: FormEvent) {
    e.preventDefault();
    const saved = await m.send(
      `/households/${household}/suspensions`,
      'POST',
      {
        visit_id: Number(visit),
        requester_type: type,
        requester_name: name,
        received_method: method,
        received_at: stamp(received),
      },
      true,
    );
    if (saved) location.href = `/desk?suspension=${saved.id}`;
  }
  return (
    <section className="source">
      <h2>未来の訪問を1回休む</h2>
      <p>
        受付だけでは休止になりません。判断と本人への結果連絡まで記録します。
      </p>
      {eligible.length === 0 ? (
        <p>受付できる未来の訪問はありません。</p>
      ) : (
        <form onSubmit={(e) => void submit(e)}>
          <label>
            対象の訪問
            <select
              required
              value={visit}
              onChange={(e) => setVisit(e.target.value)}
            >
              <option value="">訪問日を選択</option>
              {eligible.map((v) => (
                <option key={v.id} value={v.id}>
                  {v.visit_date} · {v.category_label || v.waste_type}
                </option>
              ))}
            </select>
          </label>
          <label>
            申し出た人
            <select value={type} onChange={(e) => setType(e.target.value)}>
              <option value="resident">本人</option>
              <option value="proxy">代理の方</option>
            </select>
          </label>
          {type === 'proxy' && (
            <label>
              申出者名
              <input
                required
                maxLength={100}
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            </label>
          )}
          <label>
            受付方法
            <select value={method} onChange={(e) => setMethod(e.target.value)}>
              {methods.map(([v, l]) => (
                <option key={v} value={v}>
                  {l}
                </option>
              ))}
            </select>
          </label>
          <label>
            受付日時（日本時間）
            <input
              type="datetime-local"
              step="0.001"
              required
              value={received}
              onChange={(e) => setReceived(e.target.value)}
            />
          </label>
          <Feedback m={m} />
          <button disabled={m.busy || !visit}>
            {m.busy ? '保存中…' : '休止の申し出を受け付ける'}
          </button>
        </form>
      )}
    </section>
  );
}
export function DecisionForm({
  s,
  onSaved,
}: {
  s: Suspension;
  onSaved: () => void;
}) {
  const [decision, setDecision] = useState('applied');
  const [evidence, setEvidence] = useState('');
  const [note, setNote] = useState('');
  const [reason, setReason] = useState('');
  const m = useMutation();
  async function submit(e: FormEvent) {
    e.preventDefault();
    const saved = await m.send(`/suspensions/${s.id}`, 'PATCH', {
      status: decision,
      expected_version: s.version,
      evidence_type: decision === 'applied' ? evidence : '',
      evidence_note: decision === 'applied' ? note : '',
      rejection_reason: decision === 'rejected' ? reason : '',
    });
    if (saved) onSaved();
  }
  return (
    <form onSubmit={(e) => void submit(e)}>
      <h2>休止を判断する</h2>
      {s.visit_date <= today() && (
        <p className="warning">
          対象日を迎えています。休止を適用せず、理由付きの却下と結果連絡を行ってください。
        </p>
      )}
      <label>
        判断
        <select value={decision} onChange={(e) => setDecision(e.target.value)}>
          <option value="applied">対象1回に休止を適用</option>
          <option value="rejected">却下（休止を適用しない）</option>
        </select>
      </label>
      {decision === 'applied' ? (
        <>
          <label>
            本人意思の確認根拠
            <select
              required
              value={evidence}
              onChange={(e) => setEvidence(e.target.value)}
            >
              <option value="">選択してください</option>
              <option value="resident_confirmed">本人に確認済み</option>
              <option value="authorized_helper">事前合意した代理連絡</option>
            </select>
          </label>
          <label>
            確認根拠の記録
            {evidence === 'authorized_helper' ? '（必須）' : '（任意）'}
            <textarea
              maxLength={1000}
              required={evidence === 'authorized_helper'}
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
          </label>
        </>
      ) : (
        <label>
          却下理由
          <textarea
            required
            maxLength={1000}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
          />
        </label>
      )}
      <Feedback m={m} />
      <button disabled={m.busy}>{m.busy ? '保存中…' : '判断を確定する'}</button>
    </form>
  );
}
export function NoticeForm({
  s,
  onSaved,
}: {
  s: Suspension;
  onSaved: () => void;
}) {
  const [recipient, setRecipient] = useState('本人');
  const [method, setMethod] = useState('phone');
  const [outcome, setOutcome] = useState('undelivered');
  const [confirmed, setConfirmed] = useState(false);
  const [at, setAt] = useState(localNow);
  const m = useMutation();
  async function submit(e: FormEvent) {
    e.preventDefault();
    const saved = await m.send(
      `/suspensions/${s.id}/notices`,
      'POST',
      {
        recipient,
        method,
        outcome,
        delivery_confirmed: outcome === 'delivered' && confirmed,
        contacted_at: stamp(at),
      },
      true,
    );
    if (saved) {
      setAt(localNow());
      onSaved();
    }
  }
  return (
    <form onSubmit={(e) => void submit(e)}>
      <h2>本人への結果連絡</h2>
      <label>
        実際の連絡相手
        <input
          required
          maxLength={100}
          value={recipient}
          onChange={(e) => setRecipient(e.target.value)}
        />
      </label>
      <label>
        方法
        <select value={method} onChange={(e) => setMethod(e.target.value)}>
          {methods.map(([v, l]) => (
            <option key={v} value={v}>
              {l}
            </option>
          ))}
        </select>
      </label>
      <label>
        結果
        <select
          value={outcome}
          onChange={(e) => {
            setOutcome(e.target.value);
            setConfirmed(false);
          }}
        >
          <option value="undelivered">未伝達</option>
          <option value="delivered">伝達確認済み</option>
        </select>
      </label>
      {outcome === 'delivered' && (
        <label className="check">
          <input
            type="checkbox"
            required
            checked={confirmed}
            onChange={(e) => setConfirmed(e.target.checked)}
          />
          本人または事前に了解された相手に結果が伝わったことを確認した
        </label>
      )}
      <p className="muted">
        紙の作成・発送だけでは伝達済みにしません。この操作から電話・郵送は行われません。
      </p>
      <label>
        実際の連絡日時（日本時間）
        <input
          type="datetime-local"
          step="0.001"
          required
          value={at}
          onChange={(e) => setAt(e.target.value)}
        />
      </label>
      <Feedback m={m} />
      <button disabled={m.busy}>
        {m.busy ? '保存中…' : '連絡結果を記録する'}
      </button>
    </form>
  );
}
export function SuspensionInfo({ s }: { s: Suspension }) {
  return (
    <>
      <h1>{s.label}の休止申請</h1>
      <p>
        対象日：{s.visit_date} · {statusText[s.status]}
      </p>
      <dl>
        <div>
          <dt>申出者</dt>
          <dd>
            {s.requester_type === 'resident'
              ? '本人'
              : `代理：${s.requester_name}`}
          </dd>
        </div>
        <div>
          <dt>受付</dt>
          <dd>{format(s.received_at)}（日本時間）</dd>
        </div>
        {s.decided_at && (
          <div>
            <dt>判断日時</dt>
            <dd>{format(s.decided_at)}</dd>
          </div>
        )}
        {s.rejection_reason && (
          <div>
            <dt>却下理由</dt>
            <dd>{s.rejection_reason}</dd>
          </div>
        )}
        {s.evidence_note && (
          <div>
            <dt>確認根拠</dt>
            <dd>{s.evidence_note}</dd>
          </div>
        )}
      </dl>
      <h2>これまでの結果連絡</h2>
      {s.notices.length ? (
        s.notices.map((n) => (
          <p key={n.id}>
            {format(n.contacted_at)} · {n.recipient} ·{' '}
            {n.outcome === 'delivered' ? '伝達確認済み' : '未伝達'}
          </p>
        ))
      ) : (
        <p>連絡記録はありません。</p>
      )}
    </>
  );
}
export function ReportForm({
  v,
  onSaved,
}: {
  v: FieldVisit;
  onSaved: () => void;
}) {
  const [result, setResult] = useState('');
  const [at, setAt] = useState(v.visit_date === today() ? localNow() : '');
  const [reason, setReason] = useState('');
  const [note, setNote] = useState('');
  const [request, setRequest] = useState(false);
  const m = useMutation();
  if (v.result)
    return (
      <section className="source">
        <h2>保存済みの報告</h2>
        <p>{v.report?.note}</p>
        <p>{v.report?.reason ? reasonLabels[v.report.reason] : ''}</p>
        {v.report?.performed_at && (
          <p>実施日時：{format(v.report.performed_at)}（日本時間）</p>
        )}
        {v.report && (
          <p>登録日時：{format(v.report.reported_at)}（日本時間）</p>
        )}
        <p>
          この訪問の報告は登録済みです。訂正・同日の再訪問は今後の対応範囲です。
        </p>
      </section>
    );
  if (v.visit_date > today())
    return <p>未来日の実績は登録できません。訪問日以降に報告してください。</p>;
  const need =
    result === 'unable_to_collect' ||
    (result === 'no_waste' && v.no_waste_action === 'contact_desk') ||
    (result === 'not_visited' && reason !== 'suspension');
  const reasons =
    result === 'unable_to_collect'
      ? [
          ['sorting', '分別不備'],
          ['hazard', '危険物の疑い'],
          ['inaccessible', '接近不可'],
          ['other', 'その他'],
        ]
      : [
          ['weather', '天候'],
          ['route', '経路上の問題'],
          ...(v.schedule_status === 'suspended'
            ? [['suspension', '確定した休止']]
            : []),
          ['other', 'その他'],
        ];
  async function submit(e: FormEvent) {
    e.preventDefault();
    const saved = await m.send(`/visits/${v.id}/report`, 'PUT', {
      result,
      performed_at: result === 'not_visited' ? null : stamp(at),
      reason:
        result === 'no_waste'
          ? 'not_present'
          : result === 'collected'
            ? ''
            : reason,
      note,
      request_followup: need || request,
    });
    if (saved) onSaved();
  }
  return (
    <section className="source">
      <h2>収集結果を報告</h2>
      <div className="result-options">
        {[
          ['collected', '収集済み'],
          ['no_waste', 'ごみなし'],
          ['unable_to_collect', '収集できず'],
          ['not_visited', '未訪問'],
        ].map(([value, label]) => (
          <button
            key={value}
            aria-pressed={result === value}
            onClick={() => {
              setResult(value);
              setReason('');
            }}
            disabled={m.busy}
          >
            {label}
          </button>
        ))}
      </div>
      {result && (
        <form onSubmit={(e) => void submit(e)}>
          {result !== 'not_visited' && (
            <label>
              実施日時（日本時間・訪問日と同日）
              <input
                type="datetime-local"
                step="0.001"
                required
                value={at}
                onChange={(e) => setAt(e.target.value)}
              />
            </label>
          )}
          {(result === 'unable_to_collect' || result === 'not_visited') && (
            <label>
              理由
              <select
                required
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              >
                <option value="">選択してください</option>
                {reasons.map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </select>
            </label>
          )}
          <label>
            状況メモ
            {result === 'unable_to_collect' ||
            (result === 'not_visited' && reason !== 'suspension')
              ? '（必須）'
              : '（任意）'}
            <textarea
              maxLength={1000}
              required={
                result === 'unable_to_collect' ||
                (result === 'not_visited' && reason !== 'suspension')
              }
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
          </label>
          <label className="check">
            <input
              type="checkbox"
              checked={need || request}
              disabled={need}
              onChange={(e) => setRequest(e.target.checked)}
            />
            窓口へ確認を依頼する{need ? '（この結果・世帯方針では必須）' : ''}
          </label>
          {v.schedule_status === 'suspended' && result !== 'not_visited' && (
            <p className="warning">
              休止予定と実訪問の両方を保存し、窓口の確認案件を作成します。
            </p>
          )}
          <Feedback m={m} />
          <button className="primary" disabled={m.busy}>
            {m.busy ? '保存中…' : '内容を確認して送信'}
          </button>
        </form>
      )}
    </section>
  );
}
