import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { CaseForm, localDeadline } from './followup';
import { SessionContext } from './session';
import type { Case, Session } from './api';
const session: Session = {
  account: { id: 1, name: '窓口A', role: 'desk' },
  csrf_token: 'csrf',
};
const c: Case = {
  id: 1,
  visit_id: 1,
  household_id: 1,
  label: '架空世帯',
  visit_date: '2026-10-24',
  requested: true,
  schedule_report_mismatch: false,
  status: 'open',
  version: 2,
  resolution: '',
  closed_at: null,
  closed_by: null,
  result: 'no_waste',
  reason: 'not_present',
  note: '現場の記録',
  other_open_ids: [],
  owner_id: 1,
  owner_name: '窓口A',
  owner_available: true,
  next_action: '本人へ電話',
  due_at: '2026-10-25T01:00:00Z',
  allowed_actions: ['progress', 'handover', 'close'],
  events: [],
};
const wrap = (value: Case, saved = vi.fn()) => (
  <SessionContext.Provider value={session}>
    <CaseForm c={value} onSaved={saved} />
  </SessionContext.Provider>
);
afterEach(() => vi.unstubAllGlobals());
it('日本時間を端末タイムゾーンによらず表示・送信する', async () => {
  expect(localDeadline(c.due_at!)).toBe('2026-10-25T10:00');
  const fetch = vi
    .fn()
    .mockResolvedValue(
      new Response(
        JSON.stringify({
          data: { id: 1, version: 3 },
          fetched_at: '2026-10-24T01:00:00Z',
        }),
      ),
    );
  vi.stubGlobal('fetch', fetch);
  const saved = vi.fn();
  render(wrap(c, saved));
  fireEvent.click(screen.getByRole('button', { name: '経過と次の行動を記録' }));
  fireEvent.change(screen.getByLabelText('経過（実際に確認できたこと）'), {
    target: { value: '不通' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'この内容で保存する' }));
  await waitFor(() => expect(saved).toHaveBeenCalledTimes(1));
  const init = fetch.mock.calls[0][1];
  expect(init.headers['Idempotency-Key']).toBeTruthy();
  expect(JSON.parse(init.body)).toEqual({
    expected_version: 2,
    next_action: '本人へ電話',
    due_at: '2026-10-25T01:00:00.000Z',
    due_change_reason: '',
    note: '不通',
  });
});
it('409では入力保持・再取得し、新版の無断再送をしない', async () => {
  vi.stubGlobal(
    'fetch',
    vi
      .fn()
      .mockResolvedValue(
        new Response(JSON.stringify({ message: '競合' }), { status: 409 }),
      ),
  );
  const saved = vi.fn();
  const view = render(wrap(c, saved));
  fireEvent.click(screen.getByRole('button', { name: '経過と次の行動を記録' }));
  fireEvent.change(screen.getByLabelText('経過（実際に確認できたこと）'), {
    target: { value: '入力保持' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'この内容で保存する' }));
  await waitFor(() => expect(saved).toHaveBeenCalledTimes(1));
  view.rerender(
    wrap(
      {
        ...c,
        version: 3,
        owner_id: 2,
        owner_name: '窓口B',
        allowed_actions: ['takeover'],
      },
      saved,
    ),
  );
  expect(
    (
      screen.getByLabelText(
        '経過（実際に確認できたこと）',
      ) as HTMLTextAreaElement
    ).value,
  ).toBe('入力保持');
  expect(
    screen
      .getByRole('button', { name: 'この内容で保存する' })
      .hasAttribute('disabled'),
  ).toBe(true);
  expect(fetch).toHaveBeenCalledTimes(1);
});
it('受諾待ちは元担当を表示し、完了を提供しない', () => {
  render(
    wrap({
      ...c,
      handover_to: 2,
      handover_name: '窓口B',
      handover_target_available: true,
      allowed_actions: ['progress', 'cancel'],
    }),
  );
  expect(screen.getByText(/受諾までは窓口Aが担当/)).toBeTruthy();
  expect(
    screen.queryByRole('button', { name: '確認結果を記録して完了' }),
  ).toBeNull();
});
it('未担当からの完了では架空の行動・期限を要求しない', () => {
  render(
    wrap({
      ...c,
      owner_id: null,
      owner_name: '',
      next_action: '',
      due_at: null,
      allowed_actions: ['claim', 'close'],
    }),
  );
  fireEvent.click(screen.getByRole('button', { name: '引き受けて完了' }));
  expect(screen.getByLabelText('確認できた結果')).toBeTruthy();
  expect(screen.queryByLabelText('対応期限（日本時間）')).toBeNull();
  expect(screen.getByRole('checkbox').hasAttribute('required')).toBe(true);
});
it('代理引受は受諾を迂回する説明と確認を要求する', () => {
  render(
    wrap({
      ...c,
      owner_id: 2,
      owner_name: '窓口B',
      handover_to: 1,
      allowed_actions: ['takeover', 'accept', 'decline'],
    }),
  );
  fireEvent.click(screen.getByText('担当不在時の代理引受（例外）'));
  fireEvent.click(screen.getByRole('button', { name: '代理で引き受ける' }));
  expect(screen.getByText(/相手の受諾を待たず/)).toBeTruthy();
  expect(screen.getByRole('checkbox').hasAttribute('required')).toBe(true);
  expect(screen.getByLabelText('代理引受の理由').hasAttribute('required')).toBe(
    true,
  );
});
