import { type ReactNode } from 'react';
import {
  type DeskHousehold,
  type DeskVisit,
  type FieldVisit,
  type PublicVisit,
} from './api';
import { resultNames, time, today } from './display';
export function Assignee({
  id,
  name,
}: {
  id: number | null;
  name?: string | null;
}) {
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

export function VisitState({ v }: { v: PublicVisit }) {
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

export function Work({ data }: { data: FieldVisit | DeskHousehold }) {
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

export function VisitCards({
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
