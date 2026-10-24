import { fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { App } from './app';

const now = new Date().toISOString();
const plan = (id: number, assigned: number | null, name: string | null) => ({
  id,
  assigned_to: assigned,
  assigned_name: name,
  valid_from: '2020-01-01',
  valid_until_exclusive: '2099-01-01',
  agreed_weekdays: [1, 4],
});
const visit = (id: number, assigned: number | null, name: string | null) => ({
  id,
  household_id: id,
  label: `テスト世帯${id}`,
  visit_date: '2020-01-02',
  assigned_to: assigned,
  assigned_name: name,
  schedule_status: 'scheduled',
  result: null,
  unreported: true,
  pending_suspension_ids: [],
  undelivered_suspension_ids: [],
});
beforeEach(() => {
  history.replaceState(null, '', '/desk');
  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      let payload: object = { items: [] };
      if (url.endsWith('/session'))
        payload = {
          data: {
            account: { id: 1, name: '窓口担当', role: 'desk' },
            csrf_token: 'test',
          },
        };
      else if (url.endsWith('/households'))
        payload = {
          items: [
            { id: 1, label: 'テスト世帯1', plans: [plan(1, 3, '佐藤 花子')] },
            { id: 2, label: 'テスト世帯2', plans: [plan(2, 4, '鈴木 太郎')] },
            { id: 3, label: 'テスト世帯3', plans: [plan(3, null, null)] },
            {
              id: 4,
              label: '期間終了の世帯',
              plans: [
                {
                  ...plan(4, 3, '佐藤 花子'),
                  valid_until_exclusive: '2020-02-01',
                },
              ],
            },
          ],
        };
      else if (url.includes('/visits?date='))
        payload = {
          items: [
            visit(1, 3, '佐藤 花子'),
            visit(2, 4, '鈴木 太郎'),
            visit(3, null, null),
          ],
        };
      else if (url.endsWith('/collection-rules'))
        payload = { items: [], import: { stale: false }, dataset: {} };
      return new Response(JSON.stringify({ ...payload, fetched_at: now }), {
        status: 200,
      });
    }),
  );
});
afterEach(() => vi.unstubAllGlobals());

it('filters visits by stable account ID and combines the unreported filter', async () => {
  render(<App />);
  await screen.findByText('3件の訪問を表示');
  fireEvent.change(screen.getByLabelText('収集担当者'), {
    target: { value: '3' },
  });
  fireEvent.change(screen.getByLabelText('表示する訪問'), {
    target: { value: 'unreported' },
  });
  const section = document.getElementById('daily-visits')!;
  expect(within(section).getByText('テスト世帯1')).toBeTruthy();
  expect(within(section).queryByText('テスト世帯2')).toBeNull();
  expect(within(section).getByText('1件の訪問を表示')).toBeTruthy();
  expect(within(section).getByText('佐藤 花子')).toBeTruthy();
});
it('searches current plan ownership and distinguishes an expired plan from unassigned', async () => {
  render(<App />);
  await screen.findByText('4世帯を表示');
  const section = document.getElementById('household-search')!;
  fireEvent.change(screen.getByLabelText('支援計画の収集担当者'), {
    target: { value: '3' },
  });
  expect(within(section).getByText('テスト世帯1')).toBeTruthy();
  expect(within(section).queryByText('期間終了の世帯')).toBeNull();
  fireEvent.change(screen.getByLabelText('世帯名・識別名'), {
    target: { value: '見つからない' },
  });
  expect(
    within(section).getByText(/条件に一致する世帯はありません/),
  ).toBeTruthy();
  fireEvent.change(screen.getByLabelText('世帯名・識別名'), {
    target: { value: '' },
  });
  fireEvent.change(screen.getByLabelText('支援計画の収集担当者'), {
    target: { value: 'unassigned' },
  });
  expect(within(section).getByText('テスト世帯3')).toBeTruthy();
  expect(within(section).getByText('1世帯を表示')).toBeTruthy();
});

it('switches development roles without a password and resets a detail route', async () => {
  history.replaceState(null, '', '/supporter?household=2');
  const fetched = vi.fn(async (url: string, options: RequestInit = {}) => {
    void options;
    let data: object = { items: [] };
    if (url.endsWith('/dev/accounts'))
      data = { items: [{ login_name: 'field1', label: '収集担当者 1' }] };
    else if (url.endsWith('/dev/session'))
      data = {
        data: {
          account: { id: 3, role: 'field', name: '担当テスト' },
          csrf_token: 'new',
        },
      };
    else if (url.endsWith('/session'))
      data = {
        data: {
          account: { id: 5, role: 'supporter', name: '関係者テスト' },
          csrf_token: 'old',
        },
      };
    return new Response(JSON.stringify({ ...data, fetched_at: now }), {
      status: 200,
    });
  });
  vi.stubGlobal('fetch', fetched);
  render(<App />);
  const selector = await screen.findByRole('combobox', {
    name: '役割・アカウントを切り替え',
  });
  expect(within(screen.getByRole('banner')).getByRole('combobox')).toBe(
    selector,
  );
  await screen.findByText('関係者テスト');
  fireEvent.change(selector, { target: { value: 'field1' } });
  await screen.findByRole('heading', { name: '自分の担当訪問' });
  expect(location.pathname).toBe('/field');
  expect(location.search).toBe('');
  const request = fetched.mock.calls.find(([url]) =>
    url.endsWith('/dev/session'),
  );
  expect(JSON.parse(String(request?.[1]?.body))).toEqual({
    login_name: 'field1',
  });
});

it('explains missing portal data without implying completed collection or ended support', async () => {
  history.replaceState(null, '', '/supporter?household=2');
  vi.stubGlobal(
    'fetch',
    vi.fn(
      async (url: string) =>
        new Response(
          JSON.stringify({
            fetched_at: now,
            ...(url.endsWith('/session')
              ? {
                  data: {
                    account: { id: 5, role: 'supporter', name: '関係者' },
                    csrf_token: 'test',
                  },
                }
              : url.endsWith('/portal/households/2')
                ? {
                    data: {
                      id: 2,
                      label: '確認世帯',
                      next_visit: null,
                      pending: [],
                      suspended: [],
                      recent: [],
                      desk_contact: '相談窓口へご連絡ください。',
                    },
                  }
                : { items: [] }),
          }),
          { status: 200 },
        ),
    ),
  );
  render(<App />);
  await screen.findByText('次の予定は未登録です');
  expect(screen.getByText(/支援の終了を示すものではありません/)).toBeTruthy();
  expect(screen.getByText('まだ報告がありません')).toBeTruthy();
  expect(
    screen.queryByRole('heading', { name: 'お休み・窓口への確認事項' }),
  ).toBeNull();
  expect(
    screen.getByRole('heading', { name: '予定の相談・お休みの連絡' }),
  ).toBeTruthy();
});

it.each([0, 1, 2])(
  'opens the only permitted household directly, with %i households',
  async (count) => {
    history.replaceState(null, '', '/supporter');
    const fetcher = vi.fn(async (url: string) => {
      const data = url.endsWith('/session')
        ? {
            data: {
              account: { id: 5, role: 'supporter', name: '関係者' },
              csrf_token: 'test',
            },
          }
        : url.endsWith('/portal/households')
          ? {
              items: Array.from({ length: count }, (_, i) => ({
                id: i + 1,
                label: `対象${i + 1}`,
              })),
            }
          : url.endsWith('/portal/households/1')
            ? {
                data: {
                  id: 1,
                  label: '対象1',
                  next_visit: null,
                  pending: [],
                  suspended: [],
                  recent: [],
                  desk_contact: '窓口',
                },
              }
            : { items: [] };
      return new Response(JSON.stringify({ ...data, fetched_at: now }), {
        status: 200,
      });
    });
    vi.stubGlobal('fetch', fetcher);
    render(<App />);
    if (count === 1) {
      await screen.findByRole('heading', { name: '対象1さんの予定と結果' });
      expect(
        screen.queryByRole('heading', { name: '支援を受ける世帯を選択' }),
      ).toBeNull();
      expect(
        screen.queryByRole('link', { name: '← 世帯を選び直す' }),
      ).toBeNull();
    } else if (count === 2) {
      await screen.findByRole('heading', { name: '支援を受ける世帯を選択' });
      expect(
        screen.getByRole('link', { name: '対象1の予定と結果' }),
      ).toBeTruthy();
      expect(
        screen.getByRole('link', { name: '対象2の予定と結果' }),
      ).toBeTruthy();
    } else {
      await screen.findByText('現在、閲覧を許可された世帯はありません。');
    }
    expect(
      fetcher.mock.calls.some(([url]) => url.endsWith('/portal/households/1')),
    ).toBe(count === 1);
  },
);

it('prioritizes unreported visits and keeps reported suspended visits out of the work queue', async () => {
  const date = new Intl.DateTimeFormat('sv-SE', {
    timeZone: 'Asia/Tokyo',
  }).format(new Date());
  history.replaceState(null, '', '/field');
  const base = {
    household_id: 1,
    visit_date: date,
    waste_type: 'burnable',
    category_label: '燃やすごみ',
    schedule_status: 'scheduled',
    result: null,
    suspension_status: null,
    performed_at: null,
  };
  vi.stubGlobal(
    'fetch',
    vi.fn(
      async (url: string) =>
        new Response(
          JSON.stringify({
            fetched_at: now,
            ...(url.endsWith('/session')
              ? {
                  data: {
                    account: { id: 3, role: 'field', name: '収集担当' },
                    csrf_token: 'test',
                  },
                }
              : url.includes('/visits?')
                ? {
                    items: [
                      {
                        ...base,
                        id: 1,
                        label: '収集完了の世帯',
                        result: 'collected',
                      },
                      { ...base, id: 2, label: '報告が必要な世帯' },
                      {
                        ...base,
                        id: 3,
                        label: '休止中の世帯',
                        schedule_status: 'suspended',
                      },
                      {
                        ...base,
                        id: 4,
                        label: '休止中に収集した世帯',
                        schedule_status: 'suspended',
                        result: 'collected',
                        schedule_report_mismatch: true,
                      },
                      {
                        ...base,
                        id: 5,
                        label: '収集できなかった世帯',
                        result: 'unable_to_collect',
                      },
                    ],
                  }
                : { items: [] }),
          }),
          { status: 200 },
        ),
    ),
  );
  render(<App />);
  const pending = await screen.findByRole('region', { name: '今日の報告待ち' });
  const reported = screen.getByRole('region', { name: '報告済みの訪問' });
  const paused = screen.getByRole('region', {
    name: '休止中の訪問（実績なし）',
  });
  expect(within(pending).getByText('報告が必要な世帯')).toBeTruthy();
  expect(within(pending).queryByText('収集完了の世帯')).toBeNull();
  expect(within(reported).getByText('収集完了の世帯')).toBeTruthy();
  expect(within(reported).getByText('休止中に収集した世帯')).toBeTruthy();
  expect(within(reported).getByText('収集できなかった世帯')).toBeTruthy();
  expect(within(paused).getByText('休止中の世帯')).toBeTruthy();
  expect(within(paused).queryByText('休止中に収集した世帯')).toBeNull();
  expect(
    pending.compareDocumentPosition(reported) &
      Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  fireEvent.change(screen.getByLabelText('担当日'), {
    target: { value: '2099-01-01' },
  });
  await screen.findByRole('region', { name: 'これからの訪問予定' });
  expect(screen.queryByRole('heading', { name: '今日の報告待ち' })).toBeNull();
});

it('selects a field calendar day and keeps the report link on that date', async () => {
  history.replaceState(null, '', '/field?date=2026-10-24');
  const items = [
    { id: 81, household_id: 1, label: '24日の担当世帯', visit_date: '2026-10-24', schedule_status: 'scheduled', result: null },
    { id: 82, household_id: 2, label: '23日の担当世帯', visit_date: '2026-10-23', schedule_status: 'scheduled', result: 'collected' },
  ];
  vi.stubGlobal('fetch', vi.fn(async (url: string) => {
    const query = new URL(url, 'http://localhost').searchParams;
    return new Response(JSON.stringify({ fetched_at: now, ...(url.endsWith('/session') ? {
      data: { account: { id: 3, role: 'field', name: '収集担当' }, csrf_token: 'test' },
    } : { items: url.includes('/visits?') ? query.has('month') ? items : items.filter(v => v.visit_date === query.get('date')) : [] }) }));
  }));
  render(<App />);
  fireEvent.click(await screen.findByRole('button', { name: /2026年10月23日/ }));
  expect(await screen.findByText('23日の担当世帯')).toBeTruthy();
  expect(screen.queryByText('24日の担当世帯')).toBeNull();
  expect(screen.getByRole('link', { name: '報告内容を確認 →' }).getAttribute('href')).toBe('/field?date=2026-10-23&visit=82');
  expect((screen.getByLabelText('担当日') as HTMLInputElement).value).toBe('2026-10-23');
});

it('filters the desk calendar and daily visits by owner and preserves the owner across dates', async () => {
  const month = new Date().toLocaleDateString('sv-SE', { timeZone: 'Asia/Tokyo' }).slice(0, 7);
  const rows = [
    { ...visit(91, 3, '同名担当'), visit_date: `${month}-01` },
    { ...visit(92, 4, '同名担当'), visit_date: `${month}-01` },
    { ...visit(93, 3, '同名担当'), visit_date: `${month}-02` },
    { ...visit(94, null, null), visit_date: `${month}-02` },
  ];
  vi.stubGlobal('fetch', vi.fn(async (url: string) => {
    const q = new URL(url, 'http://localhost').searchParams;
    return new Response(JSON.stringify({ fetched_at: now, import: { last_run_status: 'success', stale: false }, ...(url.endsWith('/session') ? {
      data: { account: { id: 1, role: 'desk', name: '窓口' }, csrf_token: 'test' },
    } : { items: url.includes('/visits?') && !q.has('waiting') ? q.has('month') ? rows.filter(v => v.visit_date.startsWith(q.get('month')!)) : rows.filter(v => v.visit_date === q.get('date')) : [] }) }));
  }));
  render(<App />);
  await screen.findByRole('option', { name: '同名担当（ID：3）' });
  fireEvent.change(screen.getByLabelText('収集担当者'), { target: { value: '3' } });
  const calendar = screen.getByRole('group', { name: `${Number(month.slice(0, 4))}年${Number(month.slice(5))}月` });
  fireEvent.click(within(calendar).getByRole('button', { name: /月1日.*1件/ }));
  await screen.findByText('テスト世帯91');
  expect(screen.queryByText('テスト世帯92')).toBeNull();
  fireEvent.click(within(calendar).getByRole('button', { name: /月2日.*1件/ }));
  await screen.findByText('テスト世帯93');
  expect(screen.queryByText('テスト世帯94')).toBeNull();
  expect((screen.getByLabelText('収集担当者') as HTMLSelectElement).value).toBe('3');
  fireEvent.change(screen.getByLabelText('収集担当者'), { target: { value: 'unassigned' } });
  expect(screen.getByText('テスト世帯94')).toBeTruthy();
  expect(screen.queryByText('テスト世帯93')).toBeNull();
  fireEvent.click(screen.getByRole('button', { name: /^翌月$/ }));
  await screen.findByRole('button', { name: /月1日.*0件/ });
  expect((screen.getByLabelText('収集担当者') as HTMLSelectElement).value).toBe('unassigned');
});
