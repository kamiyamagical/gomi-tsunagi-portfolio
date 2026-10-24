import { useRemote, RemoteStatus } from './remote';
import { CasesPage, CasePage, CaseQueues } from './followup';
import {
  HouseholdEditor,
  PlanEditor,
  SourceStatus,
  recurrenceLabel,
} from './management';
import {
  StrictMode,
  useEffect,
  useState,
  type FormEvent,
  type ReactNode,
} from 'react';
import { createRoot } from 'react-dom/client';
import {
  api,
  type List,
  type Detail,
  type Household,
  type DeskHousehold,
  type DeskVisit,
  type FieldVisit,
  type PublicVisit,
  type Portal,
  type Rules,
} from './api';
import './style.css';
import { SessionContext, useAuthentication, useSession } from './session';
import {
  SuspendForm,
  DecisionForm,
  NoticeForm,
  SuspensionInfo,
  ReportForm,
} from './workflow';
import type { Suspension, Case } from './api';

const time = (v: string) =>
  new Intl.DateTimeFormat('ja-JP', {
    dateStyle: 'medium',
    timeStyle: 'short',
    timeZone: 'Asia/Tokyo',
  }).format(new Date(v));
const today = () =>
  new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Tokyo' }).format(
    new Date(),
  );
const dayNames = ['', '月', '火', '水', '木', '金', '土', '日'];
const days = (v: number[]) => v.map((d) => dayNames[d]).join('・');
const resultNames = {
  collected: '収集済み',
  no_waste: 'ごみなし',
  unable_to_collect: '収集できず',
  not_visited: '未訪問',
};
const roleNames = {
  desk: '窓口',
  field: '収集担当者',
  supporter: '家族・関係者',
};
function Assignee({ id, name }: { id: number | null; name?: string | null }) {
  return (
    <span className={id === null ? 'assignee unassigned' : 'assignee'}>
      <span className="avatar" aria-hidden="true">
        {id === null ? '!' : (name || '担当').slice(0, 1)}
      </span>
      <span>
        <small>収集担当</small>
        <strong>{id === null ? '未割当' : name || `担当者 #${id}`}</strong>
        {id !== null && <small>担当者ID：{id}</small>}
      </span>
    </span>
  );
}
function VisitState({ v }: { v: PublicVisit }) {
  if (v.schedule_status === 'cancelled')
    return <p className="badge">計画変更により取消</p>;
  const result = v.result
    ? resultNames[v.result]
    : v.schedule_status === 'suspended'
      ? '実績なし'
      : v.visit_date > today()
        ? '実施予定'
        : '報告待ち';
  const tone =
    v.result === 'collected'
      ? 'success'
      : v.result === 'unable_to_collect' || v.result === 'not_visited'
        ? 'danger'
        : !v.result &&
            v.schedule_status !== 'suspended' &&
            v.visit_date <= today()
          ? 'attention'
          : 'neutral';
  return (
    <>
      <div className="status-tags">
        <span
          className={
            v.schedule_status === 'suspended' ? 'badge paused' : 'badge planned'
          }
        >
          <span className="tag-label">予定</span>
          {v.schedule_status === 'suspended' ? '休止確定' : '通常予定'}
        </span>
        <span className={`badge ${tone}`}>
          <span className="tag-label">実績</span>
          {result}
        </span>
        {v.suspension_status === 'pending' && (
          <span className="badge attention">休止申請：窓口で確認中</span>
        )}
      </div>
      {v.schedule_report_mismatch && (
        <p className="warning">
          休止予定と実際の訪問が記録されています。
          {v.followup_status === 'closed'
            ? '確認結果を記録済み'
            : '窓口への確認事項が記録されています'}
        </p>
      )}
    </>
  );
}
function Work({ data }: { data: FieldVisit | DeskHousehold }) {
  return (
    <dl>
      <div>
        <dt>住所・部屋</dt>
        <dd>
          {data.building_address} {data.room}
        </dd>
      </div>
      <div>
        <dt>合意した置き場所</dt>
        <dd>{data.collection_point}</dd>
      </div>
      <div>
        <dt>作業上の注意</dt>
        <dd>{data.work_notes}</dd>
      </div>
      <div>
        <dt>ごみがない場合</dt>
        <dd>
          {data.no_waste_action === 'contact_desk'
            ? '窓口へ確認依頼が必要です'
            : '結果のみの報告で構いません'}
        </dd>
      </div>
      {data.map_url && (
        <div>
          <dt>地図</dt>
          <dd>
            <a href={data.map_url} target="_blank" rel="noreferrer">
              確認済みの建物住所を地図で開く
            </a>
          </dd>
        </div>
      )}
    </dl>
  );
}
function VisitCards({
  visits,
  children,
}: {
  visits: PublicVisit[];
  children?: (v: PublicVisit) => ReactNode;
}) {
  return visits.length ? (
    <div className="visit-list">
      {visits.map((v) => (
        <article className="card visit-card" key={v.id}>
          <div className="visit-heading">
            <div>
              <p className="eyebrow">世帯 #{v.household_id}</p>
              <h3>{v.label}</h3>
              <p className="visit-date">
                {v.visit_date} · {v.category_label || v.waste_type}
              </p>
            </div>
            {'assigned_to' in v && (
              <Assignee
                id={(v as DeskVisit).assigned_to}
                name={(v as DeskVisit).assigned_name}
              />
            )}
          </div>
          <VisitState v={v} />
          {v.performed_at && <p>実施：{time(v.performed_at)}</p>}
          {children && <div className="visit-actions">{children(v)}</div>}
        </article>
      ))}
    </div>
  ) : (
    <p className="empty">対象の訪問はありません。</p>
  );
}
function Login({
  onLogin,
}: {
  onLogin: (name: string, password: string) => Promise<void>;
}) {
  const [name, setName] = useState('');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      await onLogin(name, password);
      setPassword('');
    } catch (e) {
      setError(e instanceof Error ? e.message : 'ログインできませんでした。');
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="login card">
      <p>
        <a href="/">← トップページへ</a>
      </p>
      <p className="eyebrow">支援の予定と結果をつなぐ</p>
      <h1>ログイン</h1>
      <p>窓口・収集担当者・関係者の共通入口です。</p>
      <form onSubmit={(e) => void submit(e)}>
        <label>
          ログイン名
          <input
            autoComplete="username"
            value={name}
            onChange={(e) => setName(e.target.value)}
            required
            maxLength={100}
          />
        </label>
        <label>
          パスワード
          <input
            type="password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            required
            maxLength={256}
          />
        </label>
        {error && (
          <p role="alert" className="error">
            {error}
          </p>
        )}
        <button className="primary" disabled={busy}>
          {busy ? '確認中…' : 'ログイン'}
        </button>
      </form>
      <p className="muted">支援を受けるご本人のアカウントは必要ありません。</p>
    </section>
  );
}
function DeskDetail({ id }: { id: string }) {
  const detail = useRemote<Detail<DeskHousehold>>(
    `/households/${encodeURIComponent(id)}`,
  );
  const rules = useRemote<Rules>('/collection-rules');
  const planned = useRemote<List<DeskVisit>>(
    `/visits?household_id=${encodeURIComponent(id)}`,
  );
  const h = detail.data?.data;
  const rule = rules.data?.items.find(
    (r) =>
      (!h?.municipality_code || h.municipality_code === '13102') &&
      r.district === h?.district,
  );
  const candidates: string[] = [];
  if (rule) {
    for (let i = 0; i < 28; i++) {
      const d = new Date(`${today()}T00:00:00+09:00`);
      d.setUTCDate(d.getUTCDate() + i);
      const iso = d.toLocaleDateString('sv-SE', { timeZone: 'Asia/Tokyo' });
      const weekday = new Date(`${iso}T00:00:00Z`).getUTCDay() || 7;
      if (rule.weekdays.includes(weekday)) candidates.push(iso);
    }
  }
  return (
    <>
      <a href="/desk">← 窓口ホーム</a>
      <h1>{h?.label || '世帯詳細'}</h1>
      <RemoteStatus remote={detail} />
      {h && (
        <>
          <p>
            <a href={`/desk?editHousehold=${h.id}`}>世帯情報を変更</a> ·{' '}
            <a href={`/desk?newPlan=${h.id}`}>支援計画を追加</a>
          </p>
          <section className="card">
            <h2>支援情報</h2>
            <Work data={h} />
            <dl>
              <div>
                <dt>本人への連絡方法</dt>
                <dd>
                  {h.contact_method === 'phone' ? '電話' : h.contact_method}
                </dd>
              </div>
              <div>
                <dt>連絡先</dt>
                <dd>{h.private_contact}</dd>
              </div>
            </dl>
          </section>
          <section className="source">
            <h2>合意済みの支援計画</h2>
            {h.plans.map((p) => (
              <article className="card" key={p.id}>
                <h3>
                  計画 {p.id} · {p.category_label}
                </h3>
                <a href={`/desk?editPlan=${p.id}&planHousehold=${h.id}`}>
                  計画を変更
                </a>
                {p.public_status === 'unverified' && (
                  <p className="warning">個別合意。公開日程は未確認です。</p>
                )}
                {p.needs_review && (
                  <p className="warning">
                    公開曜日が変更されています。計画の見直しが必要です。合意曜日と既存予定は維持しています。確認時：
                    {days(p.confirmed_public_weekdays)} → 現在：
                    {days(p.current_public_weekdays)}
                  </p>
                )}
                <p>
                  合意日程：{recurrenceLabel(p.recurrence, p.agreed_weekdays)}
                </p>
                <p>
                  有効期間：{p.valid_from} 〜 {p.valid_until_exclusive}
                  （終了日は含みません）
                </p>
                <Assignee id={p.assigned_to} name={p.assigned_name} />
              </article>
            ))}
          </section>
          <section className="source">
            <h2>この世帯の訪問と休止</h2>
            <RemoteStatus remote={planned} />
            <VisitCards visits={planned.data?.items || []}>
              {(v) => <SuspensionLinks v={v as DeskVisit} />}
            </VisitCards>
            <SuspendForm household={h.id} visits={planned.data?.items || []} />
          </section>
          <section className="source">
            <h2>この世帯の公開収集ルール</h2>
            <RemoteStatus remote={rules} />
            {!rule && (
              <p>
                公開日程の確認状況は<a href="/desk?sources">資料の確認状況</a>
                から確認できます。未確認の場合も、登録した合意計画から訪問予定を生成します。
              </p>
            )}
            {rule && (
              <>
                <p>
                  {h.district}：{days(rule.weekdays)}
                </p>
                <p>
                  <strong>
                    公開曜日に基づく候補（確定した訪問予定ではありません）
                  </strong>
                </p>
                <p>{candidates.join('、')}</p>
                <p className="muted">
                  年末年始等の例外確認と、個別の支援合意が必要です。
                </p>
                <a href={rules.data?.dataset.source_url}>
                  中央区の原データ（CSV）
                </a>
                <p className="muted">
                  中央区「ごみと資源の収集曜日」を改変して利用。CC BY 4.0。
                </p>
              </>
            )}
          </section>
        </>
      )}
    </>
  );
}
function SuspensionLinks({ v }: { v: DeskVisit }) {
  return (
    <div>
      {v.pending_suspension_ids.map((id) => (
        <p key={id}>
          <a href={`/desk?suspension=${id}`}>
            申請{id}：未判断{v.visit_date <= today() ? '（期限超過）' : ''}
          </a>
        </p>
      ))}
      {v.undelivered_suspension_ids.map((id) => (
        <p key={id}>
          <a href={`/desk?suspension=${id}`}>申請{id}：本人への結果未伝達</a>
        </p>
      ))}
    </div>
  );
}
function SuspensionPage({ id }: { id: string }) {
  const remote = useRemote<Detail<Suspension>>(
    `/suspensions/${encodeURIComponent(id)}`,
  );
  const s = remote.data?.data;
  return (
    <>
      <a href="/desk">← 窓口ホーム</a>
      <RemoteStatus remote={remote} />
      {s && (
        <>
          <SuspensionInfo s={s} />
          <a href={`/desk?household=${s.household_id}`}>世帯の訪問一覧へ</a>
          <section className="source">
            {s.status === 'pending' ? (
              <DecisionForm s={s} onSaved={() => void remote.refresh()} />
            ) : (
              <NoticeForm s={s} onSaved={() => void remote.refresh()} />
            )}
          </section>
        </>
      )}
    </>
  );
}
function Waiting({
  title,
  remote,
  anchor,
}: {
  title: string;
  remote: ReturnType<typeof useRemote<List<DeskVisit>>>;
  anchor: string;
}) {
  return (
    <section className="source" id={anchor}>
      <h2>
        {title}{' '}
        <span className="section-count">
          {remote.data?.items.length ?? '—'}訪問
        </span>
      </h2>
      <p className="section-description">
        過去分を含む、窓口での対応が必要な訪問です。
      </p>
      <RemoteStatus remote={remote} />
      {remote.data?.items.length === 0 && (
        <p className="empty">現在、対応待ちはありません。</p>
      )}
      {remote.data?.items.map((v) => (
        <div className="card" key={v.id}>
          <strong>
            {v.label} · {v.visit_date}
          </strong>
          {v.pending_suspension_ids.length > 0 && v.visit_date <= today() && (
            <p className="warning">
              判断期限を過ぎています。理由を記録して却下し、本人へ結果を連絡してください。
            </p>
          )}
          <SuspensionLinks v={v} />
        </div>
      ))}
    </section>
  );
}
function Desk() {
  const [date, setDate] = useState(today);
  const [q, setQ] = useState('');
  const [filter, setFilter] = useState('all');
  const [assignee, setAssignee] = useState('all');
  const [householdAssignee, setHouseholdAssignee] = useState('all');
  const households = useRemote<List<Household>>('/households');
  const visits = useRemote<List<DeskVisit>>(`/visits?date=${date}`);
  const rules = useRemote<Rules>('/collection-rules');
  const pending = useRemote<List<DeskVisit>>('/visits?waiting=pending');
  const undelivered = useRemote<List<DeskVisit>>('/visits?waiting=undelivered');
  const cases = useRemote<List<Case> & { counts?: Record<string, number> }>(
    '/followup-cases?status=open',
  );
  const params = new URLSearchParams(location.search);
  if (params.has('newHousehold')) return <HouseholdEditor />;
  if (params.has('editHousehold'))
    return <HouseholdEditor id={params.get('editHousehold')!} />;
  if (params.has('newPlan'))
    return <PlanEditor householdId={params.get('newPlan')!} />;
  if (params.has('editPlan'))
    return (
      <PlanEditor
        householdId={params.get('planHousehold') || ''}
        planId={params.get('editPlan')!}
      />
    );
  if (params.has('sources')) return <SourceStatus />;
  const id = params.get('household');
  const suspension = params.get('suspension');
  const caseStatus = params.get('cases');
  if (suspension) return <SuspensionPage id={suspension} />;
  if (params.has('case')) return <CasePage id={params.get('case')!} />;
  if (caseStatus)
    return (
      <CasesPage status={caseStatus} queue={params.get('queue') || 'all'} />
    );
  if (id) return <DeskDetail id={id} />;
  const items = visits.data?.items || [];
  const review = households.data?.items.filter((h) => h.needs_review) || [];
  const activePlans = (h: Household) =>
    (h.plans || []).filter(
      (p) => p.valid_from <= today() && today() < p.valid_until_exclusive,
    );
  const owners = new Map<number, string>();
  for (const h of households.data?.items || [])
    for (const p of activePlans(h))
      if (p.assigned_to !== null)
        owners.set(
          p.assigned_to,
          p.assigned_name || `担当者 #${p.assigned_to}`,
        );
  const visitOwners = new Map<number, string>();
  for (const v of items)
    if (v.assigned_to !== null)
      visitOwners.set(
        v.assigned_to,
        v.assigned_name || `担当者 #${v.assigned_to}`,
      );
  const matchesOwner = (id: number | null, selected: string) =>
    selected === 'all' ||
    (selected === 'unassigned' ? id === null : String(id) === selected);
  const found = (households.data?.items || []).filter(
    (h) =>
      h.label.includes(q.trim()) &&
      (householdAssignee === 'all' ||
        activePlans(h).some((p) =>
          matchesOwner(p.assigned_to, householdAssignee),
        )),
  );
  const visible = items.filter(
    (v) =>
      (filter === 'all' ||
        (filter === 'unassigned' ? v.assigned_to === null : v.unreported)) &&
      matchesOwner(v.assigned_to, assignee),
  );
  return (
    <>
      <p className="eyebrow">窓口 / ワークスペース</p>
      <h1>予定と対応の確認</h1>
      <p className="intro">今日の訪問と、次に必要な対応をひと目で。</p>
      <nav className="workspace-nav" aria-label="窓口のページ内メニュー">
        <a href="/desk?newHousehold=1">世帯を登録</a>
        <a href="/desk?sources=1">公開資料の確認状況</a>
        <a href="#daily-visits">日付別の訪問</a>
        <a href="#household-search">世帯・担当を探す</a>
        <a href="#pending">休止の対応待ち</a>
      </nav>
      {rules.data?.sources?.some(
        (s) => s.status !== 'verified' || s.last_fetch_status === 'failed',
      ) && (
        <p className="notice">
          公開資料に未確認・更新確認待ちの情報があります。
          <a href="/desk?sources=1">確認状況を開く</a>
        </p>
      )}
      {rules.error && (
        <p className="error" role="alert">
          公開データの状態を確認できません。{rules.error}
        </p>
      )}
      {rules.data?.import.last_run_status === 'failed' && (
        <p className="warning">
          直近の公開データ取込に失敗しています。最終成功：
          {time(rules.data.import.last_success_at)}
        </p>
      )}
      {rules.data?.import.stale && (
        <p className="warning">
          公開データの確認成功から72時間以上が経過しています。
        </p>
      )}
      <div className="action-overview">
        <a href="/desk?cases=open" className="metric">
          <span>未解決の確認案件</span>
          <strong>
            {cases.data?.items.length ?? '—'}
            <small>件</small>
          </strong>
          <span>確認結果を記録する →</span>
        </a>
        <a href="#pending" className="metric">
          <span>未判断の休止</span>
          <strong>
            {pending.data?.items.length ?? '—'}
            <small>訪問</small>
          </strong>
          <span>休止の可否を判断する →</span>
        </a>
        <a href="#undelivered" className="metric">
          <span>本人への結果未伝達</span>
          <strong>
            {undelivered.data?.items.length ?? '—'}
            <small>訪問</small>
          </strong>
          <span>連絡結果を記録する →</span>
        </a>
      </div>
      <CaseQueues counts={cases.data?.counts} />
      {cases.error && (
        <p className="error" role="alert">
          {cases.error}
        </p>
      )}
      <section className="source" id="daily-visits">
        <div className="section-heading">
          <div>
            <p className="eyebrow">VISITS</p>
            <h2>日付別の訪問</h2>
          </div>
          <span className="section-count">
            {visits.data ? items.length : '—'}件
          </span>
        </div>
        <div className="filter-bar">
          <label>
            訪問日
            <input
              type="date"
              value={date}
              onChange={(e) => {
                setDate(e.target.value);
                setAssignee('all');
              }}
            />
          </label>
          <label>
            収集担当者
            <select
              value={assignee}
              onChange={(e) => setAssignee(e.target.value)}
            >
              <option value="all">すべての担当者</option>
              <option value="unassigned">未割当</option>
              {Array.from(visitOwners, ([id, name]) => (
                <option key={id} value={id}>
                  {name}（ID：{id}）
                </option>
              ))}
            </select>
          </label>
          <label>
            表示する訪問
            <select value={filter} onChange={(e) => setFilter(e.target.value)}>
              <option value="all">すべて</option>
              <option value="unassigned">未割当</option>
              <option value="unreported">未報告</option>
            </select>
          </label>
        </div>
        <RemoteStatus remote={visits} />
        <div className="summary">
          <span>
            全体 <strong>{visits.data ? items.length : '—'}</strong>件
          </span>
          <span>
            未割当{' '}
            <strong>
              {visits.data
                ? items.filter((v) => v.assigned_to === null).length
                : '—'}
            </strong>
            件
          </span>
          <span>
            未報告{' '}
            <strong>
              {visits.data ? items.filter((v) => v.unreported).length : '—'}
            </strong>
            件
          </span>
        </div>
        {visits.data && (
          <>
            <p className="section-description" role="status">
              {visible.length}件の訪問を表示
            </p>
            <VisitCards visits={visible}>
              {(v) => (
                <>
                  <a href={`/desk?household=${v.household_id}`}>
                    世帯詳細を確認 <span aria-hidden="true">→</span>
                  </a>
                  <SuspensionLinks v={v as DeskVisit} />
                </>
              )}
            </VisitCards>
          </>
        )}
      </section>
      <section className="source" id="household-search">
        <p className="eyebrow">HOUSEHOLDS</p>
        <h2>世帯を探す</h2>
        <p className="section-description">
          現在有効な支援計画の担当者・合意曜日を確認できます。
        </p>
        <div className="filter-bar">
          <label>
            世帯名・識別名
            <input
              type="search"
              placeholder="世帯名を入力"
              value={q}
              onChange={(e) => setQ(e.target.value)}
            />
          </label>
          <label>
            支援計画の収集担当者
            <select
              value={householdAssignee}
              onChange={(e) => setHouseholdAssignee(e.target.value)}
            >
              <option value="all">すべての担当者</option>
              <option value="unassigned">未割当</option>
              {Array.from(owners, ([id, name]) => (
                <option key={id} value={id}>
                  {name}（ID：{id}）
                </option>
              ))}
            </select>
          </label>
        </div>
        <RemoteStatus remote={households} />
        {review.length > 0 && (
          <div className="warning">
            <strong>支援計画の見直し：{review.length}世帯</strong>
            {review.map((h) => (
              <p key={h.id}>
                <a href={`/desk?household=${h.id}`}>{h.label}の変更を確認</a>
              </p>
            ))}
          </div>
        )}
        {households.data && (
          <>
            <p className="section-description" role="status">
              {found.length}世帯を表示
            </p>
            <div className="households">
              {found.map((h) => (
                <a key={h.id} href={`/desk?household=${h.id}`}>
                  <span className="household-title">
                    <strong>{h.label}</strong>
                    <span aria-hidden="true">↗</span>
                  </span>
                  {h.needs_review && (
                    <span className="badge attention">見直し必要</span>
                  )}
                  {activePlans(h).map((p) => (
                    <div className="household-plan" key={p.id}>
                      <Assignee id={p.assigned_to} name={p.assigned_name} />
                      <span className="plan-days">
                        {recurrenceLabel(p.recurrence, p.agreed_weekdays)}
                      </span>
                    </div>
                  ))}
                  {activePlans(h).length === 0 && (
                    <span className="section-description">
                      現在有効な支援計画なし
                    </span>
                  )}
                </a>
              ))}
            </div>
            {found.length === 0 && (
              <p className="empty">
                条件に一致する世帯はありません。検索条件を変更してください。
              </p>
            )}
          </>
        )}
      </section>
      <Waiting anchor="pending" title="未判断の休止" remote={pending} />
      <Waiting
        anchor="undelivered"
        title="本人への結果未伝達"
        remote={undelivered}
      />
    </>
  );
}
function Field() {
  const { account } = useSession();
  const params = new URLSearchParams(location.search);
  const [date, setDate] = useState(params.get('date') || today());
  const id = params.get('visit');
  const remote = useRemote<List<FieldVisit>>(
    `/visits?date=${encodeURIComponent(date)}${id ? `&id=${encodeURIComponent(id)}` : ''}`,
  );
  const items = remote.data?.items || [];
  const pending = items.filter(
    (v) => v.schedule_status === 'scheduled' && !v.result,
  );
  const reported = items.filter((v) => !!v.result);
  const paused = items.filter(
    (v) => v.schedule_status === 'suspended' && !v.result,
  );
  const cancelled = items.filter(
    (v) => v.schedule_status === 'cancelled' && !v.result,
  );
  const future = date > today();
  const pendingTitle = future
    ? 'これからの訪問予定'
    : date === today()
      ? '今日の報告待ち'
      : 'この日の報告待ち';
  return (
    <>
      <p className="eyebrow">収集担当者</p>
      <h1>{id ? '担当訪問の詳細' : '自分の担当訪問'}</h1>
      <div className="ownership-banner">
        <Assignee id={account.id} name={account.name} />
        <p>あなたに割り当てられた訪問を表示しています。</p>
      </div>
      {id ? (
        <a href={`/field?date=${date}`}>← 担当一覧</a>
      ) : (
        <div className="field-date-filter">
          <label>
            担当日
            <input
              type="date"
              value={date}
              onChange={(e) => setDate(e.target.value)}
            />
          </label>
          {date !== today() && (
            <button onClick={() => setDate(today())}>今日に戻る</button>
          )}
        </div>
      )}
      <RemoteStatus remote={remote} />
      {id ? (
        items.map((v) => (
          <article className="card" key={v.id}>
            <h2>{v.label}</h2>
            <p>
              {v.visit_date} · {wasteName(v)}
            </p>
            <VisitState v={v} />
            <Work data={v} />
            {v.schedule_status !== 'cancelled' && (
              <ReportForm v={v} onSaved={() => void remote.refresh()} />
            )}
          </article>
        ))
      ) : (
        <>
          {remote.data && (
            <>
              <nav className="field-progress" aria-label="担当日の訪問状況">
                <a href="#field-pending">
                  <span>{future ? '訪問予定' : '報告待ち'}</span>
                  <strong>
                    {pending.length}
                    <small>件</small>
                  </strong>
                </a>
                <a href="#field-reported">
                  <span>報告済み</span>
                  <strong>
                    {reported.length}
                    <small>件</small>
                  </strong>
                  <small>
                    うち収集済み{' '}
                    {reported.filter((v) => v.result === 'collected').length}件
                  </small>
                </a>
                <a href="#field-paused">
                  <span>休止・実績なし</span>
                  <strong>
                    {paused.length}
                    <small>件</small>
                  </strong>
                </a>
              </nav>
              <section
                id="field-pending"
                className="field-pending"
                aria-labelledby="field-pending-title"
              >
                <div className="section-heading">
                  <h2 id="field-pending-title">{pendingTitle}</h2>
                  <span className="section-count">{pending.length}件</span>
                </div>
                <p className="section-description">
                  {future
                    ? '訪問日以降に結果を報告できます。'
                    : '結果が未登録の訪問を先に表示しています。作業情報を確認して報告してください。'}
                </p>
                {pending.length ? (
                  <VisitCards visits={pending}>
                    {(v) => (
                      <a href={`/field?date=${date}&visit=${v.id}`}>
                        {future
                          ? '作業情報を確認'
                          : '作業情報を確認・結果を報告'}{' '}
                        →
                      </a>
                    )}
                  </VisitCards>
                ) : (
                  <p className="empty">
                    {future
                      ? 'この日の訪問予定はありません。'
                      : 'この日の通常予定に報告待ちはありません。'}
                  </p>
                )}
              </section>
              <section
                id="field-reported"
                className="source field-reported"
                aria-labelledby="field-reported-title"
              >
                <div className="section-heading">
                  <h2 id="field-reported-title">報告済みの訪問</h2>
                  <span className="section-count">{reported.length}件</span>
                </div>
                <p className="section-description">
                  収集済み・ごみなし・収集できず・未訪問の報告をまとめています。
                </p>
                <VisitCards visits={reported}>
                  {(v) => (
                    <a href={`/field?date=${date}&visit=${v.id}`}>
                      報告内容を確認 →
                    </a>
                  )}
                </VisitCards>
              </section>
              <section
                id="field-paused"
                className="source"
                aria-labelledby="field-paused-title"
              >
                <div className="section-heading">
                  <h2 id="field-paused-title">休止中の訪問（実績なし）</h2>
                  <span className="section-count">{paused.length}件</span>
                </div>
                <VisitCards visits={paused}>
                  {(v) => (
                    <a href={`/field?date=${date}&visit=${v.id}`}>
                      休止中の訪問を確認
                    </a>
                  )}
                </VisitCards>
              </section>
              {cancelled.length > 0 && (
                <section className="source">
                  <h2>計画変更により取消 · {cancelled.length}件</h2>
                  <VisitCards visits={cancelled} />
                </section>
              )}
            </>
          )}
        </>
      )}
    </>
  );
}
const visitDate = (value: string) =>
  new Intl.DateTimeFormat('ja-JP', {
    year: 'numeric',
    month: 'long',
    day: 'numeric',
    weekday: 'short',
    timeZone: 'Asia/Tokyo',
  }).format(new Date(`${value}T00:00:00+09:00`));
const wasteName = (v: PublicVisit) =>
  v.category_label ||
  (
    { burnable: '燃やすごみ', non_burnable: '燃やさないごみ' } as Record<
      string,
      string
    >
  )[v.waste_type] ||
  v.waste_type;
function ResultExplanation({ v }: { v: PublicVisit }) {
  const explanation =
    v.result === 'collected'
      ? '収集したことが報告されています。'
      : v.result === 'no_waste'
        ? '訪問時にごみがなかったと報告されています。'
        : v.result === 'unable_to_collect'
          ? '収集できなかったと報告されています。詳しい状況は窓口へご確認ください。'
          : v.result === 'not_visited'
            ? '訪問していないことが報告されています。'
            : v.schedule_status === 'cancelled'
              ? '支援計画の変更により、この予定は取り消されています。'
              : v.schedule_status === 'suspended'
                ? 'この回はお休みが確定しています。'
                : '収集結果はまだ登録されていません。未訪問や収集済みを示すものではありません。';
  return (
    <>
      <p>{explanation}</p>
      {v.performed_at && (
        <p className="section-description">
          実施日時：{time(v.performed_at)}（日本時間）
        </p>
      )}
      {v.followup_status === 'open' && (
        <p className="portal-followup">窓口への確認事項が記録されています。</p>
      )}
      {v.followup_status === 'closed' && (
        <p className="portal-followup">
          窓口での確認結果が記録されています。詳しい内容は窓口へお問い合わせください。
        </p>
      )}
    </>
  );
}
function PortalDetail({
  id,
  canChoose = false,
}: {
  id: string;
  canChoose?: boolean;
}) {
  const remote = useRemote<Detail<Portal>>(
    `/portal/households/${encodeURIComponent(id)}`,
  );
  const p = remote.data?.data;
  if (!p)
    return (
      <>
        {canChoose && <a href="/supporter">← 世帯を選び直す</a>}
        <h1>支援の予定と結果</h1>
        <RemoteStatus remote={remote} />
      </>
    );
  const recent = [...p.recent].sort(
    (a, b) => b.visit_date.localeCompare(a.visit_date) || b.id - a.id,
  );
  const lastReported = recent.find((v) => v.result !== null);
  const awaiting = recent.filter(
    (v) => v.schedule_status === 'scheduled' && !v.result,
  );
  const knownVisits = [
    ...new Map(
      [
        ...recent,
        ...p.pending,
        ...p.suspended,
        ...(p.next_visits || []),
        ...(p.next_visit ? [p.next_visit] : []),
      ].map((v) => [v.id, v]),
    ).values(),
  ];
  const checking = knownVisits.filter((v) => v.followup_status === 'open');
  const next = p.next_visits?.length
    ? p.next_visits
    : p.next_visit
      ? [p.next_visit]
      : [];
  return (
    <div className="portal-detail">
      {canChoose && <a href="/supporter">← 世帯を選び直す</a>}
      <p className="eyebrow">家族・関係者 / 支援の状況</p>
      <h1>{p.label}さんの予定と結果</h1>
      <p className="intro">次の収集と最近の報告を確認できます。</p>
      <RemoteStatus remote={remote} />
      <div className="portal-overview">
        <section
          className="card portal-next"
          aria-labelledby="portal-next-title"
        >
          <h2 id="portal-next-title">次回の収集</h2>
          {next.length ? (
            <>
              <p className="portal-date">{visitDate(next[0].visit_date)}</p>
              <p className="portal-date-hint">
                {next[0].visit_date === today()
                  ? '本日の予定です。'
                  : 'この日に訪問する予定です。'}
                訪問時刻はこの画面では案内していません。
              </p>
              <div className="portal-next-items">
                {next.map((v) => (
                  <div key={v.id}>
                    <strong>{wasteName(v)}</strong>
                    <VisitState v={v} />
                  </div>
                ))}
              </div>
            </>
          ) : (
            <>
              <p className="portal-date">次の予定は未登録です</p>
              <p>
                支援の終了を示すものではありません。予定を確認したい場合は窓口へご連絡ください。
              </p>
            </>
          )}
        </section>
        <section className="card" aria-labelledby="portal-last-title">
          <h2 id="portal-last-title">直近の収集報告</h2>
          {lastReported ? (
            <>
              <p className="portal-result">
                {resultNames[lastReported.result!]}
              </p>
              <p className="section-description">
                {visitDate(lastReported.visit_date)} · {wasteName(lastReported)}
              </p>
              <ResultExplanation v={lastReported} />
            </>
          ) : (
            <>
              <p className="portal-result">まだ報告がありません</p>
              <p>表示対象の最近の訪問には、収集結果の記録がありません。</p>
            </>
          )}
          {awaiting.length > 0 && (
            <a href="#portal-history" className="portal-pending-link">
              最近の訪問に報告待ちが{awaiting.length}件あります ↓
            </a>
          )}
        </section>
      </div>
      {(p.pending.length > 0 ||
        p.suspended.length > 0 ||
        checking.length > 0) && (
        <section className="source" aria-labelledby="portal-changes-title">
          <h2 id="portal-changes-title">お休み・窓口への確認事項</h2>
          <div className="portal-updates">
            {p.pending.map((v) => (
              <article key={`pending-${v.id}`}>
                <span className="badge attention">休止の判断待ち</span>
                <div>
                  <strong>
                    {visitDate(v.visit_date)} · {wasteName(v)}
                  </strong>
                  <p>
                    お休みの申し出を窓口で確認しています。まだ休止は確定していません。
                  </p>
                </div>
              </article>
            ))}
            {[...p.suspended]
              .sort((a, b) => a.visit_date.localeCompare(b.visit_date))
              .map((v) => (
                <article key={`suspended-${v.id}`}>
                  <span className="badge paused">お休み確定</span>
                  <div>
                    <strong>
                      {visitDate(v.visit_date)} · {wasteName(v)}
                    </strong>
                    <p>
                      この回の支援は休止です。次の収集は上の「次回の収集」をご確認ください。
                    </p>
                  </div>
                </article>
              ))}
            {checking.map((v) => (
              <article key={`checking-${v.id}`}>
                <span className="badge attention">窓口への確認事項</span>
                <div>
                  <strong>
                    {visitDate(v.visit_date)} · {wasteName(v)}
                  </strong>
                  <p>
                    {v.schedule_report_mismatch
                      ? '休止予定と実際の訪問の両方が記録され、窓口への確認事項になっています。'
                      : 'この訪問について確認が必要な内容が記録されています。'}
                  </p>
                </div>
              </article>
            ))}
          </div>
          <p className="section-description">
            この画面に表示している訪問についての情報です。
          </p>
        </section>
      )}
      <section className="source" id="portal-history">
        <div className="section-heading">
          <h2>最近の訪問履歴</h2>
          <span className="section-count">最大10件</span>
        </div>
        <p className="section-description">
          新しい訪問日から表示しています。報告待ち・休止・取消も含みます。
        </p>
        {recent.length ? (
          <ol className="portal-history">
            {recent.map((v) => (
              <li key={v.id}>
                <div className="portal-history-date">
                  <strong>{visitDate(v.visit_date)}</strong>
                  <span>{wasteName(v)}</span>
                </div>
                <div>
                  <VisitState v={v} />
                  <ResultExplanation v={v} />
                </div>
              </li>
            ))}
          </ol>
        ) : (
          <p className="empty">
            表示できる過去の訪問はまだありません。訪問予定や報告が登録されると、ここで確認できます。
          </p>
        )}
      </section>
      <aside className="notice portal-contact">
        <h2>予定の相談・お休みの連絡</h2>
        <p>{p.desk_contact}</p>
        <p>
          「{p.label}
          さんの件」と対象の訪問日を伝えると、窓口で確認しやすくなります。
        </p>
        <p className="section-description">
          この画面から休止の申し込みや連絡の送信はできません。収集結果はご本人の安否確認を示すものではありません。
        </p>
      </aside>
    </div>
  );
}
function Supporter() {
  const remote = useRemote<List<Household>>('/portal/households');
  const id = new URLSearchParams(location.search).get('household');
  const households = remote.data?.items;
  const target =
    id || (households?.length === 1 ? String(households[0].id) : null);
  if (target)
    return (
      <>
        {remote.error && <RemoteStatus remote={remote} />}
        <PortalDetail
          key={target}
          id={target}
          canChoose={(households?.length || 0) > 1}
        />
      </>
    );
  if (!households)
    return (
      <>
        <p className="eyebrow">家族・関係者</p>
        <h1>支援の予定と結果</h1>
        {remote.loading && <p role="status">閲覧できる世帯を確認しています…</p>}
        <RemoteStatus remote={remote} />
      </>
    );
  return (
    <>
      <p className="eyebrow">家族・関係者</p>
      <h1>
        {households.length > 1 ? '支援を受ける世帯を選択' : '支援の予定と結果'}
      </h1>
      <p className="intro">
        あなたが閲覧を許可された世帯の予定と結果を確認できます。
      </p>
      <RemoteStatus remote={remote} />
      <div className="households">
        {households.map((h) => (
          <a key={h.id} href={`/supporter?household=${h.id}`}>
            {h.label}の予定と結果
          </a>
        ))}
      </div>
      {households.length === 0 && (
        <p className="empty">現在、閲覧を許可された世帯はありません。</p>
      )}
    </>
  );
}
function DevelopmentRoles({
  busy,
  onSwitch,
}: {
  busy: boolean;
  onSwitch: (name: string) => Promise<void>;
}) {
  const [accounts, setAccounts] = useState<
    { login_name: string; label: string }[]
  >([]);
  const [error, setError] = useState('');
  const [switching, setSwitching] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    void api<List<{ login_name: string; label: string }>>('/dev/accounts', {
      signal: controller.signal,
      notifyUnauthorized: false,
    })
      .then((r) => {
        if (!controller.signal.aborted && Array.isArray(r.items))
          setAccounts(r.items);
      })
      .catch(() => {});
    return () => controller.abort();
  }, []);
  async function choose(name: string) {
    if (busy || switching) return;
    setSwitching(true);
    setError('');
    try {
      await onSwitch(name);
    } catch (e) {
      setError(
        e instanceof Error ? e.message : '役割を切り替えられませんでした。',
      );
    } finally {
      setSwitching(false);
    }
  }
  if (!accounts.length) return null;
  return (
    <div className="dev-role-switch">
      <label>
        <span>役割・アカウント切替</span>
        <select
          aria-label="役割・アカウントを切り替え"
          aria-describedby="dev-role-help"
          value=""
          disabled={busy || switching}
          onChange={(e) => {
            if (e.target.value) void choose(e.target.value);
          }}
        >
          <option value="">
            {switching ? '切り替え中…' : '切り替え先を選択'}
          </option>
          {accounts.map((a) => (
            <option key={a.login_name} value={a.login_name}>
              {a.label}（{a.login_name}）
            </option>
          ))}
        </select>
      </label>
      <span id="dev-role-help" className="sr-only">
        パスワード入力なしで切り替えます。操作は開発DBに保存されます。
      </span>
      {switching && (
        <span className="sr-only" role="status">
          役割を切り替えています…
        </span>
      )}
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
    </div>
  );
}
function AuthenticatedApp() {
  const { session, checking, error, busy, login, logout, switchAccount } =
    useAuthentication();
  return (
    <>
      <a className="skip-link" href="#main-content">
        本文へ移動
      </a>
      <header className="brand">
        <div className="container">
          <span className="brand-mark" aria-hidden="true">
            つ
          </span>
          <a className="brand-link" href="/">
            ごみつなぎ
          </a>
          <div className="account">
            {session && (
              <span className="account-identity">
                <small>{roleNames[session.account.role]}</small>
                <span>{session.account.name}</span>
                <small>アカウントID：{session.account.id}</small>
              </span>
            )}
            <DevelopmentRoles
              busy={busy || checking}
              onSwitch={switchAccount}
            />
            {session && (
              <button disabled={busy} onClick={() => void logout()}>
                ログアウト
              </button>
            )}
          </div>
        </div>
      </header>
      <main id="main-content" className="container">
        {error && (
          <p className="error" role="alert">
            {error}
          </p>
        )}
        {checking ? (
          <p>ログイン状態を確認しています…</p>
        ) : !session ? (
          <Login onLogin={login} />
        ) : (
          <SessionContext.Provider value={session}>
            <div key={session.account.id}>
              {session.account.role === 'desk' ? (
                <Desk />
              ) : session.account.role === 'field' ? (
                <Field />
              ) : (
                <Supporter />
              )}
            </div>
          </SessionContext.Provider>
        )}
        <footer>ごみつなぎ｜ごみ出し支援の連絡・予定・実績を共有</footer>
      </main>
    </>
  );
}
function PublicHome() {
  return (
    <>
      <header className="brand">
        <div className="container">
          <span className="brand-mark" aria-hidden="true">
            つ
          </span>
          <a className="brand-link" href="/">
            ごみつなぎ
          </a>
          <a className="home-login" href="/login">
            ログイン
          </a>
        </div>
      </header>
      <main className="container public-home">
        <section className="home-hero" aria-labelledby="home-title">
          <p className="eyebrow">ごみ出し支援サービス</p>
          <h1 id="home-title">
            ごみ出しの支援を、
            <br />
            人と人でつないでいく。
          </h1>
          <p className="home-lead">
            ひとりでのごみ出しが難しい方のために。
            <br />
            窓口・収集担当者・家族や関係者が、支援の予定と結果を共有します。
          </p>
          <p className="home-assurance">
            支援を受けるご本人のスマートフォンやアカウントは必要ありません。
          </p>
          <div className="home-actions">
            <a className="home-button" href="/login">
              利用者ログイン
            </a>
            <a href="#how-it-works">支援の流れを見る ↓</a>
          </div>
        </section>
        <section className="home-section" aria-labelledby="roles-title">
          <h2 id="roles-title">それぞれの立場から、支援をつなぐ</h2>
          <div className="cards">
            <article className="card">
              <p className="eyebrow">窓口</p>
              <h3>予定と相談をまとめる</h3>
              <p>
                本人と合意した支援計画を確認し、休止の相談や、対応が必要な報告を受け付けます。
              </p>
            </article>
            <article className="card">
              <p className="eyebrow">収集担当者</p>
              <h3>担当の訪問を確認する</h3>
              <p>
                訪問日と合意した置き場所を確認し、ごみの収集結果を記録します。
              </p>
            </article>
            <article className="card">
              <p className="eyebrow">家族・関係者</p>
              <h3>予定と結果を見守る</h3>
              <p>
                閲覧を許可された世帯の、次回の予定・休止日・最近の結果を確認できます。
              </p>
            </article>
          </div>
        </section>
        <section
          className="home-section"
          id="how-it-works"
          aria-labelledby="flow-title"
        >
          <h2 id="flow-title">支援の流れ</h2>
          <ol className="home-steps">
            <li>
              <h3>窓口と相談する</h3>
              <p>支援の曜日やごみの置き場所、連絡方法を相談して決めます。</p>
            </li>
            <li>
              <h3>合意した場所から収集する</h3>
              <p>収集担当者が予定を確認して訪問し、結果を記録します。</p>
            </li>
            <li>
              <h3>結果を共有し、必要な対応へ</h3>
              <p>
                窓口と許可された家族・関係者が結果を確認。対応が必要なときは窓口が確認を進めます。
              </p>
            </li>
          </ol>
        </section>
        <aside className="notice">
          <h2>支援の相談・お休みの連絡について</h2>
          <p>
            支援を受けている方は、事前に案内された窓口へご連絡ください。ご本人への連絡は、合意した方法で行います。
          </p>
        </aside>
        <footer>ごみつなぎ · 支援の予定と結果をつなぐ</footer>
      </main>
    </>
  );
}
export function App() {
  return location.pathname === '/' ? <PublicHome /> : <AuthenticatedApp />;
}
const root = document.getElementById('root');
if (root)
  createRoot(root).render(
    <StrictMode>
      <App />
    </StrictMode>,
  );
