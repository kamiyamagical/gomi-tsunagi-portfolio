import { useState, useRef, useCallback, useEffect } from 'react';
import { api, APIError } from './api';
const time = (v: string) =>
  new Date(v).toLocaleString('ja-JP', { timeZone: 'Asia/Tokyo' });
export function useRemote<T extends { fetched_at: string }>(path: string) {
  const [state, setState] = useState<{
    path: string;
    data: T | null;
    error: string;
    loading: boolean;
  }>({ path, data: null, error: '', loading: true });
  const request = useRef<AbortController | null>(null);
  const refresh = useCallback(async () => {
    request.current?.abort();
    const c = new AbortController();
    request.current = c;
    setState((s) => ({
      path,
      data: s.path === path ? s.data : null,
      error: '',
      loading: true,
    }));
    try {
      const data = await api<T>(path, { signal: c.signal });
      if (!c.signal.aborted)
        setState({ path, data, error: '', loading: false });
    } catch (e) {
      if (!c.signal.aborted)
        setState((s) => ({
          path,
          data:
            e instanceof APIError && [401, 403, 404].includes(e.status)
              ? null
              : s.data,
          error:
            e instanceof APIError
              ? e.message
              : '通信に失敗しました。接続を確認してください。',
          loading: false,
        }));
    }
  }, [path]);
  useEffect(() => {
    void refresh();
    const visible = () => {
      if (document.visibilityState === 'visible') void refresh();
    };
    document.addEventListener('visibilitychange', visible);
    window.addEventListener('online', visible);
    return () => {
      request.current?.abort();
      document.removeEventListener('visibilitychange', visible);
      window.removeEventListener('online', visible);
    };
  }, [refresh]);
  return {
    ...(state.path === path ? state : { data: null, error: '', loading: true }),
    refresh,
  };
}
export function RemoteStatus({
  remote,
}: {
  remote: {
    data: { fetched_at: string } | null;
    error: string;
    loading: boolean;
    refresh: () => Promise<void>;
  };
}) {
  return (
    <div className="remote">
      <button disabled={remote.loading} onClick={() => void remote.refresh()}>
        {remote.loading ? '取得中…' : '表示を更新'}
      </button>
      {remote.data && (
        <p className="timestamp">
          取得日時：{time(remote.data.fetched_at)}（日本時間）
        </p>
      )}
      {remote.error && (
        <div className="error" role="alert">
          {remote.error}
          {remote.data && (
            <p>前回取得した情報です。最新の状態を確認できていません。</p>
          )}
        </div>
      )}
    </div>
  );
}
