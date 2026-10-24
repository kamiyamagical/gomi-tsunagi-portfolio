import { useRef, useState } from 'react';
import { api, APIError, type Detail, type Receipt } from './api';
import { useSession } from './session';
export const newKey = () =>
  Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) =>
    b.toString(16).padStart(2, '0'),
  ).join('');

export function useMutation(
  defaultIdempotent = false,
  fallbackError = '保存できませんでした。入力を保持しています。',
) {
  const session = useSession();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [errorStatus, setErrorStatus] = useState<number | null>(null);
  const lock = useRef(false);
  const retry = useRef(new Map<string, string>());
  async function send<T = Receipt>(
    path: string,
    method: string,
    body: unknown,
    idempotent = defaultIdempotent,
  ) {
    if (lock.current) return null;
    lock.current = true;
    setBusy(true);
    setError('');
    setErrorStatus(null);
    setSuccess('');
    try {
      const json = JSON.stringify(body);
      const identity = JSON.stringify([method, path, json]);
      if (idempotent && !retry.current.has(identity))
        retry.current.set(identity, newKey());
      const result = await api<Detail<T>>(path, {
        method,
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': session.csrf_token,
          ...(idempotent
            ? { 'Idempotency-Key': retry.current.get(identity)! }
            : {}),
        },
        body: json,
      });
      retry.current.delete(identity);
      setSuccess('保存しました。');
      return result.data;
    } catch (e) {
      setErrorStatus(e instanceof APIError ? e.status : null);
      setError(e instanceof Error ? e.message : fallbackError);
      return null;
    } finally {
      lock.current = false;
      setBusy(false);
    }
  }
  return { busy, error, errorStatus, success, send };
}
