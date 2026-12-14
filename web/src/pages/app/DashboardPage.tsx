import { Badge, Button, Card, CardContent, CardHeader, CardTitle, Skeleton } from '@chargespot/ui';
import { ArrowRight, CalendarClock, Car, Heart, LocateFixed, MapPinned, Plus } from 'lucide-react';
import { useState } from 'react';
import { Link } from 'react-router-dom';
import { toast } from 'sonner';
import { useActiveVehicle } from '@/app/ActiveVehicle';
import { useAuth } from '@/auth/AuthProvider';
import { EmptyState } from '@/components/common/States';
import { StationCard } from '@/components/stations/StationCard';
import { SpecGrid } from '@/components/vehicles/SpecGrid';
import { vehicleName, vehicleSubtitle } from '@/components/vehicles/vehicle';
import { BookingStatusBadge } from '@/components/bookings/BookingStatusBadge';
import { TZ, formatClockRange } from '@/lib/format';
import { useReservations, useStations } from '@/lib/queries';
import { usePageMeta } from '@/lib/seo';

function greeting() {
  const h = Number(new Intl.DateTimeFormat('en-GB', { timeZone: TZ, hour: 'numeric', hourCycle: 'h23' }).format(new Date()));
  return h < 12 ? 'Good morning' : h < 17 ? 'Good afternoon' : 'Good evening';
}

function NearbyStations() {
  const { active } = useActiveVehicle();
  const [loc, setLoc] = useState<[number, number] | null>(null);
  const [locating, setLocating] = useState(false);
  const { data, isLoading } = useStations({
    available: true,
    ...(active ? { vehicle_id: active.id } : {}),
    ...(loc ? { lat: loc[0], lng: loc[1], radius_km: 50 } : {}),
  });
  const stations = (data?.data ?? []).slice(0, 4);

  const locate = () => {
    if (!navigator.geolocation) return toast.error('Your browser can’t share its location.');
    setLocating(true);
    navigator.geolocation.getCurrentPosition(
      (p) => {
        setLocating(false);
        setLoc([p.coords.latitude, p.coords.longitude]);
      },
      () => {
        setLocating(false);
        toast.error('Couldn’t get your location.');
      },
      { timeout: 10_000, maximumAge: 60_000 },
    );
  };

  return (
    <section aria-labelledby="nearby-title">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <h2 id="nearby-title" className="text-lg font-semibold">
          {loc ? 'Available near you' : 'Available now'}
          {active ? <span className="font-normal text-muted-foreground"> · fits your {active.variant.model_name}</span> : null}
        </h2>
        <div className="flex gap-2">
          {!loc ? (
            <Button variant="ghost" size="sm" onClick={locate} disabled={locating}>
              <LocateFixed aria-hidden="true" /> {locating ? 'Locating…' : 'Near me'}
            </Button>
          ) : null}
          <Button asChild variant="ghost" size="sm">
            <Link to="/app/find">
              See all <ArrowRight aria-hidden="true" />
            </Link>
          </Button>
        </div>
      </div>
      {isLoading ? (
        <div className="grid gap-3 md:grid-cols-2" aria-hidden="true">
          {[0, 1, 2, 3].map((i) => (
            <Skeleton key={i} className="h-36" />
          ))}
        </div>
      ) : stations.length === 0 ? (
        <EmptyState icon={MapPinned} title="No free compatible chargers right now" action={<Button asChild variant="outline"><Link to="/app/find">Open the map</Link></Button>}>
          Try the map to see when chargers free up, or widen your search.
        </EmptyState>
      ) : (
        <ul className="grid gap-3 md:grid-cols-2">
          {stations.map((s) => (
            <StationCard key={s.id} station={s} href={`/app/stations/${s.id}`} />
          ))}
        </ul>
      )}
    </section>
  );
}

function NextBooking() {
  const { data, isLoading } = useReservations('upcoming', 1);
  const next = data?.pages[0]?.data[0];
  const more = (data?.pages[0]?.total_items ?? 0) - 1;
  if (isLoading) return <Skeleton className="h-36" />;
  if (!next) {
    return (
      <div className="flex flex-col items-start gap-3 rounded-lg border border-dashed p-5">
        <p className="font-medium">No upcoming bookings</p>
        <p className="text-sm text-muted-foreground">Find a compatible charger and reserve a slot sized to the charge you need.</p>
        <Button asChild variant="outline">
          <Link to="/app/find">Find a charger</Link>
        </Button>
      </div>
    );
  }
  return (
    <div className="grid gap-3">
      <Link to={`/app/bookings/${next.id}`} className="group block rounded-lg border p-4 transition-colors duration-fast hover:border-primary/50">
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0">
            <p className="text-sm font-medium text-primary">
              {new Intl.DateTimeFormat('en-GB', { timeZone: TZ, weekday: 'long', day: 'numeric', month: 'long' }).format(new Date(next.start_time))}
            </p>
            <p className="text-lg font-semibold tabular-nums">{formatClockRange(next.start_time, next.end_time)}</p>
            <p className="truncate">{next.station.name}</p>
            <p className="text-sm text-muted-foreground">
              {next.charger.label} · {next.connector.name} · {next.vehicle.name}
            </p>
          </div>
          <BookingStatusBadge status={next.status} />
        </div>
        {next.status === 'checked_in' ? (
          <p className="mt-3 text-sm font-medium text-status-charging">Your car is charging. Tap to follow it live.</p>
        ) : next.pin ? (
          <p className="mt-3 text-sm text-muted-foreground">
            Check-in PIN <span className="font-mono text-base font-semibold tracking-widest text-foreground">{next.pin}</span>
          </p>
        ) : null}
      </Link>
      {more > 0 ? (
        <p className="text-sm text-muted-foreground">
          +{more} more upcoming booking{more === 1 ? '' : 's'}
        </p>
      ) : null}
    </div>
  );
}

export function DashboardPage() {
  usePageMeta({ title: 'Dashboard', noindex: true });
  const { user } = useAuth();
  const { active, vehicles, isLoading } = useActiveVehicle();

  return (
    <div className="mx-auto grid max-w-6xl gap-8 px-4 py-6 sm:px-6 lg:px-8 lg:py-10">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="text-sm text-muted-foreground">
            {new Intl.DateTimeFormat('en-LK', { timeZone: TZ, weekday: 'long', day: 'numeric', month: 'long' }).format(new Date())}
          </p>
          <h1 className="text-2xl sm:text-3xl">
            {greeting()}, {user?.full_name.split(' ')[0]}
          </h1>
        </div>
        <Button asChild size="lg" variant="cta">
          <Link to="/app/find">
            <MapPinned aria-hidden="true" /> Book a charger
          </Link>
        </Button>
      </header>

      <div className="grid gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader className="flex-row items-center justify-between space-y-0">
            <CardTitle className="flex items-center gap-2">
              <CalendarClock className="size-5 text-primary" aria-hidden="true" /> Next booking
            </CardTitle>
            <Button asChild variant="ghost" size="sm">
              <Link to="/app/bookings">All bookings</Link>
            </Button>
          </CardHeader>
          <CardContent>
            <NextBooking />
          </CardContent>
        </Card>

        {/* Active car */}
        <Card>
          <CardHeader className="flex-row items-center justify-between space-y-0">
            <CardTitle className="flex items-center gap-2">
              <Car className="size-5 text-primary" aria-hidden="true" /> {vehicles.length > 1 ? 'Selected car' : 'Your car'}
            </CardTitle>
            {vehicles.length ? (
              <Button asChild variant="ghost" size="sm">
                <Link to="/app/vehicles">Manage</Link>
              </Button>
            ) : null}
          </CardHeader>
          <CardContent>
            {isLoading ? (
              <Skeleton className="h-36" />
            ) : active ? (
              <div>
                <div className="flex flex-wrap items-center gap-2">
                  <p className="text-lg font-semibold">{vehicleName(active)}</p>
                  {active.is_default ? <Badge>Default</Badge> : null}
                  {active.plate_no ? <Badge className="font-mono">{active.plate_no}</Badge> : null}
                </div>
                <p className="text-sm text-muted-foreground">{vehicleSubtitle(active)}</p>
                <SpecGrid v={active.variant} className="mt-4" />
              </div>
            ) : (
              <div className="flex flex-col items-start gap-3 rounded-lg border border-dashed border-primary/50 bg-secondary/50 p-5">
                <p className="font-medium">Add your car to get started</p>
                <p className="text-sm text-muted-foreground">
                  Pick your brand, model and variant — we’ll fill in battery size, charging limits and plugs, and only show chargers that fit.
                </p>
                <Button asChild>
                  <Link to="/app/vehicles/new">
                    <Plus aria-hidden="true" /> Add a car
                  </Link>
                </Button>
              </div>
            )}
          </CardContent>
        </Card>
      </div>

      <NearbyStations />

      <section aria-labelledby="shortcuts-title" className="grid gap-3 sm:grid-cols-2">
        <h2 id="shortcuts-title" className="sr-only">
          Shortcuts
        </h2>
        <Link to="/app/favorites" className="group">
          <Card className="flex items-center gap-4 p-5 transition-colors duration-fast group-hover:border-primary/50">
            <Heart className="size-6 text-destructive" aria-hidden="true" />
            <div>
              <p className="font-semibold">Favorite stations</p>
              <p className="text-sm text-muted-foreground">Your saved places, with live availability.</p>
            </div>
            <ArrowRight className="ml-auto size-5 text-muted-foreground" aria-hidden="true" />
          </Card>
        </Link>
        <Link to="/app/vehicles" className="group">
          <Card className="flex items-center gap-4 p-5 transition-colors duration-fast group-hover:border-primary/50">
            <Car className="size-6 text-primary" aria-hidden="true" />
            <div>
              <p className="font-semibold">My vehicles</p>
              <p className="text-sm text-muted-foreground">Add cars, set a default, edit plates.</p>
            </div>
            <ArrowRight className="ml-auto size-5 text-muted-foreground" aria-hidden="true" />
          </Card>
        </Link>
      </section>
    </div>
  );
}
