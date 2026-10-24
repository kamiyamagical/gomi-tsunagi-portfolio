import {
  act,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
} from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { App } from './main';
import { useMutation } from './workflow';
import { SessionContext } from './session';
import { api, type Session } from './api';
import type { ReactNode } from 'react';

const account = (id = 1): Session => ({
  account: { id, role: 'supporter', name: `利用者${id}` },
  csrf_token: 'test',
});
const json = (data: unknown, status = 200) =>
  new Response(JSON.stringify(data), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
function deferred() {
  let resolve!: (r: Response) => void;
  const promise = new Promise<Response>((r) => {
    resolve = r;
  });
  return { promise, resolve };
}
const wrapper = ({ children }: { children: ReactNode }) => (
  <SessionContext.Provider value={account()}>
    {children}
  </SessionContext.Provider>
);
beforeEach(() => {
  history.replaceState(null, '', '/supporter');
  Object.defineProperty(document, 'visibilityState', {
    configurable: true,
    value: 'visible',
  });
});
afterEach(() => vi.unstubAllGlobals());

function setupSession() {
  const checks: ReturnType<typeof deferred>[] = [];
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string, options: RequestInit = {}) => {
      if (url === '/api/v1/session' && !options.method) {
        const d = deferred();
        checks.push(d);
        return d.promise;
      }
      if (options.method === 'DELETE')
        return Promise.resolve(json({ data: {} }));
      if (options.method === 'POST')
        return Promise.resolve(json({ data: account(2) }));
      return Promise.resolve(
        json({ items: [], fetched_at: new Date().toISOString() }),
      );
    }),
  );
  render(<App />);
  return checks;
}
async function finish(d: ReturnType<typeof deferred>, response: Response) {
  await act(async () => {
    d.resolve(response);
  });
}
async function loginAsSecond() {
  fireEvent.change(screen.getByLabelText('ログイン名'), {
    target: { value: 'supporter2' },
  });
  fireEvent.change(screen.getByLabelText('パスワード'), {
    target: { value: 'test-password' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'ログイン' }));
  await screen.findByText('利用者2');
}

describe('session response ordering', () => {
  it('does not restore a session after logout when an old 200 arrives', async () => {
    const checks = setupSession();
    await finish(checks[0], json({ data: account() }));
    fireEvent(document, new Event('visibilitychange'));
    fireEvent.click(screen.getByRole('button', { name: 'ログアウト' }));
    await screen.findByRole('button', { name: 'ログイン' });
    await finish(checks[1], json({ data: account() }));
    expect(screen.queryByText('利用者1')).toBeNull();
    expect(screen.getByRole('button', { name: 'ログイン' })).toBeTruthy();
  });
  it.each([200, 401])('ignores old %s after a new login', async (status) => {
    const checks = setupSession();
    await finish(checks[0], json({ data: account() }));
    fireEvent(document, new Event('visibilitychange'));
    fireEvent.click(screen.getByRole('button', { name: 'ログアウト' }));
    await screen.findByRole('button', { name: 'ログイン' });
    await loginAsSecond();
    await finish(
      checks[1],
      json({ data: account(), message: 'expired' }, status),
    );
    expect(screen.getByText('利用者2')).toBeTruthy();
  });
  it.each([200, 401])(
    'adopts only the latest visibility check despite an older %s',
    async (status) => {
      const checks = setupSession();
      await finish(checks[0], json({ data: account() }));
      fireEvent(document, new Event('visibilitychange'));
      fireEvent(document, new Event('visibilitychange'));
      await finish(checks[2], json({ data: account(2) }));
      await finish(checks[1], json({ data: account() }, status));
      expect(screen.getByText('利用者2')).toBeTruthy();
    },
  );
  it('ignores an old business API 401 after login changes', async () => {
    const checks = setupSession();
    await finish(checks[0], json({ data: account() }));
    const old = deferred();
    vi.mocked(fetch).mockImplementationOnce(() => old.promise);
    const request = api('/old').catch(() => undefined);
    fireEvent.click(screen.getByRole('button', { name: 'ログアウト' }));
    await screen.findByRole('button', { name: 'ログイン' });
    await loginAsSecond();
    await finish(old, json({ message: 'expired' }, 401));
    await request;
    expect(screen.getByText('利用者2')).toBeTruthy();
  });
  it.each(['login', 'logout'])(
    'does not start visibility checks during %s',
    async (operation) => {
      const checks = setupSession();
      await finish(
        checks[0],
        operation === 'login' ? json({}, 401) : json({ data: account() }),
      );
      const d = deferred();
      vi.mocked(fetch).mockImplementationOnce(() => d.promise);
      if (operation === 'login') {
        fireEvent.change(screen.getByLabelText('ログイン名'), {
          target: { value: 'supporter2' },
        });
        fireEvent.change(screen.getByLabelText('パスワード'), {
          target: { value: 'test-password' },
        });
        fireEvent.click(screen.getByRole('button', { name: 'ログイン' }));
      } else
        fireEvent.click(screen.getByRole('button', { name: 'ログアウト' }));
      fireEvent(document, new Event('visibilitychange'));
      expect(checks).toHaveLength(1);
      await finish(d, json({ data: account(2) }));
      if (operation === 'login')
        expect(screen.getByText('利用者2')).toBeTruthy();
      else
        expect(screen.getByRole('button', { name: 'ログイン' })).toBeTruthy();
    },
  );
  it('expires the current session on a current business API 401', async () => {
    const checks = setupSession();
    await finish(checks[0], json({ data: account() }));
    vi.mocked(fetch).mockResolvedValueOnce(json({}, 401));
    await act(async () => {
      await api('/current').catch(() => undefined);
    });
    expect(screen.getByRole('button', { name: 'ログイン' })).toBeTruthy();
  });
  it('invalidates previous business requests when a check adopts another account', async () => {
    const checks = setupSession();
    await finish(checks[0], json({ data: account() }));
    const d = deferred();
    vi.mocked(fetch).mockImplementationOnce(() => d.promise);
    const old = api('/old').catch(() => undefined);
    fireEvent(document, new Event('visibilitychange'));
    await finish(checks[1], json({ data: account(2) }));
    await finish(d, json({}, 401));
    await old;
    expect(screen.getByText('利用者2')).toBeTruthy();
  });
  it('retains the session and allows retry when logout fails', async () => {
    const checks = setupSession();
    await finish(checks[0], json({ data: account() }));
    vi.mocked(fetch).mockRejectedValueOnce(new Error('offline'));
    fireEvent.click(screen.getByRole('button', { name: 'ログアウト' }));
    await screen.findByText('offline');
    expect(screen.getByText('利用者1')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'ログアウト' }));
    await screen.findByRole('button', { name: 'ログイン' });
  });
});

describe('idempotent form retries', () => {
  it('keeps the key for unresolved A across A -> B -> A and separates targets', async () => {
    const send = vi.fn().mockRejectedValue(new Error('lost response'));
    vi.stubGlobal('fetch', send);
    const { result } = renderHook(useMutation, { wrapper });
    for (const [path, body] of [
      ['/notices/1', 'A'],
      ['/notices/1', 'A'],
      ['/notices/1', 'B'],
      ['/notices/1', 'A'],
      ['/notices/2', 'A'],
    ]) {
      await act(async () => {
        await result.current.send(path, 'POST', { recipient: body }, true);
      });
    }
    const keys = send.mock.calls.map((c) => c[1].headers['Idempotency-Key']);
    expect(keys[0]).toBe(keys[1]);
    expect(keys[0]).toBe(keys[3]);
    expect(keys[0]).not.toBe(keys[2]);
    expect(keys[0]).not.toBe(keys[4]);
  });
  it('retains a key after invalid JSON and starts a new operation after success', async () => {
    const send = vi
      .fn()
      .mockResolvedValueOnce(new Response('broken'))
      .mockImplementation(() =>
        Promise.resolve(json({ data: { id: 1, version: 1 } })),
      );
    vi.stubGlobal('fetch', send);
    const { result } = renderHook(useMutation, { wrapper });
    for (let i = 0; i < 3; i++)
      await act(async () => {
        await result.current.send(
          '/notices/1',
          'POST',
          { recipient: 'A' },
          true,
        );
      });
    const keys = send.mock.calls.map((c) => c[1].headers['Idempotency-Key']);
    expect(keys[0]).toBe(keys[1]);
    expect(keys[1]).not.toBe(keys[2]);
  });
  it('separates methods and discards keys when the form unmounts', async () => {
    const send = vi.fn().mockRejectedValue(new Error('offline'));
    vi.stubGlobal('fetch', send);
    const first = renderHook(useMutation, { wrapper });
    await act(async () => {
      await first.result.current.send('/notice', 'POST', {}, true);
    });
    await act(async () => {
      await first.result.current.send('/notice', 'PATCH', {}, true);
    });
    first.unmount();
    const second = renderHook(useMutation, { wrapper });
    await act(async () => {
      await second.result.current.send('/notice', 'POST', {}, true);
    });
    const keys = send.mock.calls.map((c) => c[1].headers['Idempotency-Key']);
    expect(new Set(keys).size).toBe(3);
  });
  it('blocks simultaneous sends', async () => {
    const d = deferred();
    const send = vi.fn(() => d.promise);
    vi.stubGlobal('fetch', send);
    const { result } = renderHook(useMutation, { wrapper });
    let first!: Promise<unknown>;
    await act(async () => {
      first = result.current.send('/notice', 'POST', {}, true);
      await result.current.send('/notice', 'POST', {}, true);
    });
    expect(send).toHaveBeenCalledTimes(1);
    await finish(d, json({ data: { id: 1, version: 1 } }));
    await first;
    await waitFor(() => expect(result.current.busy).toBe(false));
  });
});

describe('public home', () => {
  it('shows the public home without any API request, even when the backend is unavailable', () => {
    history.replaceState(null, '', '/');
    const fetch = vi.fn(() => Promise.reject(new Error('offline')));
    vi.stubGlobal('fetch', fetch);
    render(<App />);
    expect(screen.getByRole('heading', { level: 1 }).textContent).toContain(
      'ごみ出しの支援を、',
    );
    expect(
      screen.getByText(
        '支援を受けるご本人のスマートフォンやアカウントは必要ありません。',
      ),
    ).toBeTruthy();
    expect(
      screen.getByRole('link', { name: '利用者ログイン' }).getAttribute('href'),
    ).toBe('/login');
    expect(fetch).not.toHaveBeenCalled();
  });
  it('keeps the login screen and its return link available', async () => {
    history.replaceState(null, '', '/login');
    vi.stubGlobal(
      'fetch',
      vi.fn(() => Promise.resolve(json({ message: 'unauthorized' }, 401))),
    );
    render(<App />);
    await screen.findByRole('button', { name: 'ログイン' });
    expect(
      screen
        .getByRole('link', { name: '← トップページへ' })
        .getAttribute('href'),
    ).toBe('/');
    expect(location.pathname).toBe('/login');
  });
});

describe('visit labels distinguish future plans from missing reports', () => {
  it('uses Japan dates and preserves recorded results and suspended state', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-10-18T15:30:00Z')); // Oct 19 in Japan.
    try {
      history.replaceState(null, '', '/supporter?household=8');
      const visit = (id: number, visit_date: string, extra = {}) => ({
        id,
        household_id: 8,
        label: '架空世帯08',
        visit_date,
        waste_type: 'burnable',
        schedule_status: 'scheduled',
        result: null,
        performed_at: null,
        suspension_status: null,
        followup_status: null,
        schedule_report_mismatch: false,
        ...extra,
      });
      vi.stubGlobal(
        'fetch',
        vi.fn((path: string) =>
          Promise.resolve(
            json(
              path === '/api/v1/session'
                ? { data: account() }
                : path === '/api/v1/portal/households/8'
                  ? {
                      fetched_at: new Date().toISOString(),
                      data: {
                        id: 8,
                        label: '架空世帯08',
                        next_visit: visit(1, '2026-10-20'),
                        pending: [],
                        suspended: [
                          visit(2, '2026-10-21', {
                            schedule_status: 'suspended',
                          }),
                        ],
                        recent: [
                          visit(3, '2026-10-19'),
                          visit(4, '2026-10-18'),
                          visit(5, '2026-10-16', { result: 'collected' }),
                        ],
                        desk_contact: '架空窓口',
                      },
                    }
                  : { items: [], fetched_at: new Date().toISOString() },
            ),
          ),
        ),
      );
      render(<App />);
      await screen.findByText('実施予定');
      const next = screen.getByRole('region', { name: '次回の収集' });
      expect(next.textContent).toContain('実施予定');
      expect(next.textContent).not.toContain('報告待ち');
      const rows = [...document.querySelectorAll('.portal-history li')];
      const row = (date: string) =>
        rows.find((c) => c.textContent?.includes(date))!.textContent!;
      expect(row('2026年10月19日')).toContain('報告待ち');
      expect(row('2026年10月18日')).toContain('報告待ち');
      expect(row('2026年10月16日')).toContain('収集済み');
      const suspension = screen.getByText(/2026年10月21日/).closest('article')!;
      expect(suspension.textContent).toContain('お休み確定');
      expect(suspension.textContent).not.toContain('実施予定');
      expect(
        screen.getByRole('region', { name: '直近の収集報告' }).textContent,
      ).toContain('2026年10月16日');
      expect(
        screen.getAllByText(
          '収集結果はまだ登録されていません。未訪問や収集済みを示すものではありません。',
        ),
      ).toHaveLength(2);
    } finally {
      vi.useRealTimers();
    }
  });
});
