import { useId, useState, type ReactNode } from 'react';
import type { PublicVisit } from './api';
import { resultNames, today, visitDate } from './display';
import { VisitCards } from './visit-components';

function summary(v: PublicVisit) {
  const schedule = v.schedule_status === 'cancelled' ? '取消' :
    v.schedule_status === 'suspended' ? '休止' : '';
  const result = v.result ? resultNames[v.result] :
    schedule ? '' : v.visit_date > today() ? '実施予定' : '報告待ち';
  return [schedule, result].filter(Boolean).join('・');
}

export function VisitCalendar({ visits, children, selectedDate, onSelectDate, showDetails = true, compactSummary = false, detailsTargetId = 'field-daily-visits' }: {
  visits: PublicVisit[];
  children?: (v: PublicVisit) => ReactNode;
  selectedDate?: string;
  onSelectDate?: (date: string) => void;
  showDetails?: boolean;
  compactSummary?: boolean;
  detailsTargetId?: string;
}) {
  const [localSelected, setLocalSelected] = useState(today);
  const selected = selectedDate ?? localSelected;
  const setSelected = (date: string) => { setLocalSelected(date); onSelectDate?.(date); };
  const month = selected.slice(0, 7);
  const headingId = useId();
  const detailId = useId();
  const [year, monthNumber] = month.split('-').map(Number);
  const offset = new Date(`${month}-01T00:00:00Z`).getUTCDay();
  const length = new Date(Date.UTC(year, monthNumber, 0)).getUTCDate();
  const byDate = new Map<string, PublicVisit[]>();
  for (const v of visits) byDate.set(v.visit_date, [...(byDate.get(v.visit_date) || []), v]);
  const selectedVisits = byDate.get(selected) || [];
  const changeMonth = (delta: number) => {
    setSelected(new Date(Date.UTC(year, monthNumber - 1 + delta, 1)).toISOString().slice(0, 10));
  };
  return (
    <div className="visit-calendar">
      <p className="section-description">日付を選ぶと、下にその日の回収予定・実績が表示されます。登録済みの訪問を予定日で表示しています。</p>
      <div className="calendar-toolbar">
        <h3 id={headingId} aria-live="polite">{year}年{monthNumber}月</h3>
        <div className="calendar-controls">
          <button type="button" onClick={() => changeMonth(-1)}>前月</button>
          <button type="button" onClick={() => setSelected(today())}>今日</button>
          <button type="button" onClick={() => changeMonth(1)}>翌月</button>
        </div>
      </div>
      <div className="calendar-grid" role="group" aria-labelledby={headingId}>
        {['日', '月', '火', '水', '木', '金', '土'].map(day => <span className="calendar-weekday" key={day} aria-hidden="true">{day}</span>)}
        {Array.from({ length: offset }, (_, i) => <span key={`blank-${i}`} />)}
        {Array.from({ length }, (_, i) => {
          const date = `${month}-${String(i + 1).padStart(2, '0')}`;
          const items = byDate.get(date) || [];
          const states = [...new Set(items.map(summary))];
          return <button type="button" key={date} className="calendar-day"
            aria-label={`${visitDate(date)}、${items.length}件${states.length ? `、${states.join('、')}` : ''}`}
            aria-pressed={selected === date} aria-current={date === today() ? 'date' : undefined}
            aria-controls={showDetails ? detailId : detailsTargetId} onClick={() => setSelected(date)}>
            <span className="calendar-number">{i + 1}{date === today() && <small>今日</small>}</span>
            {items.length > 0 && <><span className="calendar-count">{items.length}件</span><span className="calendar-states">{compactSummary && states.length > 1 ? <>{states[0]}<br />ほか{states.length - 1}種</> : states.join(' / ')}</span></>}
          </button>;
        })}
      </div>
      {showDetails && <section id={detailId} className="calendar-details" aria-label="選択した日の回収予定と実績">
        <h3 aria-live="polite">{visitDate(selected)}の予定・実績（{selectedVisits.length}件）</h3>
        {selectedVisits.length ? <VisitCards visits={selectedVisits}>{children}</VisitCards> :
          <p className="empty">この日の回収予定・実績は登録されていません。</p>}
      </section>}
    </div>
  );
}
