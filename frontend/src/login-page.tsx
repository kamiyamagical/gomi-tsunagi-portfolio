import { useState, type FormEvent } from 'react';
export function Login({
  onLogin,
}: {
  onLogin: (name: string, password: string) => Promise<void>;
}) {
  const [name, setName] = useState('');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  async function submit(e: FormEvent) {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      await onLogin(name, password);
      setPassword('');
    } catch (e) {
      setError(e instanceof Error ? e.message : 'ログインできませんでした。');
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="login card">
      <p>
        <a href="/">← トップページへ</a>
      </p>
      <p className="eyebrow">支援の予定と結果をつなぐ</p>
      <h1>ログイン</h1>
      <p>窓口・収集担当者・関係者の共通入口です。</p>
      <form onSubmit={(e) => void submit(e)}>
        <label>
          ログイン名
          <input
            autoComplete="username"
            value={name}
            onChange={(e) => setName(e.target.value)}
            required
            maxLength={100}
          />
        </label>
        <label>
          パスワード
          <input
            type="password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            required
            maxLength={256}
          />
        </label>
        {error && (
          <p role="alert" className="error">
            {error}
          </p>
        )}
        <button className="primary" disabled={busy}>
          {busy ? '確認中…' : 'ログイン'}
        </button>
      </form>
      <p className="muted">支援を受けるご本人のアカウントは必要ありません。</p>
    </section>
  );
}
