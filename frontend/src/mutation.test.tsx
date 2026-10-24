import { act, renderHook } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { useMutation } from './mutation';
import { SessionContext } from './session';
const wrapper = ({ children }: { children: ReactNode }) => (
  <SessionContext.Provider
    value={{
      account: { id: 1, name: '窓口', role: 'desk' },
      csrf_token: 'csrf',
    }}
  >
    {children}
  </SessionContext.Provider>
);
afterEach(() => vi.unstubAllGlobals());
const ok = () =>
  new Response(
    JSON.stringify({
      data: { id: 1, version: 2 },
      fetched_at: '2026-10-24T00:00:00Z',
    }),
  );
function setup(management: boolean) {
  const fetch = vi.fn<typeof globalThis.fetch>();
  vi.stubGlobal('fetch', fetch);
  const hook = renderHook(() => useMutation(management), { wrapper });
  const send = async (body: unknown, path = '/notices', method = 'POST') => {
    let result;
    await act(async () => {
      result = await hook.result.current.send(path, method, body, true);
    });
    return result;
  };
  const key = (i: number) =>
    (fetch.mock.calls[i][1]!.headers as Record<string, string>)[
      'Idempotency-Key'
    ];
  return { ...hook, fetch, send, key };
}
describe.each([false, true])(
  'workflow/management mutation (default idempotency=%s)',
  (management) => {
    it('retains A→B→A keys after failures, then releases the successful attempt', async () => {
      const h = setup(management);
      h.fetch
        .mockRejectedValueOnce(new Error('offline'))
        .mockRejectedValueOnce(new Error('offline'))
        .mockResolvedValueOnce(ok())
        .mockResolvedValueOnce(ok());
      await h.send({ note: 'A' });
      await h.send({ note: 'B' });
      expect(await h.send({ note: 'A' })).toEqual({ id: 1, version: 2 });
      await h.send({ note: 'A' });
      expect(h.key(0)).toBe(h.key(2));
      expect(h.key(1)).not.toBe(h.key(0));
      expect(h.key(3)).not.toBe(h.key(0));
      expect(h.key(0)).toMatch(/^[0-9a-f]{32}$/);
      expect(
        (h.fetch.mock.calls[0][1]!.headers as Record<string, string>)[
          'X-CSRF-Token'
        ],
      ).toBe('csrf');
    });
    it('separates paths and methods and retains a key after a malformed success response', async () => {
      const h = setup(management);
      h.fetch.mockResolvedValue(new Response('invalid JSON'));
      await h.send({ x: 1 }, '/a');
      await h.send({ x: 1 }, '/b');
      await h.send({ x: 1 }, '/a', 'PATCH');
      await h.send({ x: 1 }, '/a');
      expect(new Set([h.key(0), h.key(1), h.key(2)]).size).toBe(3);
      expect(h.key(3)).toBe(h.key(0));
    });
    it('blocks double submission and exposes 409 without retrying', async () => {
      const h = setup(management);
      let finish!: (r: Response) => void;
      h.fetch.mockImplementation(
        () =>
          new Promise((resolve) => {
            finish = resolve;
          }),
      );
      let first!: Promise<unknown>;
      await act(async () => {
        first = h.result.current.send('/a', 'POST', { expected_version: 1 });
        expect(
          await h.result.current.send('/a', 'POST', { expected_version: 1 }),
        ).toBeNull();
      });
      expect(h.fetch).toHaveBeenCalledTimes(1);
      expect(h.result.current.busy).toBe(true);
      await act(async () => {
        finish(
          new Response(JSON.stringify({ message: '競合' }), { status: 409 }),
        );
        await first;
      });
      expect(h.result.current.errorStatus).toBe(409);
      expect(h.result.current.busy).toBe(false);
      expect(h.fetch).toHaveBeenCalledTimes(1);
      expect(Boolean(h.key(0))).toBe(management);
    });
  },
);
it('supports typed preview results and key generation without randomUUID', async () => {
  const getRandomValues = crypto.getRandomValues.bind(crypto);
  vi.stubGlobal('crypto', { getRandomValues });
  const h = setup(true);
  h.fetch.mockResolvedValue(
    new Response(
      JSON.stringify({ data: { preview_token: 'preview', added: [] } }),
    ),
  );
  await act(async () => {
    const result = await h.result.current.send<{
      preview_token: string;
      added: string[];
    }>('/plans/preview', 'POST', {});
    expect(result?.preview_token).toBe('preview');
  });
  expect(h.key(0)).toBeTruthy();
});
