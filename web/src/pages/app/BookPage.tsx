import { Badge, Button, Card, CardContent, CardHeader, CardTitle, NativeSelect, Skeleton, cn } from '@chargespot/ui';
import { AlertTriangle, ArrowLeft, BatteryCharging, CalendarDays, Car, Clock, Loader2, Plug, PlugZap, Zap } from 'lucide-react';
import { useEffect, useId, useMemo, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { toast } from 'sonner';
import { useActiveVehicle } from '@/app/ActiveVehicle';
import { useAuth } from '@/auth/AuthProvider';
import { EmptyState, ErrorState } from '@/components/common/States';
import { FormAlert } from '@/components/common/FormAlert';
import { VehicleSelect } from '@/components/vehicles/VehicleSelect';
import { toApiError } from '@/lib/api';
import {
  TZ,
  addDaysKey,
  connectorLabel,
  formatClock,
  formatClockRange,
  formatDateTime,
  formatDuration,
  formatKw,
  localDateKey,
  localHour,
} from '@/lib/format';
import { useDebouncedValue } from '@/lib/hooks';
import { useAvailability, useBookingMutations, useBookingRules, useCharger, useQuote } from '@/lib/queries';
import { usePageMeta } from '@/lib/seo';
import type { Slot } from '@/lib/types';

const REASON: Record<string, string> = {
  booked: 'already booked',
  maintenance: 'planned maintenance',
  closes: 'station closes before the end',
};

function Step({ n, title, children, id }: { n: number; title: string; children: React.ReactNode; id: string }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle id={id} className="flex items-center gap-3">
          <span className="grid size-7 place-items-center rounded-full bg-primary text-sm font-semibold text-primary-foreground" aria-hidden="true">
            {n}
          </span>
          {title}
        </CardTitle>
      </CardHeader>
      <CardContent>{children}</CardContent>
    </Card>
  );
}

function SocSlider({ label, value, min, max, onChange, hint }: { label: string; value: number; min: number; max: number; onChange: (v: number) => void; hint?: string }) {
  const id = useId();
  return (
    <div className="grid gap-2">
      <div className="flex items-baseline justify-between">
        <label htmlFor={id} className="text-sm font-medium">
          {label}
        </label>
        <output htmlFor={id} className="text-lg font-semibold tabular-nums">
          {value}%
        </output>
      </div>
      <input
        id={id}
        type="range"
        min={min}
        max={max}
        step={1}
        value={value}
        onChange={(e) => onChange(Number(e.target.value))}
        aria-valuetext={`${value} percent`}
        aria-describedby={hint ? `${id}-hint` : undefined}
        className="h-11 w-full cursor-pointer accent-primary"
      />
      {hint ? (
        <p id={`${id}-hint`} className="text-xs text-muted-foreground">
          {hint}
        </p>
      ) : null}
    </div>
  );
}

const PERIODS: { label: string; from: number; to: number }[] = [
  { label: 'Night', from: 0, to: 6 },
  { label: 'Morning', from: 6, to: 12 },
  { label: 'Afternoon', from: 12, to: 17 },
  { label: 'Evening', from: 17, to: 24 },
];

function SlotGrid({ slots, selected, onSelect }: { slots: Slot[]; selected: string | null; onSelect: (iso: string) => void }) {
  const visible = slots.filter((s) => s.reason !== 'past' && s.reason !== 'too_far');
  if (!visible.length) {
    return (
      <p className="rounded-md bg-muted p-4 text-sm text-muted-foreground">
        {slots.length ? 'No more start times on this day. Try another day.' : 'The station is closed on this day.'}
      </p>
    );
  }
  const free = visible.filter((s) => s.available).length;
  return (
    <div className="grid gap-5">
      <p className="text-sm text-muted-foreground" aria-live="polite">
        <span className="font-medium text-foreground tabular-nums">{free}</span> free start time{free === 1 ? '' : 's'}
      </p>
      {PERIODS.map((p) => {
        const items = visible.filter((s) => {
          const h = localHour(s.start);
          return h >= p.from && h < p.to;
        });
        if (!items.length) return null;
        return (
          <fieldset key={p.label}>
            <legend className="mb-2 text-sm font-semibold">{p.label}</legend>
            <ul className="grid grid-cols-3 gap-2 sm:grid-cols-4 xl:grid-cols-6">
              {items.map((s) => {
                const on = selected === s.start;
                return (
                  <li key={s.start}>
                    <button
                      type="button"
                      disabled={!s.available}
                      aria-pressed={on}
                      onClick={() => onSelect(s.start)}
                      className={cn(
                        'flex h-11 w-full items-center justify-center rounded-md border text-sm font-medium tabular-nums transition-colors duration-fast',
                        'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2',
                        on
                          ? 'border-primary bg-primary text-primary-foreground'
                          : s.available
                            ? 'cursor-pointer bg-card hover:border-primary hover:bg-secondary'
                            : 'cursor-not-allowed bg-muted text-muted-foreground line-through decoration-1',
                      )}
                    >
                      {formatClock(s.start)}
                      {!s.available && s.reason ? <span className="sr-only"> ({REASON[s.reason] ?? 'unavailable'})</span> : null}
                    </button>
                  </li>
                );
              })}
            </ul>
          </fieldset>
        );
      })}
      <p className="text-xs text-muted-foreground">Crossed-out times are booked or don’t fit before closing. Times are Sri Lanka time.</p>
    </div>
  );
}

function DayPicker({ value, onChange, days }: { value: string; onChange: (d: string) => void; days: string[] }) {
  const today = localDateKey(new Date());
  return (
    <div role="group" aria-label="Day" className="-mx-1 flex gap-2 overflow-x-auto px-1 pb-2">
      {days.map((d) => {
        const date = new Date(`${d}T12:00:00+05:30`);
        const label = d === today ? 'Today' : d === addDaysKey(today, 1) ? 'Tomorrow' : new Intl.DateTimeFormat('en-GB', { timeZone: TZ, weekday: 'short' }).format(date);
        const on = d === value;
        return (
          <button
            key={d}
            type="button"
            aria-pressed={on}
            onClick={() => onChange(d)}
            aria-label={new Intl.DateTimeFormat('en-GB', { timeZone: TZ, weekday: 'long', day: 'numeric', month: 'long' }).format(date)}
            className={cn(
              'flex min-h-touch min-w-[4.5rem] shrink-0 cursor-pointer flex-col items-center justify-center rounded-lg border px-3 py-2 text-sm transition-colors duration-fast',
              'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2',
              on ? 'border-primary bg-primary text-primary-foreground' : 'bg-card hover:border-primary hover:bg-secondary',
            )}
          >
            <span className="font-medium">{label}</span>
            <span className={cn('text-xs tabular-nums', on ? 'text-primary-foreground/90' : 'text-muted-foreground')}>
              {new Intl.DateTimeFormat('en-GB', { timeZone: TZ, day: 'numeric', month: 'short' }).format(date)}
            </span>
          </button>
        );
      })}
    </div>
  );
}

export function BookPage() {
  usePageMeta({ title: 'Book a charger', noindex: true });
  const { chargerId } = useParams();
  const navigate = useNavigate();
  const { user } = useAuth();
  const { active, vehicles, isLoading: carsLoading } = useActiveVehicle();
  const rulesQ = useBookingRules();
  const chargerQ = useCharger(chargerId, active?.id);
  const { hold } = useBookingMutations();

  const [startSoc, setStartSoc] = useState(20);
  const [targetSoc, setTargetSoc] = useState(80);
  const [connector, setConnector] = useState('');
  const [duration, setDuration] = useState<number | null>(null); // null = follow the suggestion
  const [date, setDate] = useState(() => localDateKey(new Date()));
  const [slot, setSlot] = useState<string | null>(null);

  const soc = useDebouncedValue({ startSoc, targetSoc }, 350);
  const charger = chargerQ.data;
  const rules = rulesQ.data;
  const compatible = !!charger?.compatibility?.compatible;
  const bookable = charger?.status === 'available' && compatible;

  const quoteQ = useQuote(
    active && charger && bookable && soc.targetSoc > soc.startSoc
      ? { charger_id: charger.id, user_vehicle_id: active.id, start_soc: soc.startSoc, target_soc: soc.targetSoc, connector: connector || undefined }
      : null,
  );
  const quote = quoteQ.data;
  const minutes = duration ?? quote?.suggested_minutes;
  const availQ = useAvailability(bookable ? charger?.id : undefined, date, minutes);

  // A new day, length, car or charger invalidates the chosen start time.
  useEffect(() => setSlot(null), [date, minutes, active?.id, chargerId]);
  // Switching cars resets plug and length choices that may not apply to the new car.
  useEffect(() => {
    setConnector('');
    setDuration(null);
  }, [active?.id]);

  const days = useMemo(() => {
    const n = rules?.max_advance_days ?? 14;
    const today = localDateKey(new Date());
    return Array.from({ length: n + 1 }, (_, i) => addDaysKey(today, i));
  }, [rules?.max_advance_days]);

  const durations = useMemo(() => {
    const lo = quote?.min_minutes ?? rules?.min_booking_minutes ?? 15;
    const hi = quote?.max_minutes ?? rules?.max_booking_minutes ?? 240;
    const step = quote?.slot_minutes ?? rules?.slot_minutes ?? 15;
    const out: number[] = [];
    for (let m = lo; m <= hi; m += step) out.push(m);
    return out;
  }, [quote, rules]);

  const blockedUntil = user?.booking_blocked_until && new Date(user.booking_blocked_until) > new Date() ? user.booking_blocked_until : null;
  const selectedSlot = availQ.data?.slots.find((s) => s.start === slot && s.available) ?? null;
  const reachedSoc =
    quote && minutes && quote.estimated_minutes > 0 && minutes < quote.estimated_minutes
      ? Math.floor(soc.startSoc + (soc.targetSoc - soc.startSoc) * (minutes / quote.estimated_minutes))
      : null;

  const submit = async () => {
    if (!active || !charger || !selectedSlot || !minutes) return;
    try {
      const r = await hold.mutateAsync({
        charger_id: charger.id,
        user_vehicle_id: active.id,
        start_soc: startSoc,
        target_soc: targetSoc,
        connector: connector || quote?.connector,
        start_time: selectedSlot.start,
        duration_minutes: minutes,
      });
      navigate(`/app/bookings/${r.id}`);
    } catch (e) {
      const err = toApiError(e);
      toast.error(err.message);
      if (err.code === 'slot_taken' || err.code === 'charger_maintenance') {
        setSlot(null);
        void availQ.refetch();
      }
    }
  };

  if (chargerQ.isLoading || carsLoading) {
    return (
      <div className="mx-auto grid max-w-6xl gap-4 px-4 py-6 sm:px-6 lg:px-8 lg:py-10" aria-busy="true" aria-label="Loading">
        <Skeleton className="h-8 w-64" />
        <Skeleton className="h-64" />
        <Skeleton className="h-96" />
      </div>
    );
  }
  if (chargerQ.isError || !charger) {
    const notFound = (chargerQ.error as { status?: number } | null)?.status === 404;
    return (
      <div className="mx-auto max-w-xl px-4 py-16">
        {notFound ? (
          <EmptyState title="Charger not found" action={<Button asChild><Link to="/app/find">Find a charger</Link></Button>}>
            It may have been removed, or the link is wrong.
          </EmptyState>
        ) : (
          <ErrorState message={chargerQ.error?.message} onRetry={() => chargerQ.refetch()} />
        )}
      </div>
    );
  }

  const PlugIcon = charger.current_type === 'DC' ? PlugZap : Plug;
  const stationHref = `/app/stations/${charger.station_id}`;

  return (
    <div className="mx-auto max-w-6xl px-4 py-6 sm:px-6 lg:px-8 lg:py-10">
      <Link to={stationHref} className="inline-flex min-h-touch items-center gap-1 text-sm text-muted-foreground hover:text-primary">
        <ArrowLeft className="size-4" aria-hidden="true" /> {charger.station_name}
      </Link>
      <h1 className="mt-1 text-2xl sm:text-3xl">Book {charger.label}</h1>
      <p className="mt-1 flex flex-wrap items-center gap-2 text-muted-foreground">
        <PlugIcon className="size-4" aria-hidden="true" />
        <span className="tabular-nums">{formatKw(charger.power_kw)}</span> {charger.current_type === 'DC' ? 'DC fast' : 'AC'} ·{' '}
        {charger.connectors.map(connectorLabel).join(', ')}
      </p>

      {blockedUntil ? (
        <div className="mt-6">
          <FormAlert>
            Booking is paused until <strong>{formatDateTime(blockedUntil)}</strong> because of missed bookings. You can still look at
            times, but you can’t book until then.
          </FormAlert>
        </div>
      ) : null}

      {!vehicles.length ? (
        <div className="mt-8">
          <EmptyState icon={Car} title="Add your car first" action={<Button asChild><Link to="/app/vehicles/new">Add a car</Link></Button>}>
            We size your booking from your car’s battery and charging limits.
          </EmptyState>
        </div>
      ) : (
        <div className="mt-6 grid gap-6 lg:grid-cols-[1fr_22rem] lg:items-start">
          <div className="grid gap-6">
            <Step n={1} title="Your charge" id="step-charge">
              <div className="grid gap-6">
                <VehicleSelect className="w-full sm:w-80" />
                {charger.status !== 'available' ? (
                  <FormAlert>This charger is {charger.status === 'maintenance' ? 'under maintenance' : 'offline'} and isn’t taking bookings. Pick another charger at this station.</FormAlert>
                ) : !compatible ? (
                  <FormAlert>
                    {charger.compatibility?.reason ?? 'This charger doesn’t fit your car.'}{' '}
                    <Link to={stationHref} className="font-medium underline">
                      See other chargers
                    </Link>
                  </FormAlert>
                ) : (
                  <>
                    {quote && quote.connectors.length > 1 ? (
                      <fieldset>
                        <legend className="mb-2 text-sm font-medium">Plug</legend>
                        <div className="flex flex-wrap gap-2">
                          {quote.connectors.map((c) => {
                            const on = (connector || quote.connector) === c;
                            return (
                              <button
                                key={c}
                                type="button"
                                aria-pressed={on}
                                onClick={() => setConnector(c)}
                                className={cn(
                                  'min-h-touch cursor-pointer rounded-md border px-4 text-sm font-medium transition-colors duration-fast focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
                                  on ? 'border-primary bg-secondary text-secondary-foreground' : 'bg-card hover:border-primary',
                                )}
                              >
                                {connectorLabel(c)}
                              </button>
                            );
                          })}
                        </div>
                      </fieldset>
                    ) : null}
                    <div className="grid gap-6 sm:grid-cols-2">
                      <SocSlider
                        label="Battery now"
                        value={startSoc}
                        min={0}
                        max={99}
                        onChange={(v) => {
                          setStartSoc(v);
                          if (targetSoc <= v) setTargetSoc(Math.min(100, v + 1));
                        }}
                        hint="Your best guess is fine."
                      />
                      <SocSlider
                        label="Charge to"
                        value={targetSoc}
                        min={1}
                        max={100}
                        onChange={(v) => {
                          setTargetSoc(v);
                          if (startSoc >= v) setStartSoc(Math.max(0, v - 1));
                        }}
                        hint={charger.current_type === 'DC' ? 'DC charging slows down above 80%.' : undefined}
                      />
                    </div>

                    <div className="rounded-lg bg-muted p-4" aria-live="polite">
                      {quoteQ.isError ? (
                        <p className="text-sm text-destructive">{toApiError(quoteQ.error).message}</p>
                      ) : !quote ? (
                        <Skeleton className="h-12" />
                      ) : (
                        <dl className="grid grid-cols-3 gap-3 text-sm">
                          <div>
                            <dt className="text-muted-foreground">Energy</dt>
                            <dd className="font-semibold tabular-nums">≈ {quote.estimated_kwh} kWh</dd>
                          </div>
                          <div>
                            <dt className="text-muted-foreground">Power</dt>
                            <dd className="font-semibold tabular-nums">{formatKw(quote.effective_power_kw)}</dd>
                          </div>
                          <div>
                            <dt className="text-muted-foreground">Time needed</dt>
                            <dd className="font-semibold tabular-nums">≈ {formatDuration(quote.estimated_minutes)}</dd>
                          </div>
                        </dl>
                      )}
                    </div>

                    <div className="grid gap-2 sm:max-w-xs">
                      <label htmlFor="duration" className="text-sm font-medium">
                        Booking length
                      </label>
                      <NativeSelect
                        id="duration"
                        value={minutes ?? ''}
                        onChange={(e) => setDuration(Number(e.target.value))}
                        aria-describedby="duration-hint"
                      >
                        {durations.map((m) => (
                          <option key={m} value={m}>
                            {formatDuration(m)}
                            {m === quote?.suggested_minutes ? ' (suggested)' : ''}
                          </option>
                        ))}
                      </NativeSelect>
                      <p id="duration-hint" className="text-sm text-muted-foreground">
                        {quote && !quote.reaches_target && duration === null ? (
                          <span className="inline-flex items-start gap-1 text-status-reserved">
                            <AlertTriangle className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
                            The longest booking ({formatDuration(quote.max_minutes)}) won’t reach {soc.targetSoc}%; expect about {reachedSoc ?? soc.targetSoc}%.
                          </span>
                        ) : reachedSoc !== null ? (
                          <>You’ll reach about {reachedSoc}% in this time.</>
                        ) : (
                          <>Enough time to reach {soc.targetSoc}%.</>
                        )}
                        {duration !== null && quote ? (
                          <>
                            {' '}
                            <button type="button" className="cursor-pointer font-medium text-primary underline-offset-2 hover:underline" onClick={() => setDuration(null)}>
                              Use suggested ({formatDuration(quote.suggested_minutes)})
                            </button>
                          </>
                        ) : null}
                      </p>
                    </div>
                  </>
                )}
              </div>
            </Step>

            {bookable ? (
              <Step n={2} title="Pick a time" id="step-time">
                <div className="grid gap-5">
                  <DayPicker value={date} onChange={setDate} days={days} />
                  {availQ.isError ? (
                    <ErrorState message={toApiError(availQ.error).message} onRetry={() => availQ.refetch()} />
                  ) : !availQ.data ? (
                    <div className="grid grid-cols-3 gap-2 sm:grid-cols-4 xl:grid-cols-6" aria-hidden="true">
                      {Array.from({ length: 12 }, (_, i) => (
                        <Skeleton key={i} className="h-11" />
                      ))}
                    </div>
                  ) : (
                    <div className={cn('transition-opacity', availQ.isFetching && availQ.isPlaceholderData && 'opacity-60')}>
                      <SlotGrid slots={availQ.data.slots} selected={slot} onSelect={setSlot} />
                    </div>
                  )}
                </div>
              </Step>
            ) : null}
          </div>

          {/* Summary */}
          <aside aria-labelledby="summary-title" className="lg:sticky lg:top-6">
            <Card>
              <CardHeader>
                <CardTitle id="summary-title">Your booking</CardTitle>
              </CardHeader>
              <CardContent className="grid gap-4">
                <ul className="grid gap-3 text-sm">
                  <li className="flex gap-3">
                    <Zap className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden="true" />
                    <span>
                      <span className="font-medium">{charger.station_name}</span>
                      <br />
                      <span className="text-muted-foreground">
                        {charger.label} · {quote ? connectorLabel(connector || quote.connector) : charger.connectors.map(connectorLabel).join(', ')}
                      </span>
                    </span>
                  </li>
                  <li className="flex gap-3">
                    <Car className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden="true" />
                    <span>{active ? (active.nickname || `${active.variant.brand_name} ${active.variant.model_name}`) : '—'}</span>
                  </li>
                  <li className="flex gap-3">
                    <CalendarDays className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden="true" />
                    {selectedSlot ? (
                      <span>
                        <span className="font-medium">
                          {new Intl.DateTimeFormat('en-GB', { timeZone: TZ, weekday: 'long', day: 'numeric', month: 'long' }).format(new Date(selectedSlot.start))}
                        </span>
                        <br />
                        <span className="tabular-nums">{formatClockRange(selectedSlot.start, selectedSlot.end)}</span>
                      </span>
                    ) : (
                      <span className="text-muted-foreground">Pick a start time</span>
                    )}
                  </li>
                  <li className="flex gap-3">
                    <Clock className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden="true" />
                    <span className="tabular-nums">{minutes ? formatDuration(minutes) : '—'}</span>
                  </li>
                  <li className="flex gap-3">
                    <BatteryCharging className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden="true" />
                    <span className="tabular-nums">
                      {startSoc}% → {reachedSoc ?? targetSoc}%{quote ? <span className="text-muted-foreground"> · ≈ {quote.estimated_kwh} kWh</span> : null}
                    </span>
                  </li>
                </ul>
                <Button
                  size="lg"
                  variant="cta"
                  className="w-full"
                  disabled={!selectedSlot || !quote || !!blockedUntil || hold.isPending}
                  onClick={submit}
                >
                  {hold.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
                  Continue
                </Button>
                {rules ? (
                  <p className="text-xs text-muted-foreground">
                    We’ll hold this time for <Badge className="px-1.5 py-0">{rules.hold_minutes} min</Badge> while you review. Free cancellation
                    until {rules.cancel_cutoff_minutes} min before the start.
                  </p>
                ) : null}
              </CardContent>
            </Card>
          </aside>
        </div>
      )}
    </div>
  );
}
