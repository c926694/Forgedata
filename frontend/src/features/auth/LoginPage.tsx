import { useState, type FormEvent } from 'react';
import { Mark, ThemeButton, type Theme } from '../../app/Appearance';
import { Feedback } from '../../shared/ui';

export function Login({ onLogin, error, toggleTheme, theme }: {
  onLogin: (username: string, password: string) => Promise<void>; error?: string; toggleTheme: () => void; theme: Theme | null;
}) {
  const [busy, setBusy] = useState(false);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    setBusy(true);
    try { await onLogin(String(form.get('username')), String(form.get('password'))); }
    finally { setBusy(false); }
  }
  return <div className="auth-shell">
    <div className="auth-top"><span><Mark /> Forgedata</span><ThemeButton theme={theme} toggle={toggleTheme} /></div>
    <main className="login">
      <Mark large /><h1>登录工作台</h1><p>使用工作区账号继续。</p>
      <Feedback error={error} />
      <form onSubmit={(event) => { void submit(event); }}>
        <label>账号<input type="text" name="username" autoComplete="username" required /></label>
        <label>密码<input type="password" name="password" autoComplete="current-password" required /></label>
        <button className="primary" disabled={busy}>{busy ? '正在登录…' : '登录'}</button>
      </form>
    </main>
  </div>;
}
