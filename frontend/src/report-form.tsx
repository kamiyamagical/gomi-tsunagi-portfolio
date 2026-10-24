import { useState, type FormEvent } from 'react';
import { type FieldVisit } from './api';
import { Feedback } from './mutation-feedback';
import {
  format,
  localNow,
  reasonLabels,
  stamp,
  today,
} from './workflow-display';
import { useMutation } from './workflow-mutation';
export function ReportForm({
  v,
  onSaved,
}: {
  v: FieldVisit;
  onSaved: () => void;
}) {
  const [result, setResult] = useState('');
  const [at, setAt] = useState(v.visit_date === today() ? localNow() : '');
  const [reason, setReason] = useState('');
  const [note, setNote] = useState('');
  const [request, setRequest] = useState(false);
  const m = useMutation();
  if (v.result)
    return (
      <section className="source">
        <h2>保存済みの報告</h2>
        <p>{v.report?.note}</p>
        <p>{v.report?.reason ? reasonLabels[v.report.reason] : ''}</p>
        {v.report?.performed_at && (
          <p>実施日時：{format(v.report.performed_at)}（日本時間）</p>
        )}
        {v.report && (
          <p>登録日時：{format(v.report.reported_at)}（日本時間）</p>
        )}
        <p>
          この訪問の報告は登録済みです。訂正・同日の再訪問は今後の対応範囲です。
        </p>
      </section>
    );
  if (v.visit_date > today())
    return <p>未来日の実績は登録できません。訪問日以降に報告してください。</p>;
  const need =
    result === 'unable_to_collect' ||
    (result === 'no_waste' && v.no_waste_action === 'contact_desk') ||
    (result === 'not_visited' && reason !== 'suspension');
  const reasons =
    result === 'unable_to_collect'
      ? [
          ['sorting', '分別不備'],
          ['hazard', '危険物の疑い'],
          ['inaccessible', '接近不可'],
          ['other', 'その他'],
        ]
      : [
          ['weather', '天候'],
          ['route', '経路上の問題'],
          ...(v.schedule_status === 'suspended'
            ? [['suspension', '確定した休止']]
            : []),
          ['other', 'その他'],
        ];
  async function submit(e: FormEvent) {
    e.preventDefault();
    const saved = await m.send(`/visits/${v.id}/report`, 'PUT', {
      result,
      performed_at: result === 'not_visited' ? null : stamp(at),
      reason:
        result === 'no_waste'
          ? 'not_present'
          : result === 'collected'
            ? ''
            : reason,
      note,
      request_followup: need || request,
    });
    if (saved) onSaved();
  }
  return (
    <section className="source">
      <h2>収集結果を報告</h2>
      <div className="result-options">
        {[
          ['collected', '収集済み'],
          ['no_waste', 'ごみなし'],
          ['unable_to_collect', '収集できず'],
          ['not_visited', '未訪問'],
        ].map(([value, label]) => (
          <button
            key={value}
            aria-pressed={result === value}
            onClick={() => {
              setResult(value);
              setReason('');
            }}
            disabled={m.busy}
          >
            {label}
          </button>
        ))}
      </div>
      {result && (
        <form onSubmit={(e) => void submit(e)}>
          {result !== 'not_visited' && (
            <label>
              実施日時（日本時間・訪問日と同日）
              <input
                type="datetime-local"
                step="0.001"
                required
                value={at}
                onChange={(e) => setAt(e.target.value)}
              />
            </label>
          )}
          {(result === 'unable_to_collect' || result === 'not_visited') && (
            <label>
              理由
              <select
                required
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              >
                <option value="">選択してください</option>
                {reasons.map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </select>
            </label>
          )}
          <label>
            状況メモ
            {result === 'unable_to_collect' ||
            (result === 'not_visited' && reason !== 'suspension')
              ? '（必須）'
              : '（任意）'}
            <textarea
              maxLength={1000}
              required={
                result === 'unable_to_collect' ||
                (result === 'not_visited' && reason !== 'suspension')
              }
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
          </label>
          <label className="check">
            <input
              type="checkbox"
              checked={need || request}
              disabled={need}
              onChange={(e) => setRequest(e.target.checked)}
            />
            窓口へ確認を依頼する{need ? '（この結果・世帯方針では必須）' : ''}
          </label>
          {v.schedule_status === 'suspended' && result !== 'not_visited' && (
            <p className="warning">
              休止予定と実訪問の両方を保存し、窓口の確認案件を作成します。
            </p>
          )}
          <Feedback m={m} />
          <button className="primary" disabled={m.busy}>
            {m.busy ? '保存中…' : '内容を確認して送信'}
          </button>
        </form>
      )}
    </section>
  );
}
