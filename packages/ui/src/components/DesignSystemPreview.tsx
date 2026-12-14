import { ArrowRight, BatteryCharging, Gauge, MapPin, Plug, Search } from 'lucide-react';
import { CHARGER_STATUS, type ChargerStatus } from '../status';
import { Logo } from './Logo';
import { StatusBadge } from './StatusBadge';
import { ThemeToggle } from './ThemeToggle';

const SWATCHES: { name: string; className: string; fg: string }[] = [
  { name: 'primary', className: 'bg-primary', fg: 'text-primary-foreground' },
  { name: 'cta', className: 'bg-cta', fg: 'text-cta-foreground' },
  { name: 'secondary', className: 'bg-secondary', fg: 'text-secondary-foreground' },
  { name: 'muted', className: 'bg-muted', fg: 'text-muted-foreground' },
  { name: 'card', className: 'bg-card border', fg: 'text-card-foreground' },
  { name: 'destructive', className: 'bg-destructive', fg: 'text-destructive-foreground' },
];

const STATUSES = Object.keys(CHARGER_STATUS) as ChargerStatus[];

const btn =
  'inline-flex min-h-touch items-center justify-center gap-2 rounded-md px-5 text-sm font-semibold transition-colors duration-fast ease-standard disabled:pointer-events-none disabled:opacity-50';

/** Living style guide rendered by both apps in Phase 0 to verify the shared preset. */
export function DesignSystemPreview({ app }: { app: string }) {
  return (
    <>
      <a href="#main" className="skip-link">
        Skip to main content
      </a>
      <header className="sticky top-0 z-header border-b bg-background/90 backdrop-blur supports-[backdrop-filter]:bg-background/75">
        <div className="container flex h-16 items-center justify-between gap-4">
          <Logo suffix={app} />
          <ThemeToggle />
        </div>
      </header>

      <main id="main" className="container space-y-12 py-10">
        <section aria-labelledby="ds-title" className="max-w-2xl space-y-3">
          <p className="text-sm font-medium uppercase tracking-wider text-primary">Design system · Phase 0</p>
          <h1 id="ds-title" className="text-3xl sm:text-4xl">
            Find a charger that fits your car, and keep your slot.
          </h1>
          <p className="text-lg text-muted-foreground">
            Minimalism &amp; Swiss style, electric teal brand with an eco-green call to action, on a neutral slate base.
            Every pair below meets WCAG AA in light and dark mode.
          </p>
          <div className="flex flex-wrap gap-3 pt-2">
            <button type="button" className={`${btn} bg-cta text-cta-foreground hover:bg-cta/90`}>
              <Search className="size-4" aria-hidden="true" />
              Find a charger
            </button>
            <button
              type="button"
              className={`${btn} border border-primary text-primary hover:bg-secondary`}
            >
              How it works
              <ArrowRight className="size-4" aria-hidden="true" />
            </button>
            <button type="button" className={`${btn} text-foreground hover:bg-accent`} disabled>
              Disabled
            </button>
          </div>
        </section>

        <section aria-labelledby="colors-title" className="space-y-4">
          <h2 id="colors-title" className="text-xl">
            Semantic colors
          </h2>
          <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
            {SWATCHES.map((s) => (
              <li key={s.name} className={`flex h-24 items-end rounded-lg p-3 ${s.className} ${s.fg}`}>
                <span className="text-sm font-medium">{s.name}</span>
              </li>
            ))}
          </ul>
        </section>

        <section aria-labelledby="status-title" className="space-y-4">
          <h2 id="status-title" className="text-xl">
            Charger status
          </h2>
          <div className="flex flex-wrap gap-2">
            {STATUSES.map((s) => (
              <StatusBadge key={s} status={s} />
            ))}
          </div>
          <div className="flex flex-wrap items-center gap-4" aria-label="Map marker samples">
            {STATUSES.map((s) => {
              const Icon = CHARGER_STATUS[s].icon;
              return (
                <span key={s} className="flex items-center gap-2 text-sm text-muted-foreground">
                  <span
                    className={`grid size-9 place-items-center rounded-full text-white ring-2 ring-white shadow-md dark:ring-background ${CHARGER_STATUS[s].fillClass}`}
                    aria-hidden="true"
                  >
                    <Icon className="size-4 dark:text-background" strokeWidth={2.5} />
                  </span>
                  {CHARGER_STATUS[s].label}
                </span>
              );
            })}
          </div>
        </section>

        <section aria-labelledby="cards-title" className="space-y-4">
          <h2 id="cards-title" className="text-xl">
            Cards &amp; data
          </h2>
          <div className="grid gap-4 md:grid-cols-3">
            <article className="rounded-lg border bg-card p-5 shadow-sm">
              <div className="flex items-start justify-between gap-3">
                <div>
                  <h3 className="text-base">Colombo City Centre Hub</h3>
                  <p className="mt-1 flex items-center gap-1 text-sm text-muted-foreground">
                    <MapPin className="size-4" aria-hidden="true" /> 1.2 km · Open now
                  </p>
                </div>
                <StatusBadge status="available" label="3 of 4 free" />
              </div>
              <dl className="mt-4 grid grid-cols-2 gap-3 text-sm">
                <div>
                  <dt className="text-muted-foreground">Max power</dt>
                  <dd className="font-semibold tabular-nums">120 kW DC</dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">Connectors</dt>
                  <dd className="flex items-center gap-1 font-semibold">
                    <Plug className="size-4" aria-hidden="true" /> CCS2 · Type 2
                  </dd>
                </div>
              </dl>
            </article>

            <article className="rounded-lg border bg-card p-5 shadow-sm">
              <h3 className="flex items-center gap-2 text-base">
                <BatteryCharging className="size-5 text-status-charging" aria-hidden="true" /> Live session
              </h3>
              <p className="mt-3 text-4xl font-bold tabular-nums">
                68<span className="text-xl text-muted-foreground">%</span>
              </p>
              <div
                className="mt-3 h-2 overflow-hidden rounded-full bg-muted"
                role="progressbar"
                aria-valuenow={68}
                aria-valuemin={0}
                aria-valuemax={100}
                aria-label="State of charge"
              >
                <div className="h-full w-[68%] rounded-full bg-status-charging" />
              </div>
              <p className="mt-2 text-sm text-muted-foreground tabular-nums">21.4 kWh delivered · 18 min left</p>
            </article>

            <article className="rounded-lg border bg-card p-5 shadow-sm">
              <h3 className="flex items-center gap-2 text-base">
                <Gauge className="size-5 text-primary" aria-hidden="true" /> Check-in PIN
              </h3>
              <p className="mt-3 font-mono text-3xl font-semibold tracking-[0.3em] tabular-nums">482 913</p>
              <p className="mt-2 text-sm text-muted-foreground">Valid from 10 min before your slot.</p>
            </article>
          </div>
        </section>

        <section aria-labelledby="form-title" className="max-w-md space-y-4">
          <h2 id="form-title" className="text-xl">
            Form field
          </h2>
          <div className="space-y-1.5">
            <label htmlFor="ds-plate" className="text-sm font-medium">
              Plate number <span className="text-destructive" aria-hidden="true">*</span>
            </label>
            <input
              id="ds-plate"
              required
              aria-describedby="ds-plate-help ds-plate-err"
              aria-invalid="true"
              className="block min-h-touch w-full rounded-md border border-input bg-card px-3 text-base transition-colors duration-fast placeholder:text-muted-foreground aria-[invalid=true]:border-destructive"
              placeholder="e.g. CAB-1234"
            />
            <p id="ds-plate-help" className="text-sm text-muted-foreground">
              Shown to station staff at check-in.
            </p>
            <p id="ds-plate-err" className="text-sm font-medium text-destructive" role="alert">
              Enter a plate in the format ABC-1234.
            </p>
          </div>
        </section>
      </main>
    </>
  );
}
