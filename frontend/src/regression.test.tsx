import { act, fireEvent, render, renderHook, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { App } from './main';
import { useMutation } from './workflow';
import { SessionContext } from './session';
import { api, type Session } from './api';
import type { ReactNode } from 'react';

const account = (id = 1): Session => ({ account: { id, role: 'supporter', name: `利用者${id}` }, csrf_token: 'test' });
const json = (data: unknown, status = 200) => new Response(JSON.stringify(data), { status, headers: { 'Content-Type': 'application/json' } });
function deferred() {
  let resolve!: (r: Response) => void;
  const promise = new Promise<Response>(r => { resolve = r; });
  return { promise, resolve };
}
const wrapper = ({ children }: { children: ReactNode }) => <SessionContext.Provider value={account()}>{children}</SessionContext.Provider>;
beforeEach(() => {
  history.replaceState(null, '', '/supporter');
  Object.defineProperty(document, 'visibilityState', { configurable: true, value: 'visible' });
});
afterEach(() => vi.unstubAllGlobals());

function setupSession() {
  const checks: ReturnType<typeof deferred>[] = [];
  vi.stubGlobal('fetch', vi.fn((url: string, options: RequestInit = {}) => {
    if (url === '/api/v1/session' && !options.method) {
      const d = deferred(); checks.push(d); return d.promise;
    }
    if (options.method === 'DELETE') return Promise.resolve(json({ data: {} }));
    if (options.method === 'POST') return Promise.resolve(json({ data: account(2) }));
    return Promise.resolve(json({ items: [], fetched_at: new Date().toISOString() }));
  }));
  render(<App/>);
  return checks;
}
async function finish(d: ReturnType<typeof deferred>, response: Response) {
  await act(async () => { d.resolve(response); });
}
async function loginAsSecond() {
  fireEvent.change(screen.getByLabelText('ログイン名'), { target: { value: 'supporter2' } });
  fireEvent.change(screen.getByLabelText('パスワード'), { target: { value: 'test-password' } });
  fireEvent.click(screen.getByRole('button', { name: 'ログイン' }));
  await screen.findByText('利用者2');
}

describe('session response ordering', () => {
  it('does not restore a session after logout when an old 200 arrives', async () => {
    const checks = setupSession(); await finish(checks[0], json({ data: account() }));
    fireEvent(document, new Event('visibilitychange'));
    fireEvent.click(screen.getByRole('button', { name: 'ログアウト' }));
    await screen.findByRole('button', { name: 'ログイン' });
    await finish(checks[1], json({ data: account() }));
    expect(screen.queryByText('利用者1')).toBeNull();
    expect(screen.getByRole('button', { name: 'ログイン' })).toBeTruthy();
  });
  it.each([200, 401])('ignores old %s after a new login', async status => {
    const checks = setupSession(); await finish(checks[0], json({ data: account() }));
    fireEvent(document, new Event('visibilitychange'));
    fireEvent.click(screen.getByRole('button', { name: 'ログアウト' }));
    await screen.findByRole('button', { name: 'ログイン' });
    await loginAsSecond();
    await finish(checks[1], json({ data: account(), message: 'expired' }, status));
    expect(screen.getByText('利用者2')).toBeTruthy();
  });
  it.each([200, 401])('adopts only the latest visibility check despite an older %s', async status => {
    const checks = setupSession(); await finish(checks[0], json({ data: account() }));
    fireEvent(document, new Event('visibilitychange')); fireEvent(document, new Event('visibilitychange'));
    await finish(checks[2], json({ data: account(2) }));
    await finish(checks[1], json({ data: account() }, status));
    expect(screen.getByText('利用者2')).toBeTruthy();
  });
  it('ignores an old business API 401 after login changes', async () => {
    const checks = setupSession(); await finish(checks[0], json({ data: account() }));
    const old = deferred(); vi.mocked(fetch).mockImplementationOnce(() => old.promise);
    const request = api('/old').catch(() => undefined);
    fireEvent.click(screen.getByRole('button', { name: 'ログアウト' }));
    await screen.findByRole('button', { name: 'ログイン' }); await loginAsSecond();
    await finish(old, json({ message: 'expired' }, 401)); await request;
    expect(screen.getByText('利用者2')).toBeTruthy();
  });
  it.each(['login', 'logout'])('does not start visibility checks during %s', async operation => {
    const checks = setupSession();
    await finish(checks[0], operation === 'login' ? json({}, 401) : json({ data: account() }));
    const d = deferred(); vi.mocked(fetch).mockImplementationOnce(() => d.promise);
    if (operation === 'login') {
      fireEvent.change(screen.getByLabelText('ログイン名'), { target: { value: 'supporter2' } });
      fireEvent.change(screen.getByLabelText('パスワード'), { target: { value: 'test-password' } });
      fireEvent.click(screen.getByRole('button', { name: 'ログイン' }));
    } else fireEvent.click(screen.getByRole('button', { name: 'ログアウト' }));
    fireEvent(document, new Event('visibilitychange'));
    expect(checks).toHaveLength(1);
    await finish(d, json({ data: account(2) }));
    if (operation === 'login') expect(screen.getByText('利用者2')).toBeTruthy();
    else expect(screen.getByRole('button', { name: 'ログイン' })).toBeTruthy();
  });
  it('expires the current session on a current business API 401', async () => {
    const checks = setupSession(); await finish(checks[0], json({ data: account() }));
    vi.mocked(fetch).mockResolvedValueOnce(json({}, 401));
    await act(async () => { await api('/current').catch(() => undefined); });
    expect(screen.getByRole('button', { name: 'ログイン' })).toBeTruthy();
  });
  it('invalidates previous business requests when a check adopts another account', async () => {
    const checks = setupSession(); await finish(checks[0], json({ data: account() }));
    const d = deferred(); vi.mocked(fetch).mockImplementationOnce(() => d.promise);
    const old = api('/old').catch(() => undefined);
    fireEvent(document, new Event('visibilitychange')); await finish(checks[1], json({ data: account(2) }));
    await finish(d, json({}, 401)); await old;
    expect(screen.getByText('利用者2')).toBeTruthy();
  });
  it('retains the session and allows retry when logout fails', async () => {
    const checks = setupSession(); await finish(checks[0], json({ data: account() }));
    vi.mocked(fetch).mockRejectedValueOnce(new Error('offline'));
    fireEvent.click(screen.getByRole('button', { name: 'ログアウト' }));
    await screen.findByText('offline'); expect(screen.getByText('利用者1')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'ログアウト' }));
    await screen.findByRole('button', { name: 'ログイン' });
  });
});

describe('idempotent form retries', () => {
  it('keeps the key for unresolved A across A -> B -> A and separates targets', async () => {
    const send = vi.fn().mockRejectedValue(new Error('lost response')); vi.stubGlobal('fetch', send);
    const { result } = renderHook(useMutation, { wrapper });
    for (const [path, body] of [['/notices/1', 'A'], ['/notices/1', 'A'], ['/notices/1', 'B'], ['/notices/1', 'A'], ['/notices/2', 'A']]) {
      await act(async () => { await result.current.send(path, 'POST', { recipient: body }, true); });
    }
    const keys = send.mock.calls.map(c => c[1].headers['Idempotency-Key']);
    expect(keys[0]).toBe(keys[1]); expect(keys[0]).toBe(keys[3]); expect(keys[0]).not.toBe(keys[2]); expect(keys[0]).not.toBe(keys[4]);
  });
  it('retains a key after invalid JSON and starts a new operation after success', async () => {
    const send = vi.fn().mockResolvedValueOnce(new Response('broken')).mockImplementation(() => Promise.resolve(json({ data: { id: 1, version: 1 } })));
    vi.stubGlobal('fetch', send); const { result } = renderHook(useMutation, { wrapper });
    for (let i = 0; i < 3; i++) await act(async () => { await result.current.send('/notices/1', 'POST', { recipient: 'A' }, true); });
    const keys = send.mock.calls.map(c => c[1].headers['Idempotency-Key']);
    expect(keys[0]).toBe(keys[1]); expect(keys[1]).not.toBe(keys[2]);
  });
  it('separates methods and discards keys when the form unmounts', async () => {
    const send = vi.fn().mockRejectedValue(new Error('offline')); vi.stubGlobal('fetch', send);
    const first = renderHook(useMutation, { wrapper });
    await act(async () => { await first.result.current.send('/notice', 'POST', {}, true); });
    await act(async () => { await first.result.current.send('/notice', 'PATCH', {}, true); });
    first.unmount();
    const second = renderHook(useMutation, { wrapper });
    await act(async () => { await second.result.current.send('/notice', 'POST', {}, true); });
    const keys = send.mock.calls.map(c => c[1].headers['Idempotency-Key']);
    expect(new Set(keys).size).toBe(3);
  });
  it('blocks simultaneous sends', async () => {
    const d = deferred(); const send = vi.fn(() => d.promise); vi.stubGlobal('fetch', send);
    const { result } = renderHook(useMutation, { wrapper });
    let first!: Promise<unknown>;
    await act(async () => { first = result.current.send('/notice', 'POST', {}, true); await result.current.send('/notice', 'POST', {}, true); });
    expect(send).toHaveBeenCalledTimes(1);
    await finish(d, json({ data: { id: 1, version: 1 } })); await first;
    await waitFor(() => expect(result.current.busy).toBe(false));
  });
});
