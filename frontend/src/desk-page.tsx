import { useState } from 'react';
import type { Case, Suspension } from './api';
import {
  type DeskHousehold,
  type DeskVisit,
  type Detail,
  type Household,
  type List,
  type Rules,
} from './api';
import { days, time, today, visitDate } from './display';
import { CasePage, CaseQueues, CasesPage } from './followup';
import {
  HouseholdEditor,
  PlanEditor,
  SourceStatus,
  recurrenceLabel,
} from './management';
import { RemoteStatus, useRemote } from './remote';
import { Assignee, VisitCards, Work } from './visit-components';
import { VisitCalendar } from './visit-calendar';
import {
  DecisionForm,
  NoticeForm,
  SuspendForm,
  SuspensionInfo,
} from './workflow';
export function DeskDetail({ id }: { id: string }) {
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
            {planned.data && <VisitCalendar key={id} visits={planned.data.items}>
              {(v) => <SuspensionLinks v={v as DeskVisit} />}
            </VisitCalendar>}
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

export function SuspensionLinks({ v }: { v: DeskVisit }) {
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

export function SuspensionPage({ id }: { id: string }) {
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

export function Waiting({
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

export function Desk() {
  const [date, setDate] = useState(today);
  const [q, setQ] = useState('');
  const [filter, setFilter] = useState('all');
  const [assignee, setAssignee] = useState('all');
  const [householdAssignee, setHouseholdAssignee] = useState('all');
  const households = useRemote<List<Household>>('/households');
  const visits = useRemote<List<DeskVisit>>(`/visits?date=${date}`);
  const calendar = useRemote<List<DeskVisit>>(`/visits?month=${date.slice(0, 7)}`);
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
  for (const v of [...(calendar.data?.items || []), ...items])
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
  const matchesVisit = (v: DeskVisit) =>
      (filter === 'all' ||
        (filter === 'unassigned' ? v.assigned_to === null : v.unreported)) &&
      matchesOwner(v.assigned_to, assignee);
  const visible = items.filter(matchesVisit);
  const calendarVisits = (calendar.data?.items || []).filter(matchesVisit);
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
            {visits.data ? visible.length : '—'}件
          </span>
        </div>
        <div className="filter-bar">
          <label>
            訪問日
            <input
              type="date"
              value={date}
              onChange={(e) => {
                if (e.target.value) setDate(e.target.value);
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
              {assignee !== 'all' && assignee !== 'unassigned' && !visitOwners.has(Number(assignee)) && (
                <option value={assignee}>担当者ID：{assignee}（この月の訪問なし）</option>
              )}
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
        <h3>世帯全体の訪問カレンダー</h3>
        <p className="section-description">閲覧対象の世帯の訪問を表示します。収集担当者と訪問の絞り込みは、カレンダーと下の一覧の両方に反映されます。</p>
        <RemoteStatus remote={calendar} />
        {calendar.data && <VisitCalendar visits={calendarVisits} selectedDate={date} onSelectDate={setDate} showDetails={false} compactSummary detailsTargetId="desk-selected-visits" />}
        <div id="desk-selected-visits" className="calendar-details">
        <h3 aria-live="polite">{visitDate(date)}の訪問予定・実績</h3>
        <RemoteStatus remote={visits} />
        <div className="summary">
          <span>
            表示対象 <strong>{visits.data ? visible.length : '—'}</strong>件
          </span>
          <span>
            未割当{' '}
            <strong>
              {visits.data
                ? visible.filter((v) => v.assigned_to === null).length
                : '—'}
            </strong>
            件
          </span>
          <span>
            未報告{' '}
            <strong>
              {visits.data ? visible.filter((v) => v.unreported).length : '—'}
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
        </div>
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
