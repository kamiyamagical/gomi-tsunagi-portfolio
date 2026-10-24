import { useEffect, useState, type FormEvent } from 'react';
import type { Case, Detail, List, CaseState } from './api';
import { useRemote, RemoteStatus } from './remote';
import { useMutation } from './workflow';
const fmt = (s: string) =>
  new Date(s).toLocaleString('ja-JP', { timeZone: 'Asia/Tokyo' });
export const localDeadline = (s: string) =>
  new Date(new Date(s).getTime() + 9 * 3600000).toISOString().slice(0, 16);
const queues: Record<string, string> = {
  all: '未解決すべて',
  unassigned: '未担当',
  mine: '自分の担当',
  incoming: '自分への引継ぎ',
  overdue: '期限超過',
  needs_reassignment: '担当の見直しが必要',
};
const labels: Record<string, string> = {
  claim: '自分が引き受ける',
  progress: '経過と次の行動を記録',
  handover: '引継ぎを依頼',
  accept: '引継ぎを受ける',
  decline: '引継ぎを辞退',
  cancel: '引継ぎ依頼を取り消す',
  takeover: '代理で引き受ける',
  close: '確認結果を記録して完了',
};
const events: Record<string, string> = {
  created: '確認案件を起票',
  claimed: '担当を引受',
  progress_recorded: '経過を記録',
  handover_requested: '引継ぎを依頼',
  handover_accepted: '引継ぎを受諾',
  handover_declined: '引継ぎを辞退',
  handover_cancelled: '引継ぎを取消',
  taken_over: '代理で引受',
  closed: '確認結果を記録して完了',
};
const results: Record<string, string> = {
  collected: '収集済み',
  no_waste: 'ごみなし',
  unable_to_collect: '収集できず',
  not_visited: '未訪問',
};
const reasons: Record<string, string> = {
  not_present: '対象のごみがない',
  sorting: '分別不備',
  hazard: '危険物の疑い',
  inaccessible: '接近不可',
  other: 'その他',
  weather: '天候',
  route: '経路上の問題',
  suspension: '確定した休止',
};
export function CaseQueues({ counts }: { counts?: Record<string, number> }) {
  return (
    <nav className="case-queues" aria-label="確認案件の絞込み">
      {Object.entries(queues).map(([k, v]) => (
        <a key={k} href={`/desk?cases=open&queue=${k}`}>
          {v}
          {counts && ` (${counts[k] ?? 0})`}
        </a>
      ))}
      <p className="muted">
        内訳は重複します。期限の表示は取得時点の情報です。
      </p>
    </nav>
  );
}
function CaseSummary({ c }: { c: Case }) {
  return (
    <>
      <p>
        <span className="badge">
          {c.status === 'closed'
            ? '確認結果を記録済み'
            : c.owner_id
              ? '対応中'
              : '未担当'}
        </span>
        {c.is_overdue && <span className="badge attention">期限超過</span>}
      </p>
      <dl>
        <div>
          <dt>窓口担当</dt>
          <dd>
            {c.owner_name ||
              (c.status === 'closed' ? '担当の記録なし' : '未担当')}
            {c.status === 'open' &&
              c.owner_id &&
              !c.owner_available &&
              '（担当の見直しが必要）'}
          </dd>
        </div>
        <div>
          <dt>{c.status === 'closed' ? '完了前の次の行動' : '次の行動'}</dt>
          <dd>{c.next_action || '未設定'}</dd>
        </div>
        <div>
          <dt>
            {c.status === 'closed'
              ? '完了前の対応期限（日本時間）'
              : '対応期限（日本時間）'}
          </dt>
          <dd>{c.due_at ? fmt(c.due_at) : '未設定'}</dd>
        </div>
      </dl>
      {c.handover_to && (
        <p className="notice">
          {c.handover_name}への引継ぎ受諾待ち。受諾までは{c.owner_name}
          が担当です。
          {!c.handover_target_available && '引継ぎ先は現在利用できません。'}
          <br />
          {c.handover_reason}
        </p>
      )}
    </>
  );
}
export function CasesPage({
  status,
  queue,
}: {
  status: string;
  queue: string;
}) {
  const remote = useRemote<List<Case> & { counts: Record<string, number> }>(
    `/followup-cases?status=${status === 'closed' ? 'closed' : 'open'}&queue=${encodeURIComponent(queue)}`,
  );
  return (
    <>
      <a href="/desk">← 窓口ホーム</a>
      <h1>確認案件</h1>
      <CaseQueues counts={remote.data?.counts} />
      <a href="/desk?cases=closed">確認結果を記録済み</a>
      <h2>
        {status === 'closed'
          ? '確認結果を記録済み'
          : queues[queue] || '確認案件'}
      </h2>
      <RemoteStatus remote={remote} />
      {remote.data?.items.length === 0 && <p>対象の案件はありません。</p>}
      {remote.data?.items.map((c) => (
        <article className="card" id={`case-${c.id}`} key={c.id}>
          <h3>
            <a href={`/desk?case=${c.id}`}>
              {c.label} · {c.visit_date} · 案件{c.id}
            </a>
          </h3>
          <p>現場報告：{results[c.result]}</p>
          <CaseSummary c={c} />
          {c.created_at && (
            <p className="muted">
              起票：{fmt(c.created_at)}（日本時間）
              {c.status === 'open' &&
                remote.data &&
                ` ／ 取得時点で${Math.max(0, Math.floor((Date.parse(remote.data.fetched_at) - Date.parse(c.created_at)) / 3600000))}時間経過`}
            </p>
          )}
        </article>
      ))}
    </>
  );
}
export function CasePage({ id }: { id: string }) {
  const remote = useRemote<Detail<Case>>(
    `/followup-cases/${encodeURIComponent(id)}`,
  );
  return (
    <>
      <a href="/desk?cases=open">← 確認案件一覧</a>
      <h1>確認案件の詳細</h1>
      <RemoteStatus remote={remote} />
      {remote.data && (
        <CaseForm c={remote.data.data} onSaved={() => void remote.refresh()} />
      )}
    </>
  );
}
function Snapshot({ s }: { s: CaseState }) {
  return (
    <p>
      担当：{s.owner_name || '未担当'} ／ 次の行動：{s.next_action || '未設定'}
      <br />
      期限：{s.due_at ? fmt(s.due_at) : '未設定'}
      {s.handover_to && (
        <>
          {' '}
          ／ 引継ぎ先：{s.handover_name}（受諾待ち）
          <br />
          引継ぎ理由：{s.handover_reason}
        </>
      )}
    </p>
  );
}
export function CaseForm({ c, onSaved }: { c: Case; onSaved: () => void }) {
  const [mode, setMode] = useState('');
  const [action, setAction] = useState(c.next_action || '');
  const [due, setDue] = useState(c.due_at ? localDeadline(c.due_at) : '');
  const [note, setNote] = useState('');
  const [reason, setReason] = useState('');
  const [dueReason, setDueReason] = useState('');
  const [target, setTarget] = useState('');
  const [resolution, setResolution] = useState('');
  const [confirmed, setConfirmed] = useState(false);
  const [version, setVersion] = useState(c.version);
  const m = useMutation();
  // Keeping the form's version prevents a background refresh from silently authorizing stale input.
  const stale = version !== c.version;
  const allowed = c.allowed_actions || [];
  const active = allowed.includes(mode);
  const withAction = ['claim', 'progress', 'accept', 'takeover'].includes(mode);
  const withReason = ['handover', 'decline', 'cancel', 'takeover'].includes(
    mode,
  );
  useEffect(() => {
    if (m.errorStatus === 409) onSaved();
  }, [m.errorStatus]);
  function select(value: string) {
    setMode(value);
    setVersion(c.version);
    setAction(c.next_action || '');
    setDue(c.due_at ? localDeadline(c.due_at) : '');
    setConfirmed(false);
  }
  async function submit(e: FormEvent) {
    e.preventDefault();
    if (stale || !active) return;
    let path = `/followup-cases/${c.id}`;
    let method = 'POST';
    let body: Record<string, unknown> = { expected_version: version };
    if (withAction)
      body = {
        ...body,
        next_action: action,
        due_at: new Date(due + '+09:00').toISOString(),
        ...(mode !== 'claim' ? { due_change_reason: dueReason } : {}),
      };
    if (mode === 'close') {
      method = 'PATCH';
      body = { ...body, status: 'closed', resolution };
    } else if (mode === 'progress') {
      path += '/progress';
      body.note = note;
    } else if (mode === 'handover') {
      path += '/handover';
      body = { ...body, to_account_id: Number(target), reason };
    } else if (['accept', 'decline', 'cancel'].includes(mode)) {
      path += '/handover/decision';
      body.decision = mode;
      if (mode !== 'accept') body.reason = reason;
    } else {
      path += '/' + mode;
      if (mode === 'takeover') body.reason = reason;
    }
    if (await m.send(path, method, body, true)) {
      setMode('');
      setNote('');
      setReason('');
      setDueReason('');
      setResolution('');
      setConfirmed(false);
      onSaved();
    }
  }
  return (
    <article className="source case-detail" id={`case-${c.id}`}>
      <h2>
        {c.label} · 案件{c.id}
      </h2>
      <p>
        対象訪問：{c.visit_date} ·{' '}
        <a href={`/desk?household=${c.household_id}`}>世帯・訪問を確認</a>
      </p>
      <CaseSummary c={c} />
      {c.created_at && (
        <p className="muted">
          起票：{fmt(c.created_at)}（日本時間）
          {c.owner_since && ` ／ 現担当の引受：${fmt(c.owner_since)}`}
        </p>
      )}
      <section>
        <h3>元の現場報告</h3>
        <p>
          {results[c.result]} ／ {reasons[c.reason] || '理由なし'}
        </p>
        <p className="preserve-lines">{c.note}</p>
        <p>
          {c.schedule_report_mismatch && '休止予定と実訪問の不一致。'}
          {c.requested && '現場からの確認依頼。'}
        </p>
      </section>
      {c.status === 'closed' ? (
        <p className="notice preserve-lines">確認結果：{c.resolution}</p>
      ) : (
        <>
          <div className="case-actions">
            {allowed
              .filter((a) => a !== 'takeover')
              .map((a) => (
                <button
                  type="button"
                  key={a}
                  aria-pressed={mode === a}
                  onClick={() => select(a)}
                  disabled={m.busy}
                >
                  {a === 'close' && !c.owner_id ? '引き受けて完了' : labels[a]}
                </button>
              ))}
          </div>
          {allowed.includes('takeover') && (
            <details className="takeover-entry">
              <summary>担当不在時の代理引受（例外）</summary>
              <p>
                通常は相手からの引継ぎを受諾します。不在などで受諾を待てない場合は理由を残します。
              </p>
              <button
                type="button"
                disabled={m.busy}
                onClick={() => select('takeover')}
              >
                代理で引き受ける
              </button>
            </details>
          )}
          {mode && (
            <form onSubmit={(e) => void submit(e)}>
              <h3>{labels[mode]}</h3>
              {stale && (
                <div role="alert" className="warning">
                  <p>
                    最新の状態に更新されました。入力は保持しています。上の担当・次の行動・期限と比較してください。
                  </p>
                  <button
                    type="button"
                    disabled={!active}
                    onClick={() => setVersion(c.version)}
                  >
                    最新状態を確認し、この入力を再検討する
                  </button>
                </div>
              )}
              {!active && (
                <p role="alert">
                  現在、この操作はできません。入力内容を確認して、利用できる操作を選んでください。
                </p>
              )}
              {withAction && (
                <>
                  <label>
                    次の行動
                    <textarea
                      required
                      maxLength={300}
                      value={action}
                      onChange={(e) => setAction(e.target.value)}
                    />
                  </label>
                  <label>
                    対応期限（日本時間）
                    <input
                      type="datetime-local"
                      step="60"
                      required
                      value={due}
                      onChange={(e) => setDue(e.target.value)}
                    />
                  </label>
                  {mode !== 'claim' && (
                    <label>
                      期限変更の理由（変更時は必須）
                      <textarea
                        maxLength={1000}
                        required={!!c.due_at && due !== localDeadline(c.due_at)}
                        value={dueReason}
                        onChange={(e) => setDueReason(e.target.value)}
                      />
                    </label>
                  )}
                </>
              )}
              {mode === 'progress' && (
                <label>
                  経過（実際に確認できたこと）
                  <textarea
                    required
                    maxLength={1000}
                    value={note}
                    onChange={(e) => setNote(e.target.value)}
                  />
                </label>
              )}
              {mode === 'handover' && (
                <>
                  <AssigneeSelect
                    id={c.id}
                    value={target}
                    onChange={setTarget}
                  />
                  <p>
                    相手が受諾するまで、あなたが担当です。この操作はメールや通知を送信しません。
                  </p>
                </>
              )}
              {withReason && (
                <label>
                  {mode === 'handover'
                    ? '引継ぎ理由・伝えること'
                    : mode === 'takeover'
                      ? '代理引受の理由'
                      : '理由'}
                  <textarea
                    required
                    maxLength={1000}
                    value={reason}
                    onChange={(e) => setReason(e.target.value)}
                  />
                </label>
              )}
              {mode === 'takeover' && (
                <div className="warning">
                  <p>
                    相手の受諾を待たず、{c.owner_name}
                    から自分へ担当を変更します。
                    {c.handover_to ? '待機中の引継ぎ依頼も取り消します。' : ''}
                  </p>
                  <label className="check">
                    <input
                      type="checkbox"
                      required
                      checked={confirmed}
                      onChange={(e) => setConfirmed(e.target.checked)}
                    />
                    職場で交代の事情を確認し、代理で引き受ける
                  </label>
                </div>
              )}
              {mode === 'close' && (
                <>
                  <label>
                    確認できた結果
                    <textarea
                      required
                      maxLength={1000}
                      value={resolution}
                      onChange={(e) => setResolution(e.target.value)}
                    />
                  </label>
                  <p>
                    連絡しただけでは完了にしません。元の収集結果は変わりません。
                  </p>
                  <label className="check">
                    <input
                      required
                      type="checkbox"
                      checked={confirmed}
                      onChange={(e) => setConfirmed(e.target.checked)}
                    />
                    必要な確認が済み、残る対応があれば次の業務に引き継いだ
                  </label>
                </>
              )}
              <button className="primary" disabled={m.busy || stale || !active}>
                {m.busy ? '保存中…' : 'この内容で保存する'}
              </button>
            </form>
          )}
        </>
      )}
      <div aria-live="polite">
        {m.error && (
          <p role="alert" className="error">
            {m.error} 入力は保持しています。
          </p>
        )}
        {m.success && <p className="notice">{m.success}</p>}
      </div>
      <section>
        <h3>経過と操作履歴</h3>
        <p className="muted">
          表示時刻はシステムへの記録日時（日本時間）です。
        </p>
        {!c.events?.length && (
          <p>この機能の追加前の経過は記録されていません。</p>
        )}
        <ol className="case-history">
          {c.events?.map((e) => (
            <li key={e.id}>
              <strong>{events[e.event_type] || e.event_type}</strong>
              <p>
                {fmt(e.recorded_at)} · {e.actor_name} · 版{e.case_version}
              </p>
              {e.note && <p className="preserve-lines">{e.note}</p>}
              <details>
                <summary>変更前後の担当・行動・期限</summary>
                {e.before && (
                  <>
                    <h4>変更前</h4>
                    <Snapshot s={e.before} />
                  </>
                )}
                <h4>変更後</h4>
                <Snapshot s={e.after} />
              </details>
            </li>
          ))}
        </ol>
      </section>
      {c.other_open_ids.length > 0 && (
        <p>
          同じ世帯の別の未解決案件：
          {c.other_open_ids.map((id) => (
            <a key={id} href={`/desk?case=${id}`}>
              案件{id}{' '}
            </a>
          ))}
        </p>
      )}
    </article>
  );
}
function AssigneeSelect({
  id,
  value,
  onChange,
}: {
  id: number;
  value: string;
  onChange: (s: string) => void;
}) {
  const remote = useRemote<List<{ id: number; name: string }>>(
    `/followup-cases/${id}/assignees`,
  );
  return (
    <>
      <RemoteStatus remote={remote} />
      <label>
        引継ぎ先の窓口担当
        <select
          required
          value={value}
          onChange={(e) => onChange(e.target.value)}
        >
          <option value="">選択してください</option>
          {remote.data?.items.map((a) => (
            <option key={a.id} value={a.id}>
              {a.name}
            </option>
          ))}
        </select>
      </label>
    </>
  );
}
