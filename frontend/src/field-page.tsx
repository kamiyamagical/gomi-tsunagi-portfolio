import { useState } from 'react';
import { type FieldVisit, type List } from './api';
import { today, visitDate, wasteName } from './display';
import { VisitCalendar } from './visit-calendar';
import { RemoteStatus, useRemote } from './remote';
import { useSession } from './session';
import { Assignee, VisitCards, VisitState, Work } from './visit-components';
import { ReportForm } from './workflow';
function FieldCalendar({ date, onSelect }: { date: string; onSelect: (date: string) => void }) {
  const remote = useRemote<List<FieldVisit>>(`/visits?month=${date.slice(0, 7)}`);
  return <section className="source" aria-label="自分の担当訪問カレンダー">
    <h2>担当訪問のカレンダー</h2>
    <RemoteStatus remote={remote} />
    {remote.data && <VisitCalendar visits={remote.data.items} selectedDate={date} onSelectDate={onSelect} showDetails={false} compactSummary />}
  </section>;
}
export function Field() {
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
              onChange={(e) => { if (e.target.value) setDate(e.target.value); }}
            />
          </label>
          {date !== today() && (
            <button onClick={() => setDate(today())}>今日に戻る</button>
          )}
        </div>
      )}
      {!id && <FieldCalendar date={date} onSelect={setDate} />}
      <div id="field-daily-visits" className="calendar-details">
      {!id && <h2 aria-live="polite">{visitDate(date)}の訪問予定・実績</h2>}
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
      </div>
    </>
  );
}
