import { BarChart3, Moon, Sun } from 'lucide-react';

export type Theme = 'light' | 'dark';

export function Mark({ large = false }: { large?: boolean }) {
  return <span className={large ? 'brand-mark large' : 'brand-mark'}><BarChart3 size={large ? 24 : 17} strokeWidth={2.4} /></span>;
}

export function ThemeButton({ theme, toggle }: { theme: Theme | null; toggle: () => void }) {
  const dark = theme ? theme === 'dark' : matchMedia('(prefers-color-scheme: dark)').matches;
  return <button className="icon" title="切换颜色主题" aria-label={dark ? '切换到浅色主题' : '切换到深色主题'} onClick={toggle}>
    {dark ? <Sun size={16} /> : <Moon size={16} />}</button>;
}
