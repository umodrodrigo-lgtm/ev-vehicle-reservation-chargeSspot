import {
  Button,
  CHARGER_STATUS,
  Label,
  NativeSelect,
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
  SheetTrigger,
  Skeleton,
  Switch,
  cn,
} from '@chargespot/ui';
import { Info, List, LocateFixed, Loader2, Map as MapIcon, SlidersHorizontal } from 'lucide-react';
import { lazy, Suspense, useEffect, useId, useMemo, useRef, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { toast } from 'sonner';
import { useOptionalActiveVehicle } from '@/app/ActiveVehicle';
import { useAuth } from '@/auth/AuthProvider';
import { PlaceSearch } from '@/components/map/PlaceSearch';
import { VehicleSelect } from '@/components/vehicles/VehicleSelect';
import { EmptyState, ErrorState } from '@/components/common/States';
import { StationCard } from './StationCard';
import { LEGEND } from './status';
import { CONNECTOR_INFO } from '@/lib/format';
import { useMediaQuery } from '@/lib/hooks';
import { useCities, useStations, type StationFilters } from '@/lib/queries';

const StationMap = lazy(() => import('@/components/map/StationMap'));

const FILTER_KEYS = ['city', 'connector', 'current', 'min_kw', 'open', 'avail', 'r', 'all'] as const;

/** Reads filters from the URL so searches are shareable and survive reloads. */
function useFilterParams() {
  const [params, setParams] = useSearchParams();
  const lat = params.get('lat');
  const lng = params.get('lng');
  const location = lat && lng && !Number.isNaN(+lat) && !Number.isNaN(+lng) ? ([+lat, +lng] as [number, number]) : null;
  const filters: StationFilters = {
    city: params.get('city') ?? '',
    connector: params.get('connector') ?? '',
    current: (params.get('current') as StationFilters['current']) ?? '',
    min_power_kw: params.get('min_kw') ?? '',
    open_now: params.get('open') === '1',
    available: params.get('avail') === '1',
    ...(location ? { lat: location[0], lng: location[1], radius_km: Number(params.get('r') ?? 25) } : {}),
  };
  const set = (patch: Record<string, string | null>) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        for (const [k, v] of Object.entries(patch)) {
          if (v === null || v === '') next.delete(k);
          else next.set(k, v);
        }
        return next;
      },
      { replace: true },
    );
  const activeCount = FILTER_KEYS.filter((k) => params.get(k)).length;
  return { params, filters, location, place: params.get('place'), set, activeCount };
}

function Filters({ f, carConnectors, carName }: { f: ReturnType<typeof useFilterParams>; carConnectors?: string[]; carName?: string }) {
  const cities = useCities();
  const id = useId();
  const { filters } = f;
  const compatOnly = !!carConnectors && f.params.get('all') !== '1';
  const connectorOptions = Object.entries(CONNECTOR_INFO).filter(([code]) => !compatOnly || carConnectors!.includes(code));
  return (
    <div className="grid gap-4">
      {carConnectors ? (
        <div className="flex items-start justify-between gap-3 rounded-md border bg-secondary/60 p-3">
          <div>
            <Label htmlFor={`${id}-compat`}>Only chargers that fit my car</Label>
            <p className="mt-1 text-xs text-muted-foreground">
              Matches {carName ?? 'your car'}’s connectors and AC/DC support.
            </p>
          </div>
          <Switch id={`${id}-compat`} checked={compatOnly} onCheckedChange={(v) => f.set({ all: v ? null : '1', connector: null })} />
        </div>
      ) : null}
      <div className="grid gap-2">
        <Label htmlFor={`${id}-city`}>City</Label>
        <NativeSelect id={`${id}-city`} value={filters.city} onChange={(e) => f.set({ city: e.target.value })}>
          <option value="">All cities</option>
          {cities.data?.map((c) => (
            <option key={c.city} value={c.city}>
              {c.city} ({c.station_count})
            </option>
          ))}
        </NativeSelect>
      </div>
      <div className="grid gap-2">
        <Label htmlFor={`${id}-connector`}>Connector</Label>
        <NativeSelect id={`${id}-connector`} value={filters.connector} onChange={(e) => f.set({ connector: e.target.value })}>
          <option value="">{compatOnly ? 'Any of my car’s connectors' : 'Any connector'}</option>
          {connectorOptions.map(([code, c]) => (
            <option key={code} value={code}>
              {c.label} ({c.current})
            </option>
          ))}
        </NativeSelect>
      </div>
      <fieldset className="grid gap-2">
        <legend className="mb-2 text-sm font-medium">Charging type</legend>
        <div className="grid grid-cols-3 rounded-md border bg-card p-0.5" role="radiogroup" aria-label="Charging type">
          {[
            ['', 'Any'],
            ['AC', 'AC'],
            ['DC', 'DC fast'],
          ].map(([v, label]) => (
            <button
              key={v}
              type="button"
              role="radio"
              aria-checked={filters.current === v}
              onClick={() => f.set({ current: v })}
              className={cn(
                'min-h-10 cursor-pointer rounded-sm text-sm font-medium transition-colors duration-fast',
                filters.current === v ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-accent hover:text-foreground',
              )}
            >
              {label}
            </button>
          ))}
        </div>
      </fieldset>
      <div className="grid gap-2">
        <Label htmlFor={`${id}-power`}>Minimum power</Label>
        <NativeSelect id={`${id}-power`} value={filters.min_power_kw} onChange={(e) => f.set({ min_kw: e.target.value })}>
          <option value="">Any power</option>
          <option value="7">7 kW+</option>
          <option value="22">22 kW+</option>
          <option value="50">50 kW+ (rapid)</option>
          <option value="100">100 kW+ (ultra-rapid)</option>
        </NativeSelect>
      </div>
      {f.location ? (
        <div className="grid gap-2">
          <Label htmlFor={`${id}-radius`}>Distance</Label>
          <NativeSelect id={`${id}-radius`} value={String(filters.radius_km ?? 25)} onChange={(e) => f.set({ r: e.target.value })}>
            {[5, 10, 25, 50, 100].map((r) => (
              <option key={r} value={r}>
                Within {r} km
              </option>
            ))}
          </NativeSelect>
        </div>
      ) : null}
      <div className="flex items-center justify-between gap-3">
        <Label htmlFor={`${id}-open`}>Open now</Label>
        <Switch id={`${id}-open`} checked={filters.open_now} onCheckedChange={(v) => f.set({ open: v ? '1' : null })} />
      </div>
      <div className="flex items-center justify-between gap-3">
        <Label htmlFor={`${id}-avail`}>Charger free now</Label>
        <Switch id={`${id}-avail`} checked={filters.available} onCheckedChange={(v) => f.set({ avail: v ? '1' : null })} />
      </div>
      {f.activeCount > 0 ? (
        <Button variant="ghost" onClick={() => f.set(Object.fromEntries(FILTER_KEYS.map((k) => [k, null])))}>
          Reset filters
        </Button>
      ) : null}
    </div>
  );
}

function Legend({ className }: { className?: string }) {
  return (
    <ul className={cn('flex flex-wrap gap-x-4 gap-y-1 text-xs', className)} aria-label="Map legend">
      {LEGEND.map((l) => (
        <li key={l.status} className="inline-flex items-center gap-1.5">
          <span className={`size-2.5 rounded-full ${CHARGER_STATUS[l.status].fillClass}`} aria-hidden="true" />
          {l.label}
        </li>
      ))}
      <li className="text-muted-foreground">Pin number = free chargers</li>
    </ul>
  );
}

export interface StationFinderProps {
  /** `public`: read-only website map. `app`: signed-in Find & Book with car compatibility. */
  mode: 'public' | 'app';
  className?: string;
}

export function StationFinder({ mode, className }: StationFinderProps) {
  const f = useFilterParams();
  const { status } = useAuth();
  const vehicleCtx = useOptionalActiveVehicle();
  const car = mode === 'app' ? (vehicleCtx?.active ?? null) : null;
  const compatOnly = !!car && f.params.get('all') !== '1';
  const stationHref = (id: string) => (mode === 'app' ? `/app/stations/${id}` : `/stations/${id}`);
  const isDesktop = useMediaQuery('(min-width: 1024px)');
  const [view, setView] = useState<'map' | 'list'>('map');
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [locating, setLocating] = useState(false);
  const cardRefs = useRef(new Map<string, HTMLLIElement>());

  const filters = useMemo(
    () => ({ ...f.filters, ...(compatOnly ? { vehicle_id: car!.id } : {}) }),
    [f.params.toString(), compatOnly, car?.id], // eslint-disable-line react-hooks/exhaustive-deps
  );
  const { data, isLoading, isError, error, refetch, isFetching } = useStations(filters);
  const stations = data?.data ?? [];

  useEffect(() => {
    if (selectedId) cardRefs.current.get(selectedId)?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
  }, [selectedId]);

  const locate = () => {
    if (!navigator.geolocation) {
      toast.error('Your browser can’t share its location. Search for a place instead.');
      return;
    }
    setLocating(true);
    navigator.geolocation.getCurrentPosition(
      (pos) => {
        setLocating(false);
        f.set({ lat: pos.coords.latitude.toFixed(5), lng: pos.coords.longitude.toFixed(5), place: 'Your location' });
      },
      (err) => {
        setLocating(false);
        toast.error(err.code === err.PERMISSION_DENIED ? 'Location access was blocked. Search for a place instead.' : 'Couldn’t get your location.');
      },
      { enableHighAccuracy: false, timeout: 10_000, maximumAge: 60_000 },
    );
  };

  const showList = isDesktop || view === 'list';
  const showMap = isDesktop || view === 'map';

  return (
    <div className={cn('flex flex-col', className)}>
      <h1 className="sr-only">{mode === 'app' ? 'Find and book a charger' : 'Find EV charging stations'}</h1>

      {/* Toolbar */}
      <div className="border-b bg-card">
        <div className="flex flex-wrap items-center gap-2 px-4 py-3 lg:px-6">
          {mode === 'app' ? <VehicleSelect compact className="w-full sm:w-56" /> : null}
          <PlaceSearch
            className="min-w-0 flex-1 basis-64 lg:max-w-md"
            onPick={(p) => f.set({ lat: p.lat.toFixed(5), lng: p.lng.toFixed(5), place: p.label })}
            onClear={() => f.set({ lat: null, lng: null, place: null, r: null })}
          />
          <Button variant="outline" onClick={locate} disabled={locating} aria-label="Use my location">
            {locating ? <Loader2 className="animate-spin" aria-hidden="true" /> : <LocateFixed aria-hidden="true" />}
            <span className="hidden sm:inline">Near me</span>
          </Button>
          <Sheet>
            <SheetTrigger asChild>
              <Button variant="outline" className="lg:hidden">
                <SlidersHorizontal aria-hidden="true" />
                Filters{f.activeCount ? ` (${f.activeCount})` : ''}
              </Button>
            </SheetTrigger>
            <SheetContent side="right">
              <SheetTitle className="text-lg font-semibold">Filters</SheetTitle>
              <SheetDescription className="text-sm text-muted-foreground">Results update as you change filters.</SheetDescription>
              <Filters f={f} carConnectors={car?.variant.connectors} carName={car ? car.variant.model_name : undefined} />
            </SheetContent>
          </Sheet>
          <div className="ml-auto flex rounded-md border bg-background p-0.5 lg:hidden" role="group" aria-label="Results view">
            {(
              [
                ['map', 'Map', MapIcon],
                ['list', 'List', List],
              ] as const
            ).map(([v, label, Icon]) => (
              <button
                key={v}
                type="button"
                aria-pressed={view === v}
                onClick={() => setView(v)}
                className={cn(
                  'inline-flex min-h-10 cursor-pointer items-center gap-1.5 rounded-sm px-3 text-sm font-medium transition-colors duration-fast',
                  view === v ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:text-foreground',
                )}
              >
                <Icon className="size-4" aria-hidden="true" />
                {label}
              </button>
            ))}
          </div>
        </div>
      </div>

      <div className="flex min-h-0 flex-1">
        {/* Desktop filter rail */}
        <aside aria-label="Filters" className="hidden w-64 shrink-0 overflow-y-auto border-r bg-card p-5 xl:block">
          <h2 className="mb-4 text-base font-semibold">Filters</h2>
          <Filters f={f} carConnectors={car?.variant.connectors} carName={car ? car.variant.model_name : undefined} />
        </aside>

        {/* Results list */}
        {showList ? (
          <section aria-labelledby="results-heading" className="flex min-h-0 w-full flex-col border-r lg:w-[26rem] lg:shrink-0">
            <div className="flex items-center justify-between gap-2 px-4 pb-2 pt-4">
              <h2 id="results-heading" className="text-base font-semibold" aria-live="polite">
                {isLoading ? 'Loading stations…' : `${data?.total_items ?? 0} station${data?.total_items === 1 ? '' : 's'}`}
                {f.place && !isLoading ? <span className="font-normal text-muted-foreground"> near {f.place.split(',')[0]}</span> : null}
              </h2>
              {isFetching && !isLoading ? <Loader2 className="size-4 animate-spin text-muted-foreground" aria-label="Updating" /> : null}
            </div>
            <div className="hidden px-4 pb-3 lg:block xl:hidden">
              <Sheet>
                <SheetTrigger asChild>
                  <Button variant="outline" size="sm">
                    <SlidersHorizontal aria-hidden="true" />
                    Filters{f.activeCount ? ` (${f.activeCount})` : ''}
                  </Button>
                </SheetTrigger>
                <SheetContent side="left">
                  <SheetTitle className="text-lg font-semibold">Filters</SheetTitle>
                  <SheetDescription className="text-sm text-muted-foreground">Results update as you change filters.</SheetDescription>
                  <Filters f={f} carConnectors={car?.variant.connectors} carName={car ? car.variant.model_name : undefined} />
                </SheetContent>
              </Sheet>
            </div>
            <div className="min-h-0 flex-1 overflow-y-auto px-4 pb-6">
              {mode === 'app' && vehicleCtx && !vehicleCtx.isLoading && !car ? (
                <div className="mb-3 flex gap-3 rounded-lg border border-primary/30 bg-secondary p-3 text-sm text-secondary-foreground">
                  <Info className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
                  <p>
                    <Link to="/app/vehicles/new" className="font-semibold underline underline-offset-2">
                      Add your car
                    </Link>{' '}
                    to see only the chargers that fit it and how fast it will charge.
                  </p>
                </div>
              ) : null}
              {mode === 'public' && status === 'anonymous' ? (
                <div className="mb-3 flex gap-3 rounded-lg border border-primary/30 bg-secondary p-3 text-sm text-secondary-foreground">
                  <Info className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
                  <p>
                    <Link to="/login?next=%2Fapp" className="font-semibold underline underline-offset-2">
                      Sign in
                    </Link>{' '}
                    to filter by your car’s connectors and reserve a charging slot.
                  </p>
                </div>
              ) : null}
              {isError ? (
                <ErrorState message={error?.message} onRetry={() => refetch()} />
              ) : isLoading ? (
                <ul className="grid gap-3" aria-hidden="true">
                  {Array.from({ length: 5 }, (_, i) => (
                    <li key={i}>
                      <Skeleton className="h-36 w-full" />
                    </li>
                  ))}
                </ul>
              ) : stations.length === 0 ? (
                <EmptyState
                  title="No stations match"
                  action={
                    <div className="flex flex-wrap justify-center gap-2">
                      {compatOnly ? (
                        <Button variant="outline" onClick={() => f.set({ all: '1' })}>
                          Show all stations
                        </Button>
                      ) : null}
                      {f.location && (filters.radius_km ?? 25) < 100 ? (
                        <Button variant="outline" onClick={() => f.set({ r: '100' })}>
                          Search within 100 km
                        </Button>
                      ) : null}
                      <Button
                        variant="ghost"
                        onClick={() => f.set({ ...Object.fromEntries(FILTER_KEYS.map((k) => [k, null])), lat: null, lng: null, place: null })}
                      >
                        Clear search
                      </Button>
                    </div>
                  }
                >
                  Try a wider distance, a different connector or turn off “Open now” / “Charger free now”.
                </EmptyState>
              ) : (
                <ul className="grid gap-3">
                  {stations.map((s) => (
                    <StationCard
                      key={s.id}
                      ref={(el) => {
                        if (el) cardRefs.current.set(s.id, el);
                        else cardRefs.current.delete(s.id);
                      }}
                      station={s}
                      href={stationHref(s.id)}
                      selected={s.id === selectedId}
                      onSelect={() => setSelectedId(s.id)}
                    />
                  ))}
                </ul>
              )}
            </div>
          </section>
        ) : null}

        {/* Map */}
        {showMap ? (
          <section aria-label="Map of stations" className="relative min-h-0 flex-1">
            <Suspense fallback={<Skeleton className="h-full w-full rounded-none" />}>
              <StationMap
                stations={stations}
                selectedId={selectedId}
                onSelect={setSelectedId}
                userLocation={f.location}
                detailsHref={(s) => stationHref(s.id)}
                className="h-full w-full"
              />
            </Suspense>
            <div className="pointer-events-none absolute bottom-6 left-3 z-map-controls rounded-md border bg-card/95 px-3 py-2 shadow-md">
              <Legend />
            </div>
          </section>
        ) : null}
      </div>
    </div>
  );
}
