import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
} from 'react';
import { api, APIError, type Detail, type Session } from './api';
import { advanceAuthGeneration, authGeneration } from './auth-generation';
export const SessionContext = createContext<Session | null>(null);
export function useSession() {
  const value = useContext(SessionContext);
  if (!value) throw new Error('ログインが必要です。');
  return value;
}

export function useAuthentication() {
  const [session, setSession] = useState<Session | null>(null);
  const [checking, setChecking] = useState(true);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const changing = useRef(false);
  const sequence = useRef(0);
  const request = useRef<AbortController | null>(null);
  const mounted = useRef(false);
  const invalidate = useCallback(() => {
    sequence.current++;
    request.current?.abort();
    return advanceAuthGeneration();
  }, []);
  const adopt = useCallback((s: Session) => {
    advanceAuthGeneration();
    setSession(s);
    setError('');
    setChecking(false);
    if (location.pathname !== `/${s.account.role}`)
      history.replaceState(null, '', `/${s.account.role}`);
  }, []);
  const expire = useCallback(() => {
    invalidate();
    setSession(null);
    setChecking(false);
    setError('');
    history.replaceState(null, '', '/login');
  }, [invalidate]);
  useEffect(() => {
    mounted.current = true;
    invalidate();
    const check = async () => {
      if (changing.current) return;
      request.current?.abort();
      const controller = new AbortController();
      request.current = controller;
      const serial = ++sequence.current;
      const generation = authGeneration();
      const current = () =>
        mounted.current &&
        !controller.signal.aborted &&
        serial === sequence.current &&
        generation === authGeneration();
      try {
        // This check handles its own 401 after checking its sequence, so an older
        // check cannot expire a session established by a more recent check.
        const r = await api<Detail<Session>>('/session', {
          signal: controller.signal,
          notifyUnauthorized: false,
        });
        if (current()) adopt(r.data);
      } catch (e) {
        if (!current()) return;
        if (e instanceof APIError && e.status === 401) expire();
        else {
          setError(
            'ログイン状態を確認できません。接続を確認して再読み込みしてください。',
          );
          setChecking(false);
        }
      }
    };
    const expired = (event: Event) => {
      if (
        (event as CustomEvent<{ generation: number }>).detail?.generation ===
        authGeneration()
      )
        expire();
    };
    const visible = () => {
      if (document.visibilityState === 'visible') void check();
    };
    void check();
    window.addEventListener('session-expired', expired);
    document.addEventListener('visibilitychange', visible);
    return () => {
      mounted.current = false;
      invalidate();
      window.removeEventListener('session-expired', expired);
      document.removeEventListener('visibilitychange', visible);
    };
  }, [adopt, expire, invalidate]);
  async function startSession(path: string, body: object, resetRoute = false) {
    if (changing.current) return;
    changing.current = true;
    setBusy(true);
    const generation = invalidate();
    try {
      const r = await api<Detail<Session>>(path, {
        method: 'POST',
        notifyUnauthorized: false,
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      if (mounted.current && generation === authGeneration()) {
        if (resetRoute)
          history.replaceState(null, '', `/${r.data.account.role}`);
        adopt(r.data);
      }
    } finally {
      changing.current = false;
      if (mounted.current) setBusy(false);
    }
  }
  const login = (name: string, password: string) =>
    startSession('/session', { login_name: name, password });
  const switchAccount = (name: string) =>
    startSession('/dev/session', { login_name: name }, true);
  async function logout() {
    if (!session || changing.current) return;
    changing.current = true;
    setBusy(true);
    const generation = invalidate();
    try {
      await api('/session', {
        method: 'DELETE',
        notifyUnauthorized: false,
        headers: { 'X-CSRF-Token': session.csrf_token },
      });
      if (mounted.current && generation === authGeneration()) expire();
    } catch (e) {
      if (mounted.current && generation === authGeneration()) {
        if (e instanceof APIError && e.status === 401) expire();
        else
          setError(
            e instanceof Error ? e.message : 'ログアウトできませんでした。',
          );
      }
    } finally {
      changing.current = false;
      if (mounted.current) setBusy(false);
    }
  }
  return { session, checking, error, busy, login, logout, switchAccount };
}
