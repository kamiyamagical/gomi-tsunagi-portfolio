import { useEffect, useState } from 'react';
import { api } from './api';
export function useData<T>(path: string) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState('');
  useEffect(() => {
    const c = new AbortController();
    setData(null);
    setError('');
    api<T>(path, { signal: c.signal })
      .then((x) => {
        if (!c.signal.aborted) setData(x);
      })
      .catch((e) => {
        if (!c.signal.aborted) setError(e.message);
      });
    return () => c.abort();
  }, [path]);
  return { data, error };
}
