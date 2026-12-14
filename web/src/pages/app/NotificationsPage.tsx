import { Button, Card, Skeleton, cn } from '@chargespot/ui';
import { Ban, Bell, BellRing, CheckCheck, CircleCheck, Clock, type LucideIcon } from 'lucide-react';
import { useState } from 'react';
import { Link } from 'react-router-dom';
import { toast } from 'sonner';
import { EmptyState, ErrorState } from '@/components/common/States';
import { AppPage } from '@/components/layout/AppLayout';
import { toApiError } from '@/lib/api';
import { formatDateTime } from '@/lib/format';
import { useNotificationMutations, useNotifications } from '@/lib/queries';
import { usePageMeta } from '@/lib/seo';
import type { AppNotification } from '@/lib/types';

const ICONS: Record<string, LucideIcon> = {
  booking_confirmed: CircleCheck,
  booking_cancelled: Ban,
  booking_reminder: Clock,
};

function timeAgo(iso: string) {
  const s = (Date.now() - new Date(iso).getTime()) / 1000;
  if (s < 60) return 'just now';
  if (s < 3600) return `${Math.floor(s / 60)} min ago`;
  if (s < 86_400) return `${Math.floor(s / 3600)} h ago`;
  return formatDateTime(iso, { day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' });
}

function Item({ n, onOpen }: { n: AppNotification; onOpen: (n: AppNotification) => void }) {
  const Icon = ICONS[n.type] ?? Bell;
  const unread = !n.read_at;
  const content = (
    <Card className={cn('flex gap-3 p-4 transition-colors duration-fast group-hover:border-primary/50', unread && 'border-primary/40 bg-secondary/30')}>
      <span className="grid size-10 shrink-0 place-items-center rounded-full bg-secondary text-secondary-foreground">
        <Icon className="size-5" aria-hidden="true" />
      </span>
      <div className="min-w-0 flex-1">
        <p className="flex items-start justify-between gap-3">
          <span className={cn('font-medium', unread && 'font-semibold')}>
            {unread ? <span className="sr-only">Unread: </span> : null}
            {n.title}
          </span>
          <span className="shrink-0 text-xs text-muted-foreground">{timeAgo(n.created_at)}</span>
        </p>
        <p className="mt-1 text-sm text-muted-foreground">{n.body}</p>
      </div>
      {unread ? <span className="mt-2 size-2.5 shrink-0 rounded-full bg-primary" aria-hidden="true" /> : null}
    </Card>
  );
  const rid = n.data?.reservation_id;
  return (
    <li>
      {rid ? (
        <Link to={`/app/bookings/${rid}`} className="group block rounded-lg" onClick={() => onOpen(n)}>
          {content}
        </Link>
      ) : (
        <button type="button" className="group block w-full cursor-pointer rounded-lg text-left" onClick={() => onOpen(n)}>
          {content}
        </button>
      )}
    </li>
  );
}

export function NotificationsPage() {
  usePageMeta({ title: 'Notifications', noindex: true });
  const [page, setPage] = useState(1);
  const q = useNotifications(page);
  const { markRead, markAllRead } = useNotificationMutations();
  const data = q.data;

  const open = (n: AppNotification) => {
    if (!n.read_at) markRead.mutate(n.id);
  };

  return (
    <AppPage
      title="Notifications"
      description="Booking confirmations, reminders and changes."
      actions={
        data && data.unread > 0 ? (
          <Button
            variant="outline"
            disabled={markAllRead.isPending}
            onClick={() => markAllRead.mutate(undefined, { onError: (e) => toast.error(toApiError(e).message) })}
          >
            <CheckCheck aria-hidden="true" /> Mark all as read
          </Button>
        ) : null
      }
    >
      {q.isLoading ? (
        <div className="grid gap-3" aria-busy="true" aria-label="Loading notifications">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-20" />
          ))}
        </div>
      ) : q.isError ? (
        <ErrorState message={q.error.message} onRetry={() => q.refetch()} />
      ) : !data?.data.length ? (
        <EmptyState icon={BellRing} title="You’re all caught up">
          We’ll let you know here when a booking is confirmed, about to start or changes. Choose email or in-app alerts in{' '}
          <Link to="/app/profile" className="font-medium text-primary underline-offset-2 hover:underline">
            Profile & settings
          </Link>
          .
        </EmptyState>
      ) : (
        <>
          <ul className="grid gap-3">
            {data.data.map((n) => (
              <Item key={n.id} n={n} onOpen={open} />
            ))}
          </ul>
          {data.total_pages > 1 ? (
            <nav aria-label="Pages" className="mt-4 flex items-center justify-center gap-3">
              <Button variant="outline" disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>
                Newer
              </Button>
              <span className="text-sm text-muted-foreground tabular-nums">
                Page {data.page} of {data.total_pages}
              </span>
              <Button variant="outline" disabled={page >= data.total_pages} onClick={() => setPage((p) => p + 1)}>
                Older
              </Button>
            </nav>
          ) : null}
        </>
      )}
    </AppPage>
  );
}
