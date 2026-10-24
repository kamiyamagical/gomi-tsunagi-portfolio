import {
  type Detail,
  type Household,
  type List,
  type Portal,
  type PublicVisit,
} from './api';
import { resultNames, time, today, visitDate, wasteName } from './display';
import { RemoteStatus, useRemote } from './remote';
import { VisitState } from './visit-components';
import { VisitCalendar } from './visit-calendar';
export function ResultExplanation({ v, showPerformedAt = true }: { v: PublicVisit; showPerformedAt?: boolean }) {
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
      {showPerformedAt && v.performed_at && (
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

export function PortalDetail({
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
      <section className="source" aria-labelledby="portal-calendar-title">
        <h2 id="portal-calendar-title">回収予定と実績のカレンダー</h2>
        {p.calendar_visits ? (
          <VisitCalendar key={id} visits={p.calendar_visits}>
            {(v) => <ResultExplanation v={v} showPerformedAt={false} />}
          </VisitCalendar>
        ) : (
          <p className="notice">カレンダーの情報を取得できません。表示を更新してもう一度お試しください。</p>
        )}
      </section>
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

export function Supporter() {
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
