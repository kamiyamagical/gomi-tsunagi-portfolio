import { useEffect, useState } from 'react';
import { api, type List } from './api';
import { Desk } from './desk-page';
import { roleNames } from './display';
import { Field } from './field-page';
import { Login } from './login-page';
import { PublicHome } from './public-home';
import { SessionContext, useAuthentication } from './session';
import { Supporter } from './supporter-page';
export function DevelopmentRoles({
  busy,
  onSwitch,
}: {
  busy: boolean;
  onSwitch: (name: string) => Promise<void>;
}) {
  const [accounts, setAccounts] = useState<
    { login_name: string; label: string }[]
  >([]);
  const [error, setError] = useState('');
  const [switching, setSwitching] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    void api<List<{ login_name: string; label: string }>>('/dev/accounts', {
      signal: controller.signal,
      notifyUnauthorized: false,
    })
      .then((r) => {
        if (!controller.signal.aborted && Array.isArray(r.items))
          setAccounts(r.items);
      })
      .catch(() => {});
    return () => controller.abort();
  }, []);
  async function choose(name: string) {
    if (busy || switching) return;
    setSwitching(true);
    setError('');
    try {
      await onSwitch(name);
    } catch (e) {
      setError(
        e instanceof Error ? e.message : '役割を切り替えられませんでした。',
      );
    } finally {
      setSwitching(false);
    }
  }
  if (!accounts.length) return null;
  return (
    <div className="dev-role-switch">
      <label>
        <span>役割・アカウント切替</span>
        <select
          aria-label="役割・アカウントを切り替え"
          aria-describedby="dev-role-help"
          value=""
          disabled={busy || switching}
          onChange={(e) => {
            if (e.target.value) void choose(e.target.value);
          }}
        >
          <option value="">
            {switching ? '切り替え中…' : '切り替え先を選択'}
          </option>
          {accounts.map((a) => (
            <option key={a.login_name} value={a.login_name}>
              {a.label}（{a.login_name}）
            </option>
          ))}
        </select>
      </label>
      <span id="dev-role-help" className="sr-only">
        パスワード入力なしで切り替えます。操作は開発DBに保存されます。
      </span>
      {switching && (
        <span className="sr-only" role="status">
          役割を切り替えています…
        </span>
      )}
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
    </div>
  );
}

export function AuthenticatedApp() {
  const { session, checking, error, busy, login, logout, switchAccount } =
    useAuthentication();
  return (
    <>
      <a className="skip-link" href="#main-content">
        本文へ移動
      </a>
      <header className="brand">
        <div className="container">
          <span className="brand-mark" aria-hidden="true">
            つ
          </span>
          <a className="brand-link" href="/">
            ごみつなぎ
          </a>
          <div className="account">
            {session && (
              <span className="account-identity">
                <small>{roleNames[session.account.role]}</small>
                <span>{session.account.name}</span>
                <small>アカウントID：{session.account.id}</small>
              </span>
            )}
            <DevelopmentRoles
              busy={busy || checking}
              onSwitch={switchAccount}
            />
            {session && (
              <button disabled={busy} onClick={() => void logout()}>
                ログアウト
              </button>
            )}
          </div>
        </div>
      </header>
      <main id="main-content" className="container">
        {error && (
          <p className="error" role="alert">
            {error}
          </p>
        )}
        {checking ? (
          <p>ログイン状態を確認しています…</p>
        ) : !session ? (
          <Login onLogin={login} />
        ) : (
          <SessionContext.Provider value={session}>
            <div key={session.account.id}>
              {session.account.role === 'desk' ? (
                <Desk />
              ) : session.account.role === 'field' ? (
                <Field />
              ) : (
                <Supporter />
              )}
            </div>
          </SessionContext.Provider>
        )}
        <footer>ごみつなぎ｜ごみ出し支援の連絡・予定・実績を共有</footer>
      </main>
    </>
  );
}

export function App() {
  return location.pathname === '/' ? <PublicHome /> : <AuthenticatedApp />;
}
