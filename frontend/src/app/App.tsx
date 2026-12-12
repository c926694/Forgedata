import { useEffect, useMemo, useState } from 'react';
import { ApiError, client, type Profile } from '../shared/api';
import { errorText, Feedback } from '../shared/ui';
import { Login } from '../features/auth/LoginPage';
import { Mark, type Theme } from './Appearance';
import { Console } from './WorkbenchShell';

export function App() {
  const publicApi = useMemo(() => client(), []);
  const [profile, setProfile] = useState<Profile | null | undefined>();
  const [error, setError] = useState<string>();
  const [boot, setBoot] = useState(0);
  const [theme, setTheme] = useState<Theme | null>(() => {
    const stored = localStorage.getItem('forgedata-theme');
    return stored === 'dark' || stored === 'light' ? stored : null;
  });

  useEffect(() => {
    let mounted = true;
    setError(undefined);
    void publicApi<Profile>('/profile').then((value) => { if (mounted) setProfile(value); }).catch((error) => {
      if (!mounted) return;
      setProfile(null);
      if (!(error instanceof ApiError && error.status === 401)) setError(errorText(error));
    });
    return () => { mounted = false; };
  }, [publicApi, boot]);

  useEffect(() => {
    if (theme) document.documentElement.dataset.theme = theme;
    else delete document.documentElement.dataset.theme;
  }, [theme]);

  function toggleTheme() {
    const dark = theme ? theme === 'dark' : matchMedia('(prefers-color-scheme: dark)').matches;
    const next = dark ? 'light' : 'dark';
    localStorage.setItem('forgedata-theme', next);
    setTheme(next);
  }

  async function login(username: string, password: string) {
    setError(undefined);
    try { setProfile(await publicApi<Profile>('/login', { method: 'POST', body: { username, password } })); }
    catch (error) { setError(errorText(error)); }
  }

  async function logout() {
    try { await publicApi('/logout', { method: 'POST' }); setProfile(null); }
    catch (error) { setError(errorText(error)); }
  }

  if (profile === undefined) return <div className="startup"><Mark large /><Feedback loading /></div>;
  if (!profile) return <Login onLogin={login} error={error} toggleTheme={toggleTheme} theme={theme} />;
  if (!profile.memberships.length) return <div className="startup"><Mark large /><h1>暂无工作区权限</h1>
    <div className="actions"><button className="secondary" onClick={() => setBoot((value) => value + 1)}>重新检查</button><button className="primary" onClick={() => { void logout(); }}>退出登录</button></div></div>;
  return <Console profile={profile} onLogout={logout} error={error} toggleTheme={toggleTheme} theme={theme} />;
}
