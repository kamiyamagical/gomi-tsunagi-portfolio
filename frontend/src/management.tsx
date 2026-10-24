import { useEffect, useState, useRef, type FormEvent } from 'react';
import {
  api,
  type Detail,
  type List,
  type DeskHousehold,
  type Plan,
  type Receipt,
} from './api';
import { useSession } from './session';
export interface Recurrence {
  kind: 'weekly' | 'monthly' | 'biweekly' | 'dates';
  weekdays?: number[];
  ordinals?: number[];
  anchor?: string;
  dates?: string[];
  include?: string[];
  exclude?: string[];
}
interface Municipality {
  code: string;
  name: string;
  no_waste_actions: string[];
}
interface Rule {
  area_key: string;
  area_label: string;
  scope_note: string;
  category_id: string;
  category_label: string;
  schedule: Recurrence;
  requires_confirmation: boolean;
}
interface Source {
  last_error?: string;
  source?: {
    name: string;
    title?: string;
    kind: string;
    unknowns?: string[];
    license_status: string;
    license_url?: string;
  };
  parse_status?: string;
  parse_error?: string;
  rule_count?: number;
  source_rows?: number;
  municipality_code: string;
  source_id: string;
  source_url: string;
  dataset_id: number | null;
  status: string;
  last_fetch_status: string;
  last_fetched_at?: string | null;
  checked_at: string | null;
  pending_count: number;
  document: {
    period_status?: string;
    rules: Rule[];
    valid_from: string;
    valid_until_exclusive: string;
    coverage_note: string;
    license: string;
    license_url: string;
  } | null;
}
interface Preview {
  added: string[];
  changed: number[];
  cancelled: number[];
  blocked: number[];
  preview_token: string;
}
const dateNow = () =>
  new Date().toLocaleDateString('sv-SE', { timeZone: 'Asia/Tokyo' });
const tomorrow = () => {
  const d = new Date(`${dateNow()}T00:00:00+09:00`);
  d.setUTCDate(d.getUTCDate() + 1);
  return d.toLocaleDateString('sv-SE', { timeZone: 'Asia/Tokyo' });
};
const futureYear = () => {
  const d = new Date(`${dateNow()}T00:00:00+09:00`);
  d.setUTCFullYear(d.getUTCFullYear() + 1);
  return d.toLocaleDateString('sv-SE', { timeZone: 'Asia/Tokyo' });
};
export function recurrenceLabel(r?: Recurrence | null, days: number[] = []) {
  const names = ['', '月', '火', '水', '木', '金', '土', '日'];
  if (!r || r.kind === 'weekly')
    return `毎週 ${(r?.weekdays || days).map((d) => names[d]).join('・')}`;
  if (r.kind === 'monthly')
    return `毎月 第${r.ordinals?.join('・')}${r.weekdays?.map((d) => names[d]).join('')}曜日`;
  if (r.kind === 'biweekly') return `${r.anchor}を基準に隔週`;
  return `指定日：${r.dates?.join('、')}`;
}
function useData<T>(path: string) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState('');
  useEffect(() => {
    const c = new AbortController();
    setData(null);
    setError('');
    api<T>(path, { signal: c.signal })
      .then((x) => {
        if (!c.signal.aborted) setData(x);
      })
      .catch((e) => {
        if (!c.signal.aborted) setError(e.message);
      });
    return () => c.abort();
  }, [path]);
  return { data, error };
}
function useMutation() {
  const { csrf_token } = useSession();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const attempt = useRef({ body: '', key: '' });
  const sending = useRef(false);
  async function send<T>(path: string, method: string, value: unknown) {
    if (sending.current) return null;
    sending.current = true;
    const body = JSON.stringify(value);
    const key =
      body === attempt.current.body ? attempt.current.key : crypto.randomUUID();
    attempt.current = { body, key };
    setBusy(true);
    setError('');
    try {
      return await api<Detail<T>>(path, {
        method,
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': csrf_token,
          'Idempotency-Key': key,
        },
        body,
      });
    } catch (e) {
      setError(e instanceof Error ? e.message : '保存できませんでした');
      return null;
    } finally {
      sending.current = false;
      setBusy(false);
    }
  }
  return { busy, error, send };
}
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
const emptyHousehold = {
  municipality_code: '',
  label: '',
  district: '',
  building_address: '',
  address_verified: false,
  room: '',
  collection_point: '',
  work_notes: '',
  contact_method: 'phone',
  private_contact: '',
  no_waste_action: 'report_only',
  eligibility_confirmed: false,
  expected_version: 0,
};
export function HouseholdEditor({ id }: { id?: string }) {
  const r = useData<List<Municipality>>('/municipalities');
  const existing = useData<Detail<DeskHousehold>>(
    id ? `/households/${encodeURIComponent(id)}` : '/session',
  );
  const [form, setForm] = useState(emptyHousehold);
  const mutation = useMutation();
  useEffect(() => {
    if (id && existing.data) {
      const h = existing.data.data;
      setForm({
        municipality_code: h.municipality_code || '13102',
        label: h.label,
        district: h.district,
        building_address: h.building_address,
        address_verified: h.address_verified || false,
        room: h.room,
        collection_point: h.collection_point,
        work_notes: h.work_notes,
        contact_method: h.contact_method,
        private_contact: h.private_contact,
        no_waste_action: h.no_waste_action,
        eligibility_confirmed: false,
        expected_version: h.version || 1,
      });
    }
  }, [id, existing.data]);
  useEffect(() => {
    if (!id && r.data?.items.length)
      setForm((f) => ({
        ...f,
        municipality_code: f.municipality_code || r.data!.items[0].code,
      }));
  }, [id, r.data]);
  const set = (key: string, value: string | boolean) =>
    setForm((f) => ({ ...f, [key]: value }));
  async function submit(e: FormEvent) {
    e.preventDefault();
    if (mutation.busy) return;
    const saved = await mutation.send<Receipt>(
      id ? `/households/${id}` : '/households',
      id ? 'PATCH' : 'POST',
      form,
    );
    if (saved) location.href = `/desk?household=${saved.data.id}`;
  }
  return (
    <>
      <a href={id ? `/desk?household=${id}` : '/desk'}>← 戻る</a>
      <h1>{id ? '世帯情報の変更' : '支援世帯の登録'}</h1>
      {(r.error || existing.error) && (
        <p role="alert">{r.error || existing.error}</p>
      )}
      <form className="card management-form" onSubmit={(e) => void submit(e)}>
        <fieldset disabled={mutation.busy || !!(id && !existing.data)}>
          <label>
            担当区
            <select
              required
              disabled={!!id}
              value={form.municipality_code}
              onChange={(e) => set('municipality_code', e.target.value)}
            >
              <option value="">選択してください</option>
              {r.data?.items.map((m) => (
                <option key={m.code} value={m.code}>
                  {m.name}
                </option>
              ))}
            </select>
          </label>
          {(
            [
              ['label', '世帯名・識別名', 100],
              ['district', '町丁目・地域', 100],
              ['building_address', '建物住所', 255],
              ['room', '部屋', 100],
              ['collection_point', '合意した置き場所', 255],
              ['work_notes', '作業上の注意', 1000],
              ['private_contact', '本人の連絡先・連絡手順', 255],
            ] as const
          ).map(([key, label, max]) => (
            <label key={key}>
              {label}
              <input
                required={!['room', 'work_notes'].includes(key)}
                maxLength={max}
                value={form[key]}
                onChange={(e) => set(key, e.target.value)}
              />
            </label>
          ))}
          <label>
            <input
              type="checkbox"
              checked={form.address_verified}
              onChange={(e) => set('address_verified', e.target.checked)}
            />
            建物住所を確認した
          </label>
          <label>
            連絡方法
            <select
              value={form.contact_method}
              onChange={(e) => set('contact_method', e.target.value)}
            >
              <option value="phone">電話</option>
              <option value="in_person">対面</option>
              <option value="paper">紙</option>
            </select>
          </label>
          <label>
            未排出時の対応
            <select
              value={form.no_waste_action}
              onChange={(e) => set('no_waste_action', e.target.value)}
            >
              {(
                r.data?.items.find((m) => m.code === form.municipality_code)
                  ?.no_waste_actions || ['report_only']
              ).map((a) => (
                <option value={a} key={a}>
                  {a === 'report_only' ? '報告のみ' : '窓口に連絡'}
                </option>
              ))}
            </select>
          </label>
          <label>
            <input
              required
              type="checkbox"
              checked={form.eligibility_confirmed}
              onChange={(e) => set('eligibility_confirmed', e.target.checked)}
            />
            利用決定済みであることと、今回の入力内容を確認した
          </label>
          <button type="submit">
            {mutation.busy ? '保存中…' : '世帯情報を保存'}
          </button>
        </fieldset>
        {mutation.error && (
          <p className="error" role="alert">
            {mutation.error}
          </p>
        )}
      </form>
    </>
  );
}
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
function PlanForm({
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
  const mutation = useMutation();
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
    if (result) setPreview(result.data);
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
