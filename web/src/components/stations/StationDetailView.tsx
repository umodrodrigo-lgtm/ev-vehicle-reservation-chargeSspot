import { Badge, Button, Card, CardContent, CardHeader, CardTitle, Skeleton, StatusBadge, cn } from '@chargespot/ui';
import {
  ArrowLeft,
  CalendarClock,
  Car,
  ChevronRight,
  CircleCheck,
  CircleX,
  Clock,
  Coffee,
  Heart,
  Navigation,
  ParkingCircle,
  Phone,
  Plug,
  PlugZap,
  ShoppingBag,
  Star,
  Store,
  Toilet,
  Utensils,
  Wifi,
  type LucideIcon,
} from 'lucide-react';
import { lazy, Suspense } from 'react';
import { Link, useParams } from 'react-router-dom';
import { toast } from 'sonner';
import { useOptionalActiveVehicle } from '@/app/ActiveVehicle';
import { useAuth } from '@/auth/AuthProvider';
import { ErrorState } from '@/components/common/States';
import { StationReviews } from '@/components/reviews/StationReviews';
import { VehicleSelect } from '@/components/vehicles/VehicleSelect';
import { toApiError } from '@/lib/api';
import { stationState } from './status';
import {
  AMENITY_LABELS,
  DAYS,
  connectorLabel,
  formatDateTime,
  formatDayHours,
  formatKw,
  is24x7,
  osmDirectionsUrl,
  todayKey,
} from '@/lib/format';
import { useStation, useToggleFavorite } from '@/lib/queries';
import { usePageMeta } from '@/lib/seo';
import type { Charger, StationDetail } from '@/lib/types';

const StationMap = lazy(() => import('@/components/map/StationMap'));

const AMENITY_ICONS: Record<string, LucideIcon> = {
  cafe: Coffee,
  convenience_store: Store,
  food: Utensils,
  parking: ParkingCircle,
  restroom: Toilet,
  shopping: ShoppingBag,
  wifi: Wifi,
};

function ChargerRow({ c, bookable }: { c: Charger; bookable?: boolean }) {
  const Icon = c.current_type === 'DC' ? PlugZap : Plug;
  return (
    <li className="flex flex-col gap-3 py-4 sm:flex-row sm:items-center sm:justify-between">
      <div className="flex items-start gap-3">
        <span className="grid size-11 shrink-0 place-items-center rounded-lg bg-muted">
          <Icon className="size-5" aria-hidden="true" />
        </span>
        <div>
          <p className="font-semibold">
            {c.label}
            <span className="ml-2 font-normal text-muted-foreground">
              <span className="tabular-nums">{formatKw(c.power_kw)}</span> {c.current_type === 'DC' ? 'DC fast' : 'AC'}
            </span>
          </p>
          <ul className="mt-1.5 flex flex-wrap gap-1.5" aria-label="Connectors">
            {c.connectors.map((code) => (
              <li key={code}>
                <Badge>{connectorLabel(code)}</Badge>
              </li>
            ))}
          </ul>
        </div>
      </div>
      <div className="flex flex-col items-start gap-1 sm:items-end">
        <StatusBadge status={c.live_status} />
        {c.compatibility ? (
          c.compatibility.compatible ? (
            <span className="inline-flex items-center gap-1 text-xs font-medium text-status-available">
              <CircleCheck className="size-3.5" aria-hidden="true" />
              Fits your car · <span className="tabular-nums">{formatKw(c.compatibility.effective_power_kw)}</span>
            </span>
          ) : (
            <span className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground">
              <CircleX className="size-3.5" aria-hidden="true" />
              {c.compatibility.reason ?? 'Doesn’t fit your car'}
            </span>
          )
        ) : null}
        {c.next_reservation_at && c.live_status === 'available' ? (
          <span className="inline-flex items-center gap-1 text-xs text-muted-foreground">
            <CalendarClock className="size-3.5" aria-hidden="true" />
            Next booking {formatDateTime(c.next_reservation_at, { weekday: 'short', hour: 'numeric', minute: '2-digit' })}
          </span>
        ) : null}
        {bookable && c.status === 'available' && c.compatibility?.compatible ? (
          <Button asChild size="sm" variant="cta" className="mt-1">
            <Link to={`/app/book/${c.id}`}>
              Book<span className="sr-only"> {c.label}</span>
            </Link>
          </Button>
        ) : null}
      </div>
    </li>
  );
}

function HoursTable({ s }: { s: StationDetail }) {
  const today = todayKey();
  if (is24x7(s.opening_hours)) {
    return <p className="font-medium text-status-available">Open 24 hours, every day</p>;
  }
  return (
    <table className="w-full text-sm">
      <caption className="sr-only">Opening hours (Sri Lanka time)</caption>
      <tbody>
        {DAYS.map(([key, name]) => (
          <tr key={key} className={cn(key === today ? 'font-semibold' : 'font-normal')}>
            <th scope="row" className={cn('py-1 pr-4 text-left', key === today ? 'font-semibold' : 'font-normal')}>
              {name}
              {key === today ? <span className="sr-only"> (today)</span> : null}
            </th>
            <td className="py-1 text-right tabular-nums">{formatDayHours(s.opening_hours[key])}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function DetailSkeleton() {
  return (
    <div className="container py-8" aria-busy="true" aria-label="Loading station">
      <Skeleton className="h-5 w-40" />
      <Skeleton className="mt-4 h-10 w-2/3" />
      <Skeleton className="mt-3 h-5 w-1/2" />
      <div className="mt-8 grid gap-6 lg:grid-cols-[1.6fr_1fr]">
        <Skeleton className="h-80" />
        <Skeleton className="h-80" />
      </div>
    </div>
  );
}

export function StationDetailView({ mode }: { mode: 'public' | 'app' }) {
  const { id } = useParams();
  const { status } = useAuth();
  const vehicleCtx = useOptionalActiveVehicle();
  const car = mode === 'app' ? (vehicleCtx?.active ?? null) : null;
  const toggleFav = useToggleFavorite();
  const { data: s, isLoading, isError, error, refetch, dataUpdatedAt } = useStation(id, car?.id);
  usePageMeta({
    noindex: mode === 'app',
    title: s ? `${s.name}, ${s.city}` : 'Charging station',
    description: s
      ? `${s.name} — ${s.chargers_total} EV chargers up to ${formatKw(s.max_power_kw)} at ${s.address}. Live availability and opening hours.`
      : undefined,
  });

  if (isLoading) return <DetailSkeleton />;
  if (isError || !s) {
    const notFound = (error as { status?: number } | null)?.status === 404;
    return (
      <div className="container py-16">
        {notFound ? (
          <div className="mx-auto max-w-md text-center">
            <h1 className="text-2xl">Station not found</h1>
            <p className="mt-2 text-muted-foreground">It may have been removed or the link is incorrect.</p>
            <Button asChild className="mt-6">
              <Link to={mode === 'app' ? '/app/find' : '/stations'}>Browse all stations</Link>
            </Button>
          </div>
        ) : (
          <ErrorState message={error?.message} onRetry={() => refetch()} />
        )}
      </div>
    );
  }

  const st = stationState(s);
  const bookHref = `/app/stations/${s.id}`;

  return (
    <article className="pb-16">
      <div className="border-b bg-card">
        <div className="container py-6 sm:py-8">
          <nav aria-label="Breadcrumb">
            <ol className="flex items-center gap-1 text-sm text-muted-foreground">
              <li>
                <Link to={mode === 'app' ? '/app/find' : '/stations'} className="inline-flex min-h-touch items-center gap-1 hover:text-primary">
                  <ArrowLeft className="size-4" aria-hidden="true" /> {mode === 'app' ? 'Find & Book' : 'Stations'}
                </Link>
              </li>
              <li aria-hidden="true">
                <ChevronRight className="size-4" />
              </li>
              <li>{s.city}</li>
            </ol>
          </nav>
          <div className="mt-2 flex flex-col gap-6 md:flex-row md:items-end md:justify-between">
            <div>
              <h1 className="text-3xl sm:text-4xl">{s.name}</h1>
              <p className="mt-2 text-muted-foreground">{s.address}</p>
              <div className="mt-3 flex flex-wrap items-center gap-3 text-sm">
                <StatusBadge status={st.status} label={st.label} />
                <span className={cn('font-medium', s.is_open_now ? 'text-status-available' : 'text-muted-foreground')}>
                  {s.is_open_now ? 'Open now' : 'Closed now'}
                </span>
                {s.review_count > 0 ? (
                  <span className="inline-flex items-center gap-1">
                    <Star className="size-4 fill-status-reserved text-status-reserved" aria-hidden="true" />
                    <span className="font-medium tabular-nums">{s.avg_rating.toFixed(1)}</span>
                    <span className="text-muted-foreground">({s.review_count} review{s.review_count === 1 ? '' : 's'})</span>
                  </span>
                ) : (
                  <span className="text-muted-foreground">No reviews yet</span>
                )}
              </div>
            </div>
            <div className="flex flex-col gap-2 sm:flex-row">
              {mode === 'app' ? (
                <Button
                  size="lg"
                  variant="outline"
                  aria-pressed={s.is_favorite}
                  disabled={toggleFav.isPending}
                  onClick={async () => {
                    try {
                      await toggleFav.mutateAsync({ id: s.id, favorite: !s.is_favorite });
                      toast.success(s.is_favorite ? 'Removed from favorites' : 'Saved to favorites');
                    } catch (e) {
                      toast.error(toApiError(e).message);
                    }
                  }}
                >
                  <Heart className={cn(s.is_favorite && 'fill-destructive text-destructive')} aria-hidden="true" />
                  {s.is_favorite ? 'Saved' : 'Save'}
                </Button>
              ) : status === 'authenticated' ? (
                <Button asChild size="lg" variant="cta">
                  <Link to={bookHref}>Book a charger</Link>
                </Button>
              ) : (
                <Button asChild size="lg" variant="cta">
                  <Link to={`/login?next=${encodeURIComponent(bookHref)}`}>Sign in to book</Link>
                </Button>
              )}
              <Button asChild size="lg" variant="outline">
                <a href={osmDirectionsUrl(s.lat, s.lng)} target="_blank" rel="noreferrer">
                  <Navigation aria-hidden="true" /> Directions
                  <span className="sr-only">(opens OpenStreetMap in a new tab)</span>
                </a>
              </Button>
            </div>
          </div>
        </div>
      </div>

      <div className="container mt-8 grid gap-6 lg:grid-cols-[1.6fr_1fr]">
        <div className="grid content-start gap-6">
          <Card>
            <CardHeader className="flex-row items-center justify-between space-y-0">
              <CardTitle>
                Chargers <span className="font-normal text-muted-foreground">({s.chargers_total})</span>
              </CardTitle>
              <span className="text-xs text-muted-foreground" aria-live="polite">
                Updated {formatDateTime(new Date(dataUpdatedAt).toISOString(), { hour: 'numeric', minute: '2-digit', second: '2-digit' })}
              </span>
            </CardHeader>
            <CardContent>
              {mode === 'app' ? (
                <div className="mb-4 flex flex-wrap items-end gap-3">
                  <VehicleSelect className="w-full sm:w-72" />
                  {car ? (
                    <p className="text-sm text-muted-foreground" aria-live="polite">
                      <span className="font-medium text-foreground tabular-nums">{s.chargers_compatible ?? 0}</span> of {s.chargers_total} chargers fit
                    </p>
                  ) : null}
                </div>
              ) : null}
              <ul className="divide-y border-t">
                {s.chargers.map((c) => (
                  <ChargerRow key={c.id} c={c} bookable={mode === 'app'} />
                ))}
              </ul>
              {mode === 'public' && status !== 'authenticated' ? (
                <p className="mt-4 flex items-start gap-2 rounded-md bg-muted p-3 text-sm text-muted-foreground">
                  <Car className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
                  <span>
                    <Link to="/register" className="font-medium text-primary underline-offset-2 hover:underline">
                      Add your car
                    </Link>{' '}
                    to see which chargers fit it and how fast it will charge.
                  </span>
                </p>
              ) : null}
            </CardContent>
          </Card>

          {s.description ? (
            <Card>
              <CardHeader>
                <CardTitle>About this station</CardTitle>
              </CardHeader>
              <CardContent>
                <p className="text-muted-foreground">{s.description}</p>
              </CardContent>
            </Card>
          ) : null}

          {s.amenities.length ? (
            <Card>
              <CardHeader>
                <CardTitle>Amenities</CardTitle>
              </CardHeader>
              <CardContent>
                <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3">
                  {s.amenities.map((a) => {
                    const Icon = AMENITY_ICONS[a] ?? Store;
                    return (
                      <li key={a} className="flex items-center gap-2 text-sm">
                        <Icon className="size-4 text-primary" aria-hidden="true" />
                        {AMENITY_LABELS[a] ?? a}
                      </li>
                    );
                  })}
                </ul>
              </CardContent>
            </Card>
          ) : null}

          <StationReviews stationId={s.id} avg={s.avg_rating} count={s.review_count} canWrite={mode === 'app'} />
        </div>

        <div className="grid content-start gap-6">
          <Card className="overflow-hidden">
            <div className="h-64">
              <Suspense fallback={<Skeleton className="h-full rounded-none" />}>
                <StationMap stations={[s]} preview selectedId={s.id} className="h-full w-full" />
              </Suspense>
            </div>
            <CardContent className="pt-4 sm:pt-4">
              <p className="text-sm text-muted-foreground">{s.address}</p>
              {s.phone ? (
                <a href={`tel:${s.phone}`} className="mt-2 inline-flex min-h-touch items-center gap-2 text-sm font-medium text-primary hover:underline">
                  <Phone className="size-4" aria-hidden="true" /> {s.phone}
                </a>
              ) : null}
            </CardContent>
          </Card>
          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2">
                <Clock className="size-5 text-primary" aria-hidden="true" /> Opening hours
              </CardTitle>
            </CardHeader>
            <CardContent>
              <HoursTable s={s} />
              <p className="mt-3 text-xs text-muted-foreground">Times shown in Sri Lanka time (UTC+5:30).</p>
            </CardContent>
          </Card>
        </div>
      </div>
    </article>
  );
}
