import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
  Badge,
  Button,
  CHARGER_STATUS,
  Card,
  Skeleton,
} from '@chargespot/ui';
import {
  ArrowRight,
  BatteryCharging,
  Bell,
  CalendarCheck,
  CarFront,
  Gauge,
  MapPinned,
  Plug,
  PlugZap,
  QrCode,
  Quote,
  ShieldCheck,
  Timer,
  type LucideIcon,
} from 'lucide-react';
import { lazy, Suspense } from 'react';
import { Link } from 'react-router-dom';
import { HOME_FAQ } from '@/content/faq';
import { CONNECTOR_INFO, formatKw } from '@/lib/format';
import { useConnectorTypes, usePublicStats, useStations } from '@/lib/queries';
import { usePageMeta } from '@/lib/seo';
import { LEGEND } from '@/components/stations/status';

const StationMap = lazy(() => import('@/components/map/StationMap'));

const STEPS: { icon: LucideIcon; title: string; body: string }[] = [
  {
    icon: CarFront,
    title: 'Add your car',
    body: 'Choose brand, model and variant. Battery size, charging limits and plug types fill in automatically.',
  },
  {
    icon: MapPinned,
    title: 'Find a compatible charger',
    body: 'See stations on the map with live status. We only show chargers that fit your car’s connectors.',
  },
  {
    icon: CalendarCheck,
    title: 'Reserve and plug in',
    body: 'Pick a slot sized to the charge you need, then check in with a QR code or PIN when you arrive.',
  },
];

const FEATURES: { icon: LucideIcon; title: string; body: string }[] = [
  { icon: PlugZap, title: 'Compatibility built in', body: 'Connector matching and real charging speed — min(charger, car) — for every charger.' },
  { icon: Gauge, title: 'Live charger status', body: 'Available, reserved, charging or under maintenance, updated as it changes.' },
  { icon: ShieldCheck, title: 'Guaranteed slots', body: 'Double booking is impossible: the database itself rejects overlapping reservations.' },
  { icon: Timer, title: 'Honest time estimates', body: 'Booking length from your battery, target charge and charger power — shown before you confirm.' },
  { icon: QrCode, title: 'QR & PIN check-in', body: 'Fast, contact-free check-in from 10 minutes before your slot.' },
  { icon: Bell, title: 'Timely reminders', body: 'Booking confirmations, a 30-minute reminder and a ping when charging is complete.' },
];

function Stat({ value, label, loading }: { value?: string | number; label: string; loading: boolean }) {
  return (
    <div className="px-4 py-6 text-center">
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="mt-1 text-3xl font-bold tabular-nums tracking-tight">
        {loading ? <Skeleton className="mx-auto h-9 w-16" /> : value}
      </dd>
    </div>
  );
}

function MapPreview() {
  const { data, isLoading, isError } = useStations({});
  const stats = usePublicStats();
  return (
    <div className="relative overflow-hidden rounded-xl border bg-card shadow-xl">
      <div className="flex items-center justify-between gap-2 border-b px-4 py-3">
        <p className="flex items-center gap-2 text-sm font-medium">
          <span className="relative flex size-2.5" aria-hidden="true">
            <span className="absolute inline-flex size-full animate-ping rounded-full bg-status-available opacity-60 motion-reduce:hidden" />
            <span className="relative inline-flex size-2.5 rounded-full bg-status-available" />
          </span>
          Live network
        </p>
        <p className="text-sm text-muted-foreground" aria-live="polite">
          {stats.data ? (
            <>
              <span className="font-semibold tabular-nums text-foreground">{stats.data.available_now}</span> chargers free now
            </>
          ) : (
            '\u00a0'
          )}
        </p>
      </div>
      <div className="h-72 sm:h-80 lg:h-[22rem]">
        {isError ? (
          <div className="grid h-full place-items-center p-6 text-center text-sm text-muted-foreground">
            The live map is unavailable right now.
          </div>
        ) : isLoading || !data ? (
          <Skeleton className="h-full rounded-none" />
        ) : (
          <Suspense fallback={<Skeleton className="h-full rounded-none" />}>
            <StationMap stations={data.data} preview className="h-full w-full" />
          </Suspense>
        )}
      </div>
      <div className="flex flex-wrap items-center justify-between gap-3 border-t px-4 py-3">
        <ul className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground" aria-label="Map legend">
          {LEGEND.map((l) => (
            <li key={l.status} className="inline-flex items-center gap-1.5">
              <span className={`size-2.5 rounded-full ${CHARGER_STATUS[l.status].fillClass}`} aria-hidden="true" />
              {l.label}
            </li>
          ))}
        </ul>
        <Link to="/stations" className="inline-flex min-h-touch items-center gap-1 text-sm font-medium text-primary hover:underline">
          Open full map <ArrowRight className="size-4" aria-hidden="true" />
        </Link>
      </div>
    </div>
  );
}

export function HomePage() {
  usePageMeta({});
  const stats = usePublicStats();
  const connectors = useConnectorTypes();

  return (
    <>
      {/* Hero */}
      <section aria-labelledby="hero-title" className="relative overflow-hidden border-b">
        <div
          className="pointer-events-none absolute inset-0 -z-10 bg-[radial-gradient(ellipse_at_top_right,hsl(var(--secondary))_0%,transparent_60%)]"
          aria-hidden="true"
        />
        <div className="container grid items-center gap-10 py-12 sm:py-16 lg:grid-cols-[1.05fr_1fr] lg:gap-14 lg:py-24">
          <div>
            <Badge className="border-primary/30 bg-secondary text-secondary-foreground">
              <BatteryCharging className="size-3.5" aria-hidden="true" /> EV charging across Sri Lanka
            </Badge>
            <h1 id="hero-title" className="mt-5 text-4xl font-bold sm:text-5xl lg:text-[3.25rem]">
              Find a charger that fits your car. <span className="text-primary">Reserve your slot.</span>
            </h1>
            <p className="mt-5 max-w-xl text-lg text-muted-foreground">
              Live availability, automatic plug compatibility and guaranteed time slots — so you never queue at a busy or
              incompatible charger again.
            </p>
            <div className="mt-8 flex flex-col gap-3 sm:flex-row">
              <Button asChild size="lg" variant="cta">
                <Link to="/stations">
                  Find a charger <ArrowRight aria-hidden="true" />
                </Link>
              </Button>
              <Button asChild size="lg" variant="outline">
                <a href="#how-it-works">How it works</a>
              </Button>
            </div>
            <p className="mt-4 text-sm text-muted-foreground">
              Free to use. No payment details needed —{' '}
              <Link to="/register" className="font-medium text-primary underline-offset-2 hover:underline">
                create an account
              </Link>{' '}
              to book.
            </p>
          </div>
          <MapPreview />
        </div>
      </section>

      {/* Stats strip */}
      <section aria-label="Network at a glance" className="border-b bg-card">
        <dl className="container grid grid-cols-2 divide-border md:grid-cols-4 md:divide-x">
          <Stat label="Stations" value={stats.data?.stations} loading={stats.isLoading} />
          <Stat label="Chargers" value={stats.data?.chargers} loading={stats.isLoading} />
          <Stat label="Cities" value={stats.data?.cities} loading={stats.isLoading} />
          <Stat label="Fastest charger" value={stats.data ? formatKw(stats.data.max_power_kw) : undefined} loading={stats.isLoading} />
        </dl>
      </section>

      {/* How it works */}
      <section id="how-it-works" aria-labelledby="how-title" className="scroll-mt-20 py-16 sm:py-20">
        <div className="container">
          <div className="max-w-2xl">
            <p className="text-sm font-semibold uppercase tracking-wider text-primary">How it works</p>
            <h2 id="how-title" className="mt-2 text-3xl sm:text-4xl">
              From parked to plugged in, in three steps
            </h2>
          </div>
          <ol className="mt-10 grid gap-6 md:grid-cols-3">
            {STEPS.map((s, i) => (
              <li key={s.title}>
                <Card className="h-full p-6">
                  <div className="flex items-center gap-3">
                    <span className="grid size-11 place-items-center rounded-lg bg-primary text-primary-foreground">
                      <s.icon className="size-5" aria-hidden="true" />
                    </span>
                    <span className="text-sm font-semibold text-muted-foreground">Step {i + 1}</span>
                  </div>
                  <h3 className="mt-4 text-lg font-semibold">{s.title}</h3>
                  <p className="mt-2 text-muted-foreground">{s.body}</p>
                </Card>
              </li>
            ))}
          </ol>
        </div>
      </section>

      {/* Features */}
      <section aria-labelledby="features-title" className="border-y bg-card py-16 sm:py-20">
        <div className="container">
          <div className="max-w-2xl">
            <p className="text-sm font-semibold uppercase tracking-wider text-primary">Why ChargeSpot</p>
            <h2 id="features-title" className="mt-2 text-3xl sm:text-4xl">
              Built around how EV drivers actually charge
            </h2>
          </div>
          <ul className="mt-10 grid gap-x-8 gap-y-10 sm:grid-cols-2 lg:grid-cols-3">
            {FEATURES.map((f) => (
              <li key={f.title} className="flex gap-4">
                <span className="grid size-11 shrink-0 place-items-center rounded-lg bg-secondary text-secondary-foreground">
                  <f.icon className="size-5" aria-hidden="true" />
                </span>
                <div>
                  <h3 className="font-semibold">{f.title}</h3>
                  <p className="mt-1 text-muted-foreground">{f.body}</p>
                </div>
              </li>
            ))}
          </ul>
        </div>
      </section>

      {/* Connectors */}
      <section aria-labelledby="connectors-title" className="py-16 sm:py-20">
        <div className="container">
          <div className="max-w-2xl">
            <p className="text-sm font-semibold uppercase tracking-wider text-primary">Supported connectors</p>
            <h2 id="connectors-title" className="mt-2 text-3xl sm:text-4xl">
              Every common plug in Sri Lanka
            </h2>
            <p className="mt-3 text-lg text-muted-foreground">
              Not sure which one your car uses? Add it to your account and we’ll match it for you.
            </p>
          </div>
          <ul className="mt-10 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {(connectors.data ?? Object.keys(CONNECTOR_INFO).map((code) => ({ code }))).map(({ code }) => {
              const info = CONNECTOR_INFO[code];
              const dc = info?.current === 'DC';
              return (
                <li key={code}>
                  <Card className="h-full p-5">
                    <div className="flex items-center justify-between">
                      <span className="grid size-11 place-items-center rounded-lg bg-muted">
                        {dc ? <PlugZap className="size-5" aria-hidden="true" /> : <Plug className="size-5" aria-hidden="true" />}
                      </span>
                      <Badge className={dc ? 'border-transparent bg-status-charging-bg text-status-charging' : 'border-transparent bg-status-available-bg text-status-available'}>
                        {dc ? 'DC fast' : 'AC'}
                      </Badge>
                    </div>
                    <h3 className="mt-4 font-semibold">{info?.label ?? code}</h3>
                    <p className="mt-1 text-sm text-muted-foreground">{info?.blurb}</p>
                  </Card>
                </li>
              );
            })}
          </ul>
        </div>
      </section>

      {/* Testimonials (placeholder) */}
      <section aria-labelledby="testimonials-title" className="border-y bg-card py-16 sm:py-20">
        <div className="container">
          <div className="flex flex-wrap items-end justify-between gap-4">
            <div className="max-w-2xl">
              <p className="text-sm font-semibold uppercase tracking-wider text-primary">Drivers</p>
              <h2 id="testimonials-title" className="mt-2 text-3xl sm:text-4xl">
                What early drivers say
              </h2>
            </div>
            <Badge>Placeholder testimonials</Badge>
          </div>
          <ul className="mt-10 grid gap-6 md:grid-cols-3">
            {[
              ['No more driving to a charger only to find the wrong plug.', 'Leaf owner, Kandy'],
              ['I book a DC slot before leaving Colombo and the charger is waiting when I reach Galle.', 'Atto 3 owner, Colombo'],
              ['The time estimate is spot on, so I know exactly when to be back.', 'Ioniq 5 owner, Negombo'],
            ].map(([quote, who]) => (
              <li key={who}>
                <figure className="h-full rounded-lg border bg-background p-6">
                  <Quote className="size-6 text-primary" aria-hidden="true" />
                  <blockquote className="mt-3 text-base">“{quote}”</blockquote>
                  <figcaption className="mt-4 text-sm text-muted-foreground">— {who} (sample)</figcaption>
                </figure>
              </li>
            ))}
          </ul>
        </div>
      </section>

      {/* FAQ */}
      <section aria-labelledby="faq-title" className="py-16 sm:py-20">
        <div className="container grid gap-10 lg:grid-cols-[1fr_1.6fr]">
          <div>
            <p className="text-sm font-semibold uppercase tracking-wider text-primary">FAQ</p>
            <h2 id="faq-title" className="mt-2 text-3xl sm:text-4xl">
              Questions, answered
            </h2>
            <p className="mt-3 text-muted-foreground">
              More in the{' '}
              <Link to="/faq" className="font-medium text-primary underline-offset-2 hover:underline">
                full FAQ
              </Link>{' '}
              or{' '}
              <Link to="/contact" className="font-medium text-primary underline-offset-2 hover:underline">
                contact us
              </Link>
              .
            </p>
          </div>
          <Accordion type="single" collapsible className="border-t">
            {HOME_FAQ.map((f, i) => (
              <AccordionItem key={f.q} value={`q${i}`}>
                <AccordionTrigger>{f.q}</AccordionTrigger>
                <AccordionContent>{f.a}</AccordionContent>
              </AccordionItem>
            ))}
          </Accordion>
        </div>
      </section>

      {/* Closing CTA */}
      <section aria-labelledby="cta-title" className="pb-16 sm:pb-20">
        <div className="container">
          <div className="flex flex-col items-start gap-6 rounded-xl bg-primary px-6 py-10 text-primary-foreground sm:px-10 md:flex-row md:items-center md:justify-between">
            <div>
              <h2 id="cta-title" className="text-2xl sm:text-3xl">
                Ready for your next charge?
              </h2>
              <p className="mt-2 opacity-90">Create a free account, add your car and book in under a minute.</p>
            </div>
            <Button asChild size="lg" variant="secondary">
              <Link to="/register">
                Create free account <ArrowRight aria-hidden="true" />
              </Link>
            </Button>
          </div>
        </div>
      </section>
    </>
  );
}
