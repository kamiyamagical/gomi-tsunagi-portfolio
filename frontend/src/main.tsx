import { StrictMode, useCallback, useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react';
import { createRoot } from 'react-dom/client';
import { api, APIError, type List, type Detail, type Household, type DeskHousehold, type DeskVisit, type FieldVisit, type PublicVisit, type Portal, type Rules } from './api';
import './style.css';
import { SessionContext, useAuthentication } from './session';
import { SuspendForm, DecisionForm, NoticeForm, SuspensionInfo, ReportForm, CaseForm } from './workflow';
import type { Suspension, Case } from './api';

const time = (v: string) => new Intl.DateTimeFormat('ja-JP', { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Asia/Tokyo' }).format(new Date(v));
const today = () => new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Tokyo' }).format(new Date());
const dayNames = ['', '月', '火', '水', '木', '金', '土', '日'];
const days = (v: number[]) => v.map(d => dayNames[d]).join('・');
const resultNames = { collected: '収集済み', no_waste: 'ごみなし', unable_to_collect: '収集できず', not_visited: '未訪問' };
function useRemote<T extends { fetched_at: string }>(path: string) {
  const [state, setState] = useState<{ path: string; data: T | null; error: string; loading: boolean }>({ path, data: null, error: '', loading: true });
  const request = useRef<AbortController | null>(null);
  const refresh = useCallback(async () => {
    request.current?.abort(); const c = new AbortController(); request.current = c;
    setState(s => ({ path, data: s.path === path ? s.data : null, error: '', loading: true }));
    try { const data = await api<T>(path, { signal: c.signal }); if (!c.signal.aborted) setState({ path, data, error: '', loading: false }); }
    catch (e) { if (!c.signal.aborted) setState(s => ({ path, data: e instanceof APIError && [401,403,404].includes(e.status) ? null : s.data, error: e instanceof APIError ? e.message : '通信に失敗しました。接続を確認してください。', loading: false })); }
  }, [path]);
  useEffect(() => {
    void refresh(); const visible = () => { if (document.visibilityState === 'visible') void refresh(); };
    document.addEventListener('visibilitychange', visible);
    return () => { request.current?.abort(); document.removeEventListener('visibilitychange', visible); };
  }, [refresh]);
  return { ...(state.path === path ? state : { data: null, error: '', loading: true }), refresh };
}
function RemoteStatus({ remote }: { remote: { data: { fetched_at: string } | null; error: string; loading: boolean; refresh: () => Promise<void> } }) {
  return <div className="remote"><button disabled={remote.loading} onClick={() => void remote.refresh()}>{remote.loading ? '取得中…' : '表示を更新'}</button>
    {remote.data && <p className="timestamp">取得日時：{time(remote.data.fetched_at)}（日本時間）</p>}
    {remote.error && <div className="error" role="alert">{remote.error}{remote.data && <p>前回取得した情報です。最新の状態を確認できていません。</p>}</div>}</div>;
}
function VisitState({ v }: { v: PublicVisit }) { return <><span className={v.schedule_status === 'suspended' ? 'badge paused' : 'badge'}>{v.schedule_status === 'suspended' ? '休止確定' : '通常予定'}</span><span className="badge">{v.result ? resultNames[v.result] : v.schedule_status === 'suspended' ? '実績なし' : v.visit_date > today() ? '実施予定' : '報告待ち'}</span>{v.suspension_status === 'pending' && <span className="badge paused">休止申請：窓口で確認中</span>}{v.schedule_report_mismatch && <p className="warning">休止予定と実際の訪問が記録されています。{v.followup_status === 'closed' ? '確認結果を記録済み' : '窓口で確認中'}</p>}</>; }
function Work({ data }: { data: FieldVisit | DeskHousehold }) { return <dl>
  <div><dt>住所・部屋</dt><dd>{data.building_address} {data.room}</dd></div><div><dt>合意した置き場所</dt><dd>{data.collection_point}</dd></div>
  <div><dt>作業上の注意</dt><dd>{data.work_notes}</dd></div><div><dt>ごみがない場合</dt><dd>{data.no_waste_action === 'contact_desk' ? '窓口へ確認依頼が必要です' : '結果のみの報告で構いません'}</dd></div>
  {data.map_url && <div><dt>地図</dt><dd><a href={data.map_url} target="_blank" rel="noreferrer">確認済みの建物住所を地図で開く</a></dd></div>}</dl>; }
function VisitCards({ visits, children }: { visits: PublicVisit[]; children?: (v: PublicVisit) => ReactNode }) { return visits.length ? <div className="visit-list">{visits.map(v => <article className="card" key={v.id}><h3>{v.label}</h3><p>{v.visit_date} · 燃やすごみ</p><div><VisitState v={v}/></div>{v.performed_at && <p>実施：{time(v.performed_at)}</p>}{children?.(v)}</article>)}</div> : <p className="empty">対象の訪問はありません。</p>; }
function Login({ onLogin }: { onLogin: (name: string, password: string) => Promise<void> }) {
  const [name, setName] = useState(''); const [password, setPassword] = useState(''); const [busy, setBusy] = useState(false); const [error, setError] = useState('');
  async function submit(e: FormEvent) { e.preventDefault(); if (busy) return; setBusy(true); setError('');
    try { await onLogin(name, password); setPassword(''); }
    catch(e) { setError(e instanceof Error ? e.message : 'ログインできませんでした。'); } finally { setBusy(false); }
  }
  return <section className="login card"><p><a href="/">← トップページへ</a></p><p className="eyebrow">支援の予定と結果をつなぐ</p><h1>ログイン</h1><p>窓口・収集担当者・関係者の共通入口です。</p><form onSubmit={e => void submit(e)}>
    <label>ログイン名<input autoComplete="username" value={name} onChange={e => setName(e.target.value)} required maxLength={100}/></label>
    <label>パスワード<input type="password" autoComplete="current-password" value={password} onChange={e => setPassword(e.target.value)} required maxLength={256}/></label>
    {error && <p role="alert" className="error">{error}</p>}<button className="primary" disabled={busy}>{busy ? '確認中…' : 'ログイン'}</button></form><p className="muted">支援を受けるご本人のアカウントは必要ありません。</p></section>;
}
function DeskDetail({ id }: { id: string }) {
  const detail = useRemote<Detail<DeskHousehold>>(`/households/${encodeURIComponent(id)}`); const rules = useRemote<Rules>('/collection-rules');
  const planned = useRemote<List<DeskVisit>>(`/visits?household_id=${encodeURIComponent(id)}`);
  const h = detail.data?.data; const rule = rules.data?.items.find(r => r.district === h?.district);
  const candidates: string[] = []; if (rule) { for (let i=0;i<28;i++) { const d = new Date(`${today()}T00:00:00+09:00`); d.setUTCDate(d.getUTCDate()+i); const iso = d.toLocaleDateString('sv-SE', {timeZone:'Asia/Tokyo'}); const weekday = new Date(`${iso}T00:00:00Z`).getUTCDay() || 7; if (rule.weekdays.includes(weekday)) candidates.push(iso); } }
  return <><a href="/desk">← 窓口ホーム</a><h1>{h?.label || '世帯詳細'}</h1><RemoteStatus remote={detail}/>{h && <>
    <section className="card"><h2>支援情報</h2><Work data={h}/><dl><div><dt>本人への連絡方法</dt><dd>{h.contact_method === 'phone' ? '電話' : h.contact_method}</dd></div><div><dt>連絡先</dt><dd>{h.private_contact}</dd></div></dl></section>
    <section className="source"><h2>合意済みの支援計画</h2>{h.plans.map(p => <article className="card" key={p.id}><h3>計画 {p.id}</h3>{p.needs_review && <p className="warning">公開曜日が変更されています。計画の見直しが必要です。合意曜日と既存予定は維持しています。確認時：{days(p.confirmed_public_weekdays)} → 現在：{days(p.current_public_weekdays)}</p>}<p>合意曜日：{days(p.agreed_weekdays)}</p><p>有効期間：{p.valid_from} 〜 {p.valid_until_exclusive}（終了日は含みません）</p><p>担当：{p.assigned_to === null ? '未割当' : `担当者 ${p.assigned_to}`}</p></article>)}</section>
    <section className="source"><h2>この世帯の訪問と休止</h2><RemoteStatus remote={planned}/><VisitCards visits={planned.data?.items || []}>{v=><SuspensionLinks v={v as DeskVisit}/>}</VisitCards><SuspendForm household={h.id} visits={planned.data?.items || []}/></section>
    <section className="source"><h2>この世帯の公開収集ルール</h2><RemoteStatus remote={rules}/>{rule && <><p>{h.district}：{days(rule.weekdays)}</p><p><strong>公開曜日に基づく候補（確定した訪問予定ではありません）</strong></p><p>{candidates.join('、')}</p><p className="muted">年末年始等の例外確認と、個別の支援合意が必要です。</p><a href={rules.data?.dataset.source_url}>中央区の原データ（CSV）</a><p className="muted">中央区「ごみと資源の収集曜日」を改変して利用。CC BY 4.0。</p></>}</section>
  </>}</>;
}
function SuspensionLinks({v}:{v:DeskVisit}) { return <div>{v.pending_suspension_ids.map(id=><p key={id}><a href={`/desk?suspension=${id}`}>申請{id}：未判断{v.visit_date<=today()?'（期限超過）':''}</a></p>)}{v.undelivered_suspension_ids.map(id=><p key={id}><a href={`/desk?suspension=${id}`}>申請{id}：本人への結果未伝達</a></p>)}</div>; }
function SuspensionPage({id}:{id:string}) { const remote=useRemote<Detail<Suspension>>(`/suspensions/${encodeURIComponent(id)}`);const s=remote.data?.data;return <><a href="/desk">← 窓口ホーム</a><RemoteStatus remote={remote}/>{s&&<><SuspensionInfo s={s}/><a href={`/desk?household=${s.household_id}`}>世帯の訪問一覧へ</a><section className="source">{s.status==='pending'?<DecisionForm s={s} onSaved={()=>void remote.refresh()}/>:<NoticeForm s={s} onSaved={()=>void remote.refresh()}/>}</section></>}</>; }
function CasesPage({status}:{status:string}){const remote=useRemote<List<Case>>(`/followup-cases?status=${status==='closed'?'closed':'open'}`);return <><a href="/desk">← 窓口ホーム</a><h1>確認案件</h1><nav><a href="/desk?cases=open">未解決</a> · <a href="/desk?cases=closed">確認結果を記録済み</a></nav><RemoteStatus remote={remote}/>{remote.data?.items.length===0&&<p>対象の案件はありません。</p>}{remote.data?.items.map(c=><CaseForm key={c.id} c={c} onSaved={()=>void remote.refresh()}/>)}</>;}
function Waiting({title,remote}:{title:string;remote:ReturnType<typeof useRemote<List<DeskVisit>>>}){return <section className="source"><h2>{title}（過去分を含む） · {remote.data?.items.length ?? '—'}訪問</h2><RemoteStatus remote={remote}/>{remote.data?.items.map(v=><div className="card" key={v.id}><strong>{v.label} · {v.visit_date}</strong>{v.pending_suspension_ids.length>0&&v.visit_date<=today()&&<p className="warning">判断期限を過ぎています。理由を記録して却下し、本人へ結果を連絡してください。</p>}<SuspensionLinks v={v}/></div>)}</section>;}
function Desk() {
  const [date,setDate] = useState(today); const [q,setQ] = useState(''); const [filter,setFilter] = useState('all');
  const households = useRemote<List<Household>>('/households'); const visits = useRemote<List<DeskVisit>>(`/visits?date=${date}`); const rules = useRemote<Rules>('/collection-rules');
  const pending=useRemote<List<DeskVisit>>('/visits?waiting=pending');const undelivered=useRemote<List<DeskVisit>>('/visits?waiting=undelivered');const cases=useRemote<List<Case>>('/followup-cases?status=open');
  const params=new URLSearchParams(location.search);const id=params.get('household');const suspension=params.get('suspension');const caseStatus=params.get('cases');if(suspension)return <SuspensionPage id={suspension}/>;if(caseStatus)return <CasesPage status={caseStatus}/>;if(id)return <DeskDetail id={id}/>;
  const items = visits.data?.items || []; const review = households.data?.items.filter(h => h.needs_review) || [];
  return <><p className="eyebrow">窓口</p><h1>予定と対応の確認</h1>
    {rules.error && <p className="error" role="alert">公開データの状態を確認できません。{rules.error}</p>}
    {rules.data?.import.last_run_status === 'failed' && <p className="warning">直近の公開データ取込に失敗しています。最終成功：{time(rules.data.import.last_success_at)}</p>}
    {rules.data?.import.stale && <p className="warning">公開データの確認成功から72時間以上が経過しています。</p>}
    <nav className="notice"><a href="/desk?cases=open">未解決の確認案件：{cases.data?.items.length ?? "—"}件</a>{cases.error&&<p role="alert">{cases.error}</p>}</nav><Waiting title="未判断の休止" remote={pending}/><Waiting title="本人への結果未伝達" remote={undelivered}/>
    <section className="source"><h2>世帯を探す</h2><label>世帯名・識別名<input type="search" value={q} onChange={e=>setQ(e.target.value)}/></label><RemoteStatus remote={households}/>
    {review.length>0 && <div className="warning"><strong>支援計画の見直し：{review.length}世帯</strong>{review.map(h=><p key={h.id}><a href={`/desk?household=${h.id}`}>{h.label}の変更を確認</a></p>)}</div>}
    <div className="households">{households.data?.items.filter(h=>h.label.includes(q)).map(h=><a key={h.id} href={`/desk?household=${h.id}`}>{h.label}{h.needs_review?' · 見直し必要':''}</a>)}</div></section>
    <section className="source"><h2>日付別の訪問</h2><label>訪問日<input type="date" value={date} onChange={e=>setDate(e.target.value)}/></label><RemoteStatus remote={visits}/>
    <div className="summary"><span>全体 {items.length}件</span><span>未割当 {items.filter(v=>v.assigned_to===null).length}件</span><span>未報告 {items.filter(v=>v.unreported).length}件</span></div>
    <label>表示する訪問<select value={filter} onChange={e=>setFilter(e.target.value)}><option value="all">すべて</option><option value="unassigned">未割当</option><option value="unreported">未報告</option></select></label>
    <VisitCards visits={items.filter(v=>filter==='all'||(filter==='unassigned'?v.assigned_to===null:v.unreported))}>{v=><><a href={`/desk?household=${v.household_id}`}>世帯詳細を確認</a><SuspensionLinks v={v as DeskVisit}/></>}</VisitCards></section>
  </>;
}
function Field() {
  const params = new URLSearchParams(location.search); const [date,setDate]=useState(params.get('date') || today()); const id=params.get('visit');
  const remote=useRemote<List<FieldVisit>>(`/visits?date=${encodeURIComponent(date)}${id?`&id=${encodeURIComponent(id)}`:''}`); const items=remote.data?.items || [];
  return <><p className="eyebrow">収集担当者</p><h1>{id?'担当訪問の詳細':'自分の担当訪問'}</h1>{id?<a href={`/field?date=${date}`}>← 担当一覧</a>:<label>担当日<input type="date" value={date} onChange={e=>setDate(e.target.value)}/></label>}<RemoteStatus remote={remote}/>
    {id?items.map(v=><article className="card" key={v.id}><h2>{v.label}</h2><p>{v.visit_date}</p><VisitState v={v}/><Work data={v}/><ReportForm v={v} onSaved={()=>void remote.refresh()}/></article>):<>
      <h2>作業対象 · {items.filter(v=>v.schedule_status==='scheduled').length}件</h2><VisitCards visits={items.filter(v=>v.schedule_status==='scheduled')}>{v=><a href={`/field?date=${date}&visit=${v.id}`}>作業情報を確認</a>}</VisitCards>
      <section className="source"><h2>休止 · {items.filter(v=>v.schedule_status==='suspended').length}件</h2><VisitCards visits={items.filter(v=>v.schedule_status==='suspended')}>{v=><a href={`/field?date=${date}&visit=${v.id}`}>休止中の訪問を確認</a>}</VisitCards></section>
    </>}</>;
}
function PortalDetail({ id }: { id: string }) { const remote=useRemote<Detail<Portal>>(`/portal/households/${encodeURIComponent(id)}`); const p=remote.data?.data;
  return <><a href="/supporter">← 世帯を選び直す</a><h1>{p?.label || '支援の予定と結果'}</h1><RemoteStatus remote={remote}/>{p&&<>
    <h2>次回の予定</h2>{p.next_visit?<VisitCards visits={[p.next_visit]}/>:<p className="empty">予定が登録されていません。支援終了を示すものではありません。</p>}
    <section className="source"><h2>休止の申請中</h2><VisitCards visits={p.pending}/></section><section className="source"><h2>休止日</h2><VisitCards visits={p.suspended}/></section><section className="source"><h2>最近の結果（最大10件）</h2><VisitCards visits={p.recent}/></section><aside className="notice">{p.desk_contact}</aside>
  </>}</>;
}
function Supporter() { const remote=useRemote<List<Household>>('/portal/households'); const id=new URLSearchParams(location.search).get('household');if(id)return <PortalDetail id={id}/>;
  return <><p className="eyebrow">家族・関係者</p><h1>支援を受ける世帯を選択</h1><RemoteStatus remote={remote}/><div className="households">{remote.data?.items.map(h=><a key={h.id} href={`/supporter?household=${h.id}`}>{h.label}の予定と結果</a>)}</div>{remote.data?.items.length===0&&<p className="empty">現在、閲覧を許可された世帯はありません。</p>}</>;
}
function AuthenticatedApp() {
  const { session, checking, error, busy, login, logout } = useAuthentication();
  return <><header className="brand"><div className="container"><span className="brand-mark" aria-hidden="true">つ</span><a className="brand-link" href="/">ごみつなぎ</a>{session&&<div className="account"><span>{session.account.name}</span><button disabled={busy} onClick={()=>void logout()}>ログアウト</button></div>}</div></header><main className="container">{error&&<p className="error" role="alert">{error}</p>}{checking?<p>ログイン状態を確認しています…</p>:!session?<Login onLogin={login}/>:<SessionContext.Provider value={session}><div key={session.account.id}>{session.account.role==='desk'?<Desk/>:session.account.role==='field'?<Field/>:<Supporter/>}</div></SessionContext.Provider>}<footer>架空データを使用した検証環境です。</footer></main></>;
}
function PublicHome() {
  return <>
    <header className="brand"><div className="container"><span className="brand-mark" aria-hidden="true">つ</span><a className="brand-link" href="/">ごみつなぎ</a><a className="home-login" href="/login">ログイン</a></div></header>
    <main className="container public-home">
      <section className="home-hero" aria-labelledby="home-title">
        <p className="eyebrow">ごみ出し支援サービス</p>
        <h1 id="home-title">ごみ出しの支援を、<br/>人と人でつないでいく。</h1>
        <p className="home-lead">ひとりでのごみ出しが難しい方のために。<br/>窓口・収集担当者・家族や関係者が、支援の予定と結果を共有します。</p>
        <p className="home-assurance">支援を受けるご本人のスマートフォンやアカウントは必要ありません。</p>
        <div className="home-actions"><a className="home-button" href="/login">利用者ログイン</a><a href="#how-it-works">支援の流れを見る ↓</a></div>
      </section>
      <section className="home-section" aria-labelledby="roles-title"><h2 id="roles-title">それぞれの立場から、支援をつなぐ</h2>
        <div className="cards">
          <article className="card"><p className="eyebrow">窓口</p><h3>予定と相談をまとめる</h3><p>本人と合意した支援計画を確認し、休止の相談や、対応が必要な報告を受け付けます。</p></article>
          <article className="card"><p className="eyebrow">収集担当者</p><h3>担当の訪問を確認する</h3><p>訪問日と合意した置き場所を確認し、ごみの収集結果を記録します。</p></article>
          <article className="card"><p className="eyebrow">家族・関係者</p><h3>予定と結果を見守る</h3><p>閲覧を許可された世帯の、次回の予定・休止日・最近の結果を確認できます。</p></article>
        </div>
      </section>
      <section className="home-section" id="how-it-works" aria-labelledby="flow-title"><h2 id="flow-title">支援の流れ</h2>
        <ol className="home-steps">
          <li><h3>窓口と相談する</h3><p>支援の曜日やごみの置き場所、連絡方法を相談して決めます。</p></li>
          <li><h3>合意した場所から収集する</h3><p>収集担当者が予定を確認して訪問し、結果を記録します。</p></li>
          <li><h3>結果を共有し、必要な対応へ</h3><p>窓口と許可された家族・関係者が結果を確認。対応が必要なときは窓口が確認を進めます。</p></li>
        </ol>
      </section>
      <aside className="notice"><h2>支援の相談・お休みの連絡について</h2><p>支援を受けている方は、事前に案内された窓口へご連絡ください。ご本人への連絡は、合意した方法で行います。</p><p>このサイトは架空データを使用した検証環境です。実際の支援申込みは受け付けていません。</p></aside>
      <footer>ごみつなぎ · 支援の予定と結果をつなぐ</footer>
    </main>
  </>;
}
export function App() {
  return location.pathname === '/' ? <PublicHome/> : <AuthenticatedApp/>;
}
const root = document.getElementById('root');
if (root) createRoot(root).render(<StrictMode><App/></StrictMode>);
