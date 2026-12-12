import type { ReactNode } from 'react';

export function Page({ title, description, children }: { title: string; description: string; children: ReactNode }) {
  return <div className="management-scroll"><div className="management"><header className="page-title">
    <h1>{title}</h1><p>{description}</p></header>{children}</div></div>;
}

export function read(form: FormData, key: string) { return String(form.get(key) ?? '').trim(); }
