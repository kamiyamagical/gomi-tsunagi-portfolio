import { useState, type FormEvent } from 'react';
import {
  type DeskHousehold,
  type Detail,
  type List,
  type Plan,
  type Receipt,
} from './api';
import { useData } from './management-data';
import {
  dateNow,
  futureYear,
  recurrenceLabel,
  tomorrow,
} from './management-display';
import { useMutation } from './mutation';
import { Preview, Recurrence, Source } from './management-types';
export function PlanEditor({
  householdId,
  planId,
}: {
  householdId: string;
  planId?: string;
}) {
  const h = useData<Detail<DeskHousehold>>(
    `/households/${encodeURIComponent(householdId)}`,
  );
  return (
    <>
      <a href={`/desk?household=${householdId}`}>← 世帯詳細</a>
      <h1>{planId ? '支援計画の変更' : '支援計画の作成'}</h1>
      {h.error && <p role="alert">{h.error}</p>}
      {h.data &&
        planId &&
        !h.data.data.plans.some((p) => String(p.id) === planId) && (
          <p role="alert">指定された計画が見つかりません。</p>
        )}
      {h.data &&
        (!planId || h.data.data.plans.some((p) => String(p.id) === planId)) && (
          <PlanForm
            key={`${householdId}-${planId}`}
            household={h.data.data}
            plan={h.data.data.plans.find((p) => String(p.id) === planId)}
          />
        )}
    </>
  );
}

export function PlanForm({
  household: h,
  plan,
}: {
  household: DeskHousehold;
  plan?: Plan;
}) {
  const code = h.municipality_code || '13102';
  const sources = useData<List<Source>>(
    `/collection-areas?municipality_code=${code}`,
  );
  const assignees = useData<List<{ id: number; name: string }>>(
    `/assignees?municipality_code=${code}`,
  );
  const [form, setForm] = useState({
    household_id: h.id,
    waste_type: plan?.waste_type || 'burnable',
    category_label: plan?.category_label || '燃やすごみ',
    area_key: plan?.area_key || h.district,
    municipal_dataset_id: plan?.municipal_dataset_id || 0,
    recurrence:
      plan?.recurrence ||
      ({ kind: 'weekly', weekdays: plan?.agreed_weekdays || [] } as Recurrence),
    valid_from: tomorrow(),
    valid_until_exclusive: plan?.valid_until_exclusive || futureYear(),
    assigned_to: plan?.assigned_to || 0,
    agreement_note: plan?.agreement_note || '',
    area_evidence: '',
    area_checked_on: dateNow(),
    expected_version: plan?.version || 0,
  });
  const [preview, setPreview] = useState<Preview | null>(null);
  const [confirmed, setConfirmed] = useState(false);
  const mutation = useMutation(true, '保存できませんでした');
  function set(key: string, value: unknown) {
    setForm((f) => ({ ...f, [key]: value }));
    setPreview(null);
    setConfirmed(false);
  }
  function schedule(value: Recurrence) {
    set('recurrence', value);
  }
  const rules =
    sources.data?.items.flatMap((s) =>
      s.status === 'verified' && s.document
        ? s.document.rules.map((r) => ({ s, r }))
        : [],
    ) || [];
  function selectRule(value: string) {
    const entry = rules.find(
      ({ s, r }) => `${s.dataset_id}:${r.area_key}:${r.category_id}` === value,
    );
    if (!entry) {
      set('municipal_dataset_id', 0);
      return;
    }
    const { s, r } = entry;
    setForm((f) => ({
      ...f,
      municipal_dataset_id: s.dataset_id!,
      area_key: r.area_key,
      waste_type: r.category_id,
      category_label: r.category_label,
      recurrence: r.schedule,
    }));
    setPreview(null);
    setConfirmed(false);
  }
  async function submit(e: FormEvent) {
    e.preventDefault();
    if (mutation.busy) return;
    const result = await mutation.send<Preview>(
      plan ? `/plans/${plan.id}/preview` : '/plans/preview',
      'POST',
      form,
    );
    if (result) setPreview(result);
  }
  async function save() {
    if (!preview || !confirmed || mutation.busy) return;
    const r = await mutation.send<Receipt>(
      plan ? `/plans/${plan.id}` : '/plans',
      plan ? 'PATCH' : 'POST',
      { ...form, preview_token: preview.preview_token },
    );
    if (r) location.href = `/desk?household=${h.id}`;
  }
  const toggles = (values: number[], n: number) =>
    values.includes(n) ? values.filter((x) => x !== n) : [...values, n].sort();
  const r = form.recurrence;
  return (
    <>
      <p>
        {h.label}
        の合意内容を登録します。公開資料の選択だけでは訪問を確定しません。
      </p>
      {(sources.error || assignees.error) && (
        <p role="alert">{sources.error || assignees.error}</p>
      )}
      <form className="card management-form" onSubmit={(e) => void submit(e)}>
        <fieldset disabled={mutation.busy}>
          <label>
            確認済み公開ルール
            <select
              value={
                form.municipal_dataset_id
                  ? `${form.municipal_dataset_id}:${form.area_key}:${form.waste_type}`
                  : ''
              }
              onChange={(e) => selectRule(e.target.value)}
            >
              <option value="">
                個別確認した合意を登録（公開ルール未確認）
              </option>
              {rules
                .filter(({ r }) => !plan || r.category_id === plan.waste_type)
                .map(({ s, r }) => (
                  <option
                    key={`${s.dataset_id}:${r.area_key}:${r.category_id}`}
                    value={`${s.dataset_id}:${r.area_key}:${r.category_id}`}
                  >
                    {r.area_label} / {r.category_label} {r.scope_note}
                    {r.requires_confirmation
                      ? '（建物等の個別確認が必要）'
                      : ''}
                  </option>
                ))}
            </select>
          </label>
          {sources.data?.items.map((s) => (
            <p key={s.source_id}>
              <a href={s.source_url} target="_blank" rel="noreferrer">
                公式資料を確認
              </a>{' '}
              · {s.status === 'verified' ? '確認済み' : '日程の確認が必要'}
              {s.document && ` · ${s.document.coverage_note}`}
            </p>
          ))}
          {!form.municipal_dataset_id && (
            <p className="warning">
              公開日程の確認済みデータとしては登録されません。公式資料や個別確認の根拠を記録してください。
            </p>
          )}
          <label>
            収集区分
            <select
              disabled={!!plan || !!form.municipal_dataset_id}
              value={form.waste_type}
              onChange={(e) => {
                set('waste_type', e.target.value);
                set(
                  'category_label',
                  (
                    {
                      burnable: '燃やすごみ',
                      nonburnable: '燃やさないごみ',
                      resources: '資源',
                      plastic: 'プラスチック',
                      paper: '古紙',
                      bottles: 'びん',
                      cans: '缶',
                      pet: 'ペットボトル',
                    } as Record<string, string>
                  )[e.target.value],
                );
              }}
            >
              {Object.entries({
                burnable: '可燃',
                nonburnable: '不燃',
                resources: '資源',
                plastic: 'プラスチック',
                paper: '古紙',
                bottles: 'びん',
                cans: '缶',
                pet: 'ペットボトル',
                [form.waste_type]: form.category_label,
              }).map(([key, value]) => (
                <option key={key} value={key}>
                  {value}
                </option>
              ))}
            </select>
          </label>
          <label>
            この区での収集区分名
            <input
              required
              maxLength={100}
              value={form.category_label}
              onChange={(e) => set('category_label', e.target.value)}
            />
          </label>
          <label>
            確認した収集地域
            <input
              required
              maxLength={200}
              value={form.area_key}
              onChange={(e) => set('area_key', e.target.value)}
            />
          </label>
          <label>
            地域・建物例外の確認根拠
            <textarea
              required
              maxLength={1000}
              value={form.area_evidence}
              onChange={(e) => set('area_evidence', e.target.value)}
            />
          </label>
          <label>
            地域の確認日
            <input
              required
              type="date"
              max={dateNow()}
              value={form.area_checked_on}
              onChange={(e) => set('area_checked_on', e.target.value)}
            />
          </label>
          <label>
            日程の指定
            <select
              value={r.kind}
              onChange={(e) =>
                schedule({ kind: e.target.value as Recurrence['kind'] })
              }
            >
              <option value="weekly">毎週</option>
              <option value="monthly">毎月の第N曜日</option>
              <option value="biweekly">基準日から隔週</option>
              <option value="dates">指定日</option>
            </select>
          </label>
          {(r.kind === 'weekly' || r.kind === 'monthly') && (
            <fieldset>
              <legend>曜日</legend>
              {['月', '火', '水', '木', '金', '土', '日'].map((name, i) => (
                <label className="inline-check" key={name}>
                  <input
                    type={r.kind === 'monthly' ? 'radio' : 'checkbox'}
                    name="weekday"
                    checked={r.weekdays?.includes(i + 1) || false}
                    onChange={() =>
                      schedule({
                        ...r,
                        weekdays:
                          r.kind === 'monthly'
                            ? [i + 1]
                            : toggles(r.weekdays || [], i + 1),
                      })
                    }
                  />
                  {name}
                </label>
              ))}
            </fieldset>
          )}
          {r.kind === 'monthly' && (
            <fieldset>
              <legend>月内の回数</legend>
              {[1, 2, 3, 4, 5].map((n) => (
                <label className="inline-check" key={n}>
                  <input
                    type="checkbox"
                    checked={r.ordinals?.includes(n) || false}
                    onChange={() =>
                      schedule({ ...r, ordinals: toggles(r.ordinals || [], n) })
                    }
                  />
                  第{n}
                </label>
              ))}
            </fieldset>
          )}
          {r.kind === 'biweekly' && (
            <label>
              隔週の基準日
              <input
                required
                type="date"
                value={r.anchor || ''}
                onChange={(e) => schedule({ ...r, anchor: e.target.value })}
              />
            </label>
          )}
          {r.kind === 'dates' && (
            <label>
              指定日（YYYY-MM-DDをカンマ区切り）
              <input
                required
                value={r.dates?.join(',') || ''}
                onChange={(e) =>
                  schedule({
                    ...r,
                    dates: e.target.value.split(',').map((x) => x.trim()),
                  })
                }
              />
            </label>
          )}
          {(['include', 'exclude'] as const).map((key) => (
            <label key={key}>
              {key === 'include' ? '追加する日' : '除外する日'}
              （YYYY-MM-DDをカンマ区切り）
              <input
                value={r[key]?.join(',') || ''}
                onChange={(e) =>
                  schedule({
                    ...r,
                    [key]: e.target.value
                      ? e.target.value.split(',').map((x) => x.trim())
                      : [],
                  })
                }
              />
            </label>
          ))}
          <label>
            適用開始日
            <input
              required
              type="date"
              min={tomorrow()}
              value={form.valid_from}
              onChange={(e) => set('valid_from', e.target.value)}
            />
          </label>
          <label>
            終了日（この日は含まない）
            <input
              required
              type="date"
              value={form.valid_until_exclusive}
              onChange={(e) => set('valid_until_exclusive', e.target.value)}
            />
          </label>
          <label>
            現場担当者
            <select
              value={form.assigned_to}
              onChange={(e) => set('assigned_to', Number(e.target.value))}
            >
              <option value={0}>未割当</option>
              {assignees.data?.items.map((a) => (
                <option value={a.id} key={a.id}>
                  {a.name}
                </option>
              ))}
            </select>
          </label>
          <label>
            本人との合意内容・公開日程と異なる場合の理由
            <textarea
              required
              maxLength={1000}
              value={form.agreement_note}
              onChange={(e) => set('agreement_note', e.target.value)}
            />
          </label>
          <button type="submit">変更内容を確認</button>
        </fieldset>
      </form>
      {mutation.error && (
        <p className="error" role="alert">
          {mutation.error}
        </p>
      )}
      {preview && (
        <section className="card">
          <h2>保存前の確認</h2>
          <p>
            {recurrenceLabel(r)} / {form.category_label}
          </p>
          <p>追加日：{preview.added.join('、') || 'なし'}</p>
          <p>変更する訪問：{preview.changed.join('、') || 'なし'}</p>
          <p>取消する訪問：{preview.cancelled.join('、') || 'なし'}</p>
          {preview.blocked.length > 0 ? (
            <p className="error">
              関連記録があるため変更できない訪問：{preview.blocked.join('、')}
            </p>
          ) : (
            <>
              <label>
                <input
                  type="checkbox"
                  checked={confirmed}
                  onChange={(e) => setConfirmed(e.target.checked)}
                />
                本人との合意と、上記の変更内容を確認した
              </label>
              <button
                disabled={mutation.busy || !confirmed}
                onClick={() => void save()}
              >
                確認した計画を保存
              </button>
            </>
          )}
        </section>
      )}
    </>
  );
}
