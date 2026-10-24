import { useEffect, useState, type FormEvent } from 'react';
import {
  type DeskHousehold,
  type Detail,
  type List,
  type Receipt,
} from './api';
import { useData } from './management-data';
import { useMutation } from './mutation';
import { Municipality } from './management-types';
export const emptyHousehold = {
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
  const mutation = useMutation(true, '保存できませんでした');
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
    if (saved) location.href = `/desk?household=${saved.id}`;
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
