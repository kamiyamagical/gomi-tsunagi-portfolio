import { useState } from 'react';
import { type List } from './api';
import { useData } from './management-data';
import { Source } from './management-types';
export function SourceStatus() {
  const r = useData<List<Source>>('/municipal-sources');
  const [ward, setWard] = useState('');
  const names = Array.from(
    new Map(
      r.data?.items.map((s) => [
        s.municipality_code,
        s.source?.name || s.municipality_code,
      ]),
    ).entries(),
  );
  const displayTime = (value?: string | null) =>
    value
      ? new Date(value).toLocaleString('ja-JP', { timeZone: 'Asia/Tokyo' })
      : '未確認';
  const labels: Record<string, string> = {
    verified: '確認済み',
    period_unknown: '内容確認済み・対象期間不明',
    out_of_period: '対象期間外',
    review_required: '変更の確認が必要',
    unverified: '未確認',
  };
  return (
    <>
      <a href="/desk">← 窓口ホーム</a>
      <h1>公開資料の確認状況</h1>
      <p>
        取得成功と、日程・利用条件の確認完了は別です。対象期間が不明の資料は確定候補に表示しません。個別の支援予定は合意計画に従います。
      </p>
      <label>
        区で絞り込む
        <select value={ward} onChange={(e) => setWard(e.target.value)}>
          <option value="">すべての区</option>
          {names.map(([code, name]) => (
            <option key={code} value={code}>
              {name}
            </option>
          ))}
        </select>
      </label>
      {r.error && <p role="alert">{r.error}</p>}
      {r.data?.items
        .filter((s) => !ward || s.municipality_code === ward)
        .map((s) => (
          <article className="card" key={s.source_id}>
            <h2>
              {s.source?.name || s.municipality_code} ·{' '}
              {s.source?.title || s.source_id}
            </h2>
            <p>
              内容：{labels[s.status] || s.status} / 取得：
              {(
                {
                  success: '成功',
                  changed: '変更を検知',
                  failed: '失敗',
                  pending: '未取得',
                } as Record<string, string>
              )[s.last_fetch_status] || s.last_fetch_status}
            </p>
            <p>
              取得日時：
              {s.last_fetched_at ? displayTime(s.last_fetched_at) : '未取得'} /
              内容確認日：{displayTime(s.checked_at)}
            </p>
            {s.last_fetch_status === 'failed' && s.last_error && (
              <p>取得失敗の理由：{s.last_error}</p>
            )}
            {s.parse_error && <p>{s.parse_error}</p>}
            {!!s.rule_count && (
              <p>
                原本 {s.source_rows}行 / 変換 {s.rule_count}
                ルール（変換だけでは有効化されません）
              </p>
            )}
            <a href={s.source_url} target="_blank" rel="noreferrer">
              公式資料
            </a>
            {s.source && (
              <p>
                利用条件：
                {(
                  {
                    terms_verified_text_only:
                      '文字情報の利用条件を確認済み（画像等は対象外）',
                    general_policy_restricts_reuse:
                      '一般規約に転載等の制限あり・個別許諾未確認',
                    unverified: '未確認',
                    cc_by_4_0: 'CC BY 4.0',
                    cc_by_2_1_jp: 'CC BY 2.1 JP',
                  } as Record<string, string>
                )[s.source.license_status] || s.source.license_status}
                {s.source.license_url && (
                  <>
                    {' '}
                    · <a href={s.source.license_url}>利用条件の根拠</a>
                  </>
                )}
              </p>
            )}
            {s.document ? (
              <>
                <p>{s.document.coverage_note}</p>
                <p>
                  対象期間：
                  {s.document.period_status === 'not_stated'
                    ? '原本に明記なし'
                    : `${s.document.valid_from}〜${s.document.valid_until_exclusive}（終了日を含まない）`}
                </p>
                <a href={s.document.license_url}>{s.document.license}</a>
              </>
            ) : null}
            {s.source?.unknowns?.map((x) => (
              <p key={x}>{x}</p>
            ))}
          </article>
        ))}
    </>
  );
}
