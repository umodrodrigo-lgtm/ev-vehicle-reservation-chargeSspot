import { Button } from '@chargespot/ui';
import { AlertTriangle, Loader2, SearchX, type LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';

export function PageSpinner({ label = 'Loading' }: { label?: string }) {
  return (
    <div role="status" className="grid min-h-[50vh] place-items-center text-muted-foreground">
      <span className="inline-flex items-center gap-2">
        <Loader2 className="size-5 animate-spin" aria-hidden="true" />
        {label}…
      </span>
    </div>
  );
}

export function EmptyState({
  icon: Icon = SearchX,
  title,
  children,
  action,
}: {
  icon?: LucideIcon;
  title: string;
  children?: ReactNode;
  action?: ReactNode;
}) {
  return (
    <div className="flex flex-col items-center gap-3 rounded-lg border border-dashed bg-card px-6 py-10 text-center">
      <span className="grid size-12 place-items-center rounded-full bg-secondary text-secondary-foreground">
        <Icon className="size-6" aria-hidden="true" />
      </span>
      <h3 className="text-base font-semibold">{title}</h3>
      {children ? <div className="max-w-sm text-sm text-muted-foreground">{children}</div> : null}
      {action}
    </div>
  );
}

export function ErrorState({ message, onRetry }: { message?: string; onRetry?: () => void }) {
  return (
    <div role="alert" className="flex flex-col items-center gap-3 rounded-lg border border-destructive/40 bg-card px-6 py-10 text-center">
      <span className="grid size-12 place-items-center rounded-full bg-status-offline-bg text-status-offline">
        <AlertTriangle className="size-6" aria-hidden="true" />
      </span>
      <h3 className="text-base font-semibold">Couldn’t load this</h3>
      <p className="max-w-sm text-sm text-muted-foreground">{message ?? 'Something went wrong. Please try again.'}</p>
      {onRetry ? (
        <Button variant="outline" onClick={onRetry}>
          Try again
        </Button>
      ) : null}
    </div>
  );
}
