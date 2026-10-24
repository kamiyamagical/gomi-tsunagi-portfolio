import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { VisitCalendar } from './visit-calendar';
import type { PublicVisit } from './api';

afterEach(() => { cleanup(); vi.useRealTimers(); });
const visit = (id: number, date: string, changes: Partial<PublicVisit> = {}): PublicVisit => ({
  id, household_id: 1, label: 'テスト世帯', visit_date: date,
  waste_type: 'burnable', category_label: '燃やすごみ', schedule_status: 'scheduled',
  result: null, performed_at: null, suspension_status: null, followup_status: null,
  schedule_report_mismatch: false, ...changes,
});
it('selects a date and shows only its visits, including separate suspension and actual result', () => {
  vi.useFakeTimers(); vi.setSystemTime(new Date('2026-10-24T03:00:00Z'));
  render(<VisitCalendar visits={[
    visit(1, '2026-10-25'),
    visit(2, '2026-10-23', { result: 'collected', performed_at: '2026-10-23T01:00:00Z' }),
    visit(3, '2026-10-23', { category_label: '資源', schedule_status: 'suspended', result: 'no_waste' }),
  ]} />);
  expect(screen.getByText('この日の回収予定・実績は登録されていません。')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: /2026年10月23日/ }));
  const detail = within(screen.getByRole('region', { name: '選択した日の回収予定と実績' }));
  expect(detail.getAllByRole('article')).toHaveLength(2);
  expect(detail.getByText('収集済み')).toBeTruthy();
  expect(detail.getByText('休止確定')).toBeTruthy();
  expect(detail.getByText('ごみなし')).toBeTruthy();
  expect(detail.getByText(/実施：/)).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: /2026年10月25日/ }));
  expect(detail.getAllByRole('article')).toHaveLength(1);
  expect(detail.getByText('実施予定')).toBeTruthy();
});
it('handles leap years, year boundaries and returning to today', () => {
  vi.useFakeTimers(); vi.setSystemTime(new Date('2028-01-31T15:30:00Z'));
  render(<VisitCalendar visits={[]} />);
  expect(screen.getByRole('heading', { name: '2028年2月' })).toBeTruthy();
  expect(screen.getByRole('button', { name: /2028年2月29日/ })).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: '前月' }));
  fireEvent.click(screen.getByRole('button', { name: '前月' }));
  expect(screen.getByRole('heading', { name: '2027年12月' })).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: '翌月' }));
  expect(screen.getByRole('heading', { name: '2028年1月' })).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: /^今日$/ }));
  expect(screen.getByRole('button', { name: /2028年2月1日/ }).getAttribute('aria-pressed')).toBe('true');
});

it('shows portal calendar visits beyond the summary history and next visit', async () => {
  const { PortalDetail } = await import('./supporter-page');
  const date = new Date().toLocaleDateString('sv-SE', { timeZone: 'Asia/Tokyo' });
  const v = visit(9, date, { result: 'collected', performed_at: `${date}T01:00:00Z` });
  vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({
    fetched_at: new Date().toISOString(),
    data: { id: 1, label: 'テスト世帯', next_visit: null, recent: [], pending: [], suspended: [], calendar_visits: [v], desk_contact: '相談窓口' },
  }))));
  try {
    render(<PortalDetail id="1" />);
    const region = await screen.findByRole('region', { name: '選択した日の回収予定と実績' });
    expect(within(region).getByText('収集済み')).toBeTruthy();
    expect(within(region).getByText('収集したことが報告されています。')).toBeTruthy();
    expect(within(region).queryByText('収集担当')).toBeNull();
    expect(within(region).getAllByText(/実施：/)).toHaveLength(1);
  } finally { vi.unstubAllGlobals(); }
});
