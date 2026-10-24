import { useRef, useState } from 'react';
import { api, type Detail } from './api';
import { useSession } from './session';
export function useMutation() {
  const { csrf_token } = useSession();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const attempt = useRef({ body: '', key: '' });
  const sending = useRef(false);
  async function send<T>(path: string, method: string, value: unknown) {
    if (sending.current) return null;
    sending.current = true;
    const body = JSON.stringify(value);
    const key =
      body === attempt.current.body ? attempt.current.key : crypto.randomUUID();
    attempt.current = { body, key };
    setBusy(true);
    setError('');
    try {
      return await api<Detail<T>>(path, {
        method,
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': csrf_token,
          'Idempotency-Key': key,
        },
        body,
      });
    } catch (e) {
      setError(e instanceof Error ? e.message : '保存できませんでした');
      return null;
    } finally {
      sending.current = false;
      setBusy(false);
    }
  }
  return { busy, error, send };
}
