import { Button, Skeleton, cn } from '@chargespot/ui';
import { CalendarClock, History, Loader2, MapPinned } from 'lucide-react';
import { Link, useSearchParams } from 'react-router-dom';
import { useAuth } from '@/auth/AuthProvider';
import { BookingCard } from '@/components/bookings/BookingCard';
import { EmptyState, ErrorState } from '@/components/common/States';
import { FormAlert } from '@/components/common/FormAlert';
import { AppPage } from '@/components/layout/AppLayout';
import { formatDateTime } from '@/lib/format';
import { useBookingRules, useReservations } from '@/lib/queries';
import { usePageMeta } from '@/lib/seo';

const TABS = [
  { key: 'upcoming', label: 'Upcoming', icon: CalendarClock },
  { key: 'past', label: 'Past', icon: History },
] as const;

function StrikeNotice() {
  const { user } = useAuth();
  const { data: rules } = useBookingRules();
  if (!user) return null;
  const blocked = user.booking_blocked_until && new Date(user.booking_blocked_until) > new Date();
  if (blocked) {
    return (
      <FormAlert>
        Booking is paused until <strong>{formatDateTime(user.booking_blocked_until!)}</strong> because of missed bookings. Your existing bookings
        still stand.
      </FormAlert>
    );
  }
  if (!user.no_show_strikes || !rules) return null;
  return (
    <p className="rounded-md bg-status-reserved-bg p-3 text-sm text-status-reserved">
      You have {user.no_show_strikes} missed-booking strike{user.no_show_strikes === 1 ? '' : 's'}. At {rules.max_strikes}, booking pauses for{' '}
      {rules.block_days} days. Cancel at least {rules.cancel_cutoff_minutes} minutes before the start to avoid strikes.
    </p>
  );
}

export function BookingsPage() {
  usePageMeta({ title: 'My bookings', noindex: true });
  const [params, setParams] = useSearchParams();
  const scope = params.get('tab') === 'past' ? 'past' : 'upcoming';
  const q = useReservations(scope);
  const items = q.data?.pages.flatMap((p) => p.data) ?? [];
  const total = q.data?.pages[0]?.total_items ?? 0;

  return (
    <AppPage
      title="My bookings"
      actions={
        <Button asChild variant="cta">
          <Link to="/app/find">
            <MapPinned aria-hidden="true" /> Book a charger
          </Link>
        </Button>
      }
    >
      <div className="grid gap-5">
        <StrikeNotice />
        <div role="tablist" aria-label="Bookings" className="flex w-fit gap-1 rounded-lg bg-muted p-1">
          {TABS.map(({ key, label, icon: Icon }) => (
            <button
              key={key}
              role="tab"
              type="button"
              id={`tab-${key}`}
              aria-selected={scope === key}
              aria-controls="bookings-panel"
              onClick={() => setParams(key === 'past' ? { tab: 'past' } : {}, { replace: true })}
              className={cn(
                'inline-flex min-h-touch cursor-pointer items-center gap-2 rounded-md px-4 text-sm font-medium transition-colors duration-fast',
                'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
                scope === key ? 'bg-card text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground',
              )}
            >
              <Icon className="size-4" aria-hidden="true" /> {label}
            </button>
          ))}
        </div>

        <section id="bookings-panel" role="tabpanel" aria-labelledby={`tab-${scope}`}>
          {q.isLoading ? (
            <div className="grid gap-3" aria-busy="true" aria-label="Loading bookings">
              {[0, 1, 2].map((i) => (
                <Skeleton key={i} className="h-24" />
              ))}
            </div>
          ) : q.isError ? (
            <ErrorState message={q.error.message} onRetry={() => q.refetch()} />
          ) : !items.length ? (
            scope === 'upcoming' ? (
              <EmptyState icon={CalendarClock} title="No upcoming bookings" action={<Button asChild><Link to="/app/find">Find a charger</Link></Button>}>
                Find a charger that fits your car and reserve a time sized to the charge you need.
              </EmptyState>
            ) : (
              <EmptyState icon={History} title="No past bookings yet">
                Finished, cancelled and missed bookings show up here.
              </EmptyState>
            )
          ) : (
            <>
              <p className="mb-3 text-sm text-muted-foreground" aria-live="polite">
                {total} booking{total === 1 ? '' : 's'}
              </p>
              <ul className="grid gap-3">
                {items.map((r) => (
                  <BookingCard key={r.id} r={r} />
                ))}
              </ul>
              {q.hasNextPage ? (
                <div className="mt-4 flex justify-center">
                  <Button variant="outline" onClick={() => q.fetchNextPage()} disabled={q.isFetchingNextPage}>
                    {q.isFetchingNextPage ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
                    Show more
                  </Button>
                </div>
              ) : null}
            </>
          )}
        </section>
      </div>
    </AppPage>
  );
}
