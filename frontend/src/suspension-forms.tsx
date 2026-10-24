import { useState, type FormEvent } from 'react';
import { type DeskVisit, type Suspension } from './api';
import { Feedback } from './mutation-feedback';
import {
  format,
  localNow,
  methods,
  stamp,
  statusText,
  today,
} from './workflow-display';
import { useMutation } from './workflow-mutation';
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
