import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Field,
  Textarea,
  cn,
} from '@chargespot/ui';
import {
  AlertCircle,
  AlertTriangle,
  Ban,
  BatteryCharging,
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  CircleCheck,
  CircleSlash,
  Clock,
  Flag,
  Inbox,
  Loader2,
  type LucideIcon,
} from 'lucide-react';
import { useState, type ReactNode } from 'react';
import { Toaster as Sonner } from 'sonner';
import { useIsDark } from '@/lib/hooks';
import type { BookingStatus, Paged } from '@/lib/types';

export function Toaster() {
  const dark = useIsDark();
  return <Sonner theme={dark ? 'dark' : 'light'} position="top-right" closeButton richColors toastOptions={{ classNames: { toast: 'font-sans' } }} />;
}

export function PageHeader({ title, description, actions }: { title: string; description?: ReactNode; actions?: ReactNode }) {
  return (
    <header className="flex flex-wrap items-end justify-between gap-3">
      <div className="min-w-0">
        <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
        {description ? <p className="mt-1 text-sm text-muted-foreground">{description}</p> : null}
      </div>
      {actions ? <div className="flex flex-wrap gap-2">{actions}</div> : null}
    </header>
  );
}

export function Spinner({ label = 'Loading' }: { label?: string }) {
  return (
    <div role="status" className="flex items-center justify-center gap-2 py-16 text-muted-foreground">
      <Loader2 className="size-5 animate-spin" aria-hidden="true" /> {label}…
    </div>
  );
}

export function Empty({ icon: Icon = Inbox, title, children }: { icon?: LucideIcon; title: string; children?: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-2 px-6 py-14 text-center">
      <span className="grid size-11 place-items-center rounded-full bg-secondary text-secondary-foreground">
        <Icon className="size-5" aria-hidden="true" />
      </span>
      <p className="font-medium">{title}</p>
      {children ? <div className="max-w-sm text-sm text-muted-foreground">{children}</div> : null}
    </div>
  );
}

export function ErrorBox({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  return (
    <div role="alert" className="flex flex-col items-center gap-3 px-6 py-12 text-center">
      <AlertTriangle className="size-6 text-destructive" aria-hidden="true" />
      <p className="text-sm text-muted-foreground">{(error as Error)?.message ?? 'Something went wrong.'}</p>
      {onRetry ? (
        <Button variant="outline" size="sm" onClick={onRetry}>
          Try again
        </Button>
      ) : null}
    </div>
  );
}

export function FormAlert({ tone = 'error', children }: { tone?: 'error' | 'success'; children: ReactNode }) {
  const Icon = tone === 'error' ? AlertCircle : CheckCircle2;
  return (
    <div
      role={tone === 'error' ? 'alert' : 'status'}
      className={cn(
        'flex gap-2 rounded-md border p-3 text-sm',
        tone === 'error'
          ? 'border-destructive/40 bg-status-offline-bg text-status-offline'
          : 'border-status-available/40 bg-status-available-bg text-status-available',
      )}
    >
      <Icon className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
      <div>{children}</div>
    </div>
  );
}

// ---- Tables

export function Table({ children, label }: { children: ReactNode; label: string }) {
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left text-sm" aria-label={label}>
        {children}
      </table>
    </div>
  );
}

export function Th({ children, className }: { children?: ReactNode; className?: string }) {
  return (
    <th scope="col" className={cn('whitespace-nowrap border-b bg-muted/50 px-3 py-2.5 text-xs font-semibold uppercase tracking-wide text-muted-foreground', className)}>
      {children}
    </th>
  );
}

export function Td({ children, className, colSpan }: { children?: ReactNode; className?: string; colSpan?: number }) {
  return (
    <td colSpan={colSpan} className={cn('border-b px-3 py-2.5 align-top', className)}>
      {children}
    </td>
  );
}

/** A table body that handles loading / error / empty states. */
export function TableState<T>({
  q,
  cols,
  empty,
  children,
}: {
  q: { isLoading: boolean; isError: boolean; error: unknown; data?: Paged<T> | T[]; refetch: () => void };
  cols: number;
  empty: string;
  children: (rows: T[]) => ReactNode;
}) {
  const rows = Array.isArray(q.data) ? q.data : q.data?.data;
  return (
    <tbody>
      {q.isLoading ? (
        <tr>
          <td colSpan={cols}>
            <Spinner />
          </td>
        </tr>
      ) : q.isError ? (
        <tr>
          <td colSpan={cols}>
            <ErrorBox error={q.error} onRetry={q.refetch} />
          </td>
        </tr>
      ) : !rows || rows.length === 0 ? (
        <tr>
          <td colSpan={cols}>
            <Empty title={empty} />
          </td>
        </tr>
      ) : (
        children(rows)
      )}
    </tbody>
  );
}

export function Pagination({ data, onPage }: { data?: Paged<unknown>; onPage: (p: number) => void }) {
  if (!data || data.total_pages <= 1) {
    return data ? <p className="px-3 py-3 text-xs text-muted-foreground">{data.total_items} total</p> : null;
  }
  return (
    <nav className="flex items-center justify-between gap-3 px-3 py-3 text-sm" aria-label="Pagination">
      <p className="text-muted-foreground">
        Page {data.page} of {data.total_pages} · {data.total_items} total
      </p>
      <div className="flex gap-1">
        <Button variant="outline" size="sm" disabled={data.page <= 1} onClick={() => onPage(data.page - 1)}>
          <ChevronLeft aria-hidden="true" /> Previous
        </Button>
        <Button variant="outline" size="sm" disabled={data.page >= data.total_pages} onClick={() => onPage(data.page + 1)}>
          Next <ChevronRight aria-hidden="true" />
        </Button>
      </div>
    </nav>
  );
}

/** A white panel for tables and forms. */
export function Panel({ children, className }: { children: ReactNode; className?: string }) {
  return <section className={cn('overflow-hidden rounded-lg border bg-card', className)}>{children}</section>;
}

export function Toolbar({ children }: { children: ReactNode }) {
  return <div className="flex flex-wrap items-end gap-2 border-b p-3">{children}</div>;
}

// ---- Status pills (icon + label + color)

export function Pill({ icon: Icon, label, className }: { icon?: LucideIcon; label: string; className?: string }) {
  return (
    <span className={cn('inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-2 py-0.5 text-xs font-medium', className)}>
      {Icon ? <Icon className="size-3.5 shrink-0" aria-hidden="true" strokeWidth={2.25} /> : null}
      {label}
    </span>
  );
}

const BOOKING: Record<BookingStatus, { label: string; icon: LucideIcon; className: string }> = {
  pending: { label: 'Hold', icon: Clock, className: 'bg-status-reserved-bg text-status-reserved' },
  confirmed: { label: 'Confirmed', icon: CircleCheck, className: 'bg-status-available-bg text-status-available' },
  checked_in: { label: 'Charging', icon: BatteryCharging, className: 'bg-status-charging-bg text-status-charging' },
  completed: { label: 'Completed', icon: Flag, className: 'bg-muted text-muted-foreground' },
  cancelled: { label: 'Cancelled', icon: Ban, className: 'bg-muted text-muted-foreground' },
  no_show: { label: 'No-show', icon: CircleSlash, className: 'bg-status-offline-bg text-status-offline' },
};
export const BOOKING_STATUS_LABELS = Object.fromEntries(Object.entries(BOOKING).map(([k, v]) => [k, v.label])) as Record<BookingStatus, string>;

export function BookingBadge({ status }: { status: BookingStatus }) {
  const m = BOOKING[status];
  return <Pill icon={m.icon} label={m.label} className={m.className} />;
}

export const tone = {
  good: 'bg-status-available-bg text-status-available',
  warn: 'bg-status-reserved-bg text-status-reserved',
  bad: 'bg-status-offline-bg text-status-offline',
  info: 'bg-status-charging-bg text-status-charging',
  muted: 'bg-muted text-muted-foreground',
};

// ---- Dialogs

/** Confirm a consequential action; optional required reason. */
export function ConfirmDialog({
  open,
  onOpenChange,
  title,
  description,
  confirmLabel,
  destructive,
  reasonLabel,
  pending,
  onConfirm,
  children,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
  title: string;
  description?: ReactNode;
  confirmLabel: string;
  destructive?: boolean;
  /** Ask for a reason (required, 3+ characters). */
  reasonLabel?: string;
  pending?: boolean;
  onConfirm: (reason: string) => void;
  children?: ReactNode;
}) {
  const [reason, setReason] = useState('');
  const needsReason = !!reasonLabel;
  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) setReason('');
        onOpenChange(o);
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          {description ? <DialogDescription>{description}</DialogDescription> : null}
        </DialogHeader>
        {children}
        {needsReason ? (
          <Field label={reasonLabel}>
            <Textarea rows={3} maxLength={300} value={reason} onChange={(e) => setReason(e.target.value)} />
          </Field>
        ) : null}
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            Back
          </Button>
          <Button
            variant={destructive ? 'destructive' : 'default'}
            disabled={pending || (needsReason && reason.trim().length < 3)}
            onClick={() => onConfirm(reason.trim())}
          >
            {pending ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
            {confirmLabel}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/** A small labelled filter control. */
export function FilterField({ label, children, className }: { label: string; children: ReactNode; className?: string }) {
  return (
    <label className={cn('grid gap-1 text-xs font-medium text-muted-foreground', className)}>
      {label}
      {children}
    </label>
  );
}

export function Stars({ rating }: { rating: number }) {
  return (
    <span aria-label={`${rating} out of 5 stars`} className="whitespace-nowrap tabular-nums text-status-reserved">
      {'★'.repeat(rating)}
      <span className="text-muted-foreground/40">{'★'.repeat(5 - rating)}</span>
    </span>
  );
}
