import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { App } from './main';
const household = {
  id: 7,
  label: '架空世帯',
  municipality_code: '13108',
  district: '架空地域',
  plans: [],
};
function mock() {
  const calls = vi.fn(async (url: string, options: RequestInit = {}) => {
    let payload: object = { items: [] };
    if (url.endsWith('/session'))
      payload = {
        data: {
          account: { id: 1, name: '窓口', role: 'desk' },
          csrf_token: 'csrf',
        },
      };
    else if (url.endsWith('/households/7')) payload = { data: household };
    else if (url.includes('/collection-areas'))
      payload = {
        items: [
          {
            municipality_code: '13108',
            source_id: 'koto',
            source_url: 'https://example.invalid',
            status: 'unverified',
            dataset_id: null,
            document: null,
          },
        ],
      };
    else if (url.includes('/assignees'))
      payload = { items: [{ id: 2, name: '架空担当' }] };
    else if (url.endsWith('/plans/preview')) {
      const body = JSON.parse(options.body as string);
      expect(body.recurrence.kind).toBe('monthly');
      expect(body.recurrence.ordinals).toEqual([1, 3]);
      payload = {
        data: {
          added: ['2026-11-02'],
          changed: [],
          cancelled: [],
          blocked: [],
          preview_token: 'preview',
        },
      };
    }
    return new Response(
      JSON.stringify({ ...payload, fetched_at: new Date().toISOString() }),
      { status: 200 },
    );
  });
  vi.stubGlobal('fetch', calls);
  return calls;
}
afterEach(() => vi.unstubAllGlobals());
it('previews a monthly individual agreement and invalidates confirmation after editing', async () => {
  history.replaceState(null, '', '/desk?newPlan=7');
  const calls = mock();
  render(<App />);
  await screen.findByLabelText('日程の指定');
  fireEvent.change(screen.getByLabelText('日程の指定'), {
    target: { value: 'monthly' },
  });
  fireEvent.click(screen.getByLabelText('月', { exact: true }));
  fireEvent.click(screen.getByLabelText('第1', { exact: true }));
  fireEvent.click(screen.getByLabelText('第3', { exact: true }));
  fireEvent.change(screen.getByLabelText('地域・建物例外の確認根拠'), {
    target: { value: '架空の確認記録' },
  });
  fireEvent.change(
    screen.getByLabelText('本人との合意内容・公開日程と異なる場合の理由'),
    { target: { value: '架空の合意' } },
  );
  fireEvent.click(screen.getByRole('button', { name: '変更内容を確認' }));
  await screen.findByRole('heading', { name: '保存前の確認' });
  expect(
    (
      screen.getByRole('button', {
        name: '確認した計画を保存',
      }) as HTMLButtonElement
    ).disabled,
  ).toBe(true);
  fireEvent.click(
    screen.getByLabelText('本人との合意と、上記の変更内容を確認した'),
  );
  expect(
    (
      screen.getByRole('button', {
        name: '確認した計画を保存',
      }) as HTMLButtonElement
    ).disabled,
  ).toBe(false);
  fireEvent.change(screen.getByLabelText('この区での収集区分名'), {
    target: { value: '別の合意区分名' },
  });
  expect(screen.queryByRole('heading', { name: '保存前の確認' })).toBeNull();
  expect(
    calls.mock.calls.filter(([url]) => url.endsWith('/plans')),
  ).toHaveLength(0);
});
it('does not silently turn an unknown plan into creation', async () => {
  history.replaceState(null, '', '/desk?editPlan=999&planHousehold=7');
  mock();
  render(<App />);
  await screen.findByText('指定された計画が見つかりません。');
  expect(screen.queryByRole('button', { name: '変更内容を確認' })).toBeNull();
});
it('hides unverified public rule candidates', async () => {
  history.replaceState(null, '', '/desk?newPlan=7');
  mock();
  render(<App />);
  await screen.findByLabelText('確認済み公開ルール');
  await waitFor(() =>
    expect(screen.getByText(/日程の確認が必要/)).toBeTruthy(),
  );
  expect(
    (screen.getByLabelText('確認済み公開ルール') as HTMLSelectElement).options
      .length,
  ).toBe(1);
});
it('does not offer content-reviewed data with an unstated period as a confirmed rule', async () => {
  history.replaceState(null, '', '/desk?newPlan=7');
  const base = mock();
  vi.stubGlobal('fetch', async (url: string, options: RequestInit = {}) =>
    url.includes('/collection-areas')
      ? new Response(
          JSON.stringify({
            items: [
              {
                municipality_code: '13108',
                source_id: 'koto',
                source_url: 'https://example.invalid',
                status: 'period_unknown',
                dataset_id: 1,
                document: {
                  coverage_note: '対象期間の記載なし',
                  rules: [
                    {
                      area_key: 'region',
                      area_label: '地域',
                      category_id: 'burnable',
                      category_label: '可燃',
                      schedule: { kind: 'weekly', weekdays: [1] },
                    },
                  ],
                },
              },
            ],
          }),
          { status: 200 },
        )
      : base(url, options),
  );
  render(<App />);
  await screen.findByLabelText('確認済み公開ルール');
  await waitFor(() =>
    expect(screen.getByText(/対象期間の記載なし/)).toBeTruthy(),
  );
  expect(
    (screen.getByLabelText('確認済み公開ルール') as HTMLSelectElement).options
      .length,
  ).toBe(1);
});
it('keeps geographic limitations visible for a reviewed calendar and separates license from fetch success', async () => {
  history.replaceState(null, '', '/desk?sources=1');
  const base = mock();
  vi.stubGlobal('fetch', async (url: string, options: RequestInit = {}) =>
    url.includes('/municipal-sources')
      ? new Response(
          JSON.stringify({
            items: [
              {
                municipality_code: '13101',
                source_id: 'calendar',
                source_url: 'https://example.invalid/calendar',
                status: 'verified',
                last_fetch_status: 'success',
                dataset_id: 1,
                checked_at: null,
                pending_count: 0,
                source: {
                  name: '千代田区',
                  kind: 'schedule',
                  license_status: 'terms_verified_text_only',
                  license_url: 'https://example.invalid/terms',
                  unknowns: ['集積所と番地の確認が必要'],
                },
                document: {
                  period_status: 'specified',
                  valid_from: '2026-04-01',
                  valid_until_exclusive: '2027-04-01',
                  coverage_note: '確認済み7地区',
                  license: '文字情報の規約',
                  license_url: 'https://example.invalid/terms',
                  rules: [],
                },
              },
            ],
          }),
          { status: 200 },
        )
      : base(url, options),
  );
  render(<App />);
  await screen.findByText('集積所と番地の確認が必要');
  expect(screen.getByText(/文字情報の利用条件を確認済み/)).toBeTruthy();
});
