import type { ReactNode } from 'react';

/** Section-page hero used by About / FAQ / Contact / legal pages. */
export function PageHeader({ eyebrow, title, children }: { eyebrow?: string; title: string; children?: ReactNode }) {
  return (
    <header className="border-b bg-card">
      <div className="container py-12 sm:py-16">
        {eyebrow ? <p className="text-sm font-semibold uppercase tracking-wider text-primary">{eyebrow}</p> : null}
        <h1 className="mt-2 max-w-3xl text-3xl sm:text-4xl">{title}</h1>
        {children ? <div className="mt-4 max-w-2xl text-lg text-muted-foreground">{children}</div> : null}
      </div>
    </header>
  );
}
