import { Logo, ThemeToggle } from '@chargespot/ui';
import { CalendarCheck, MapPinned, PlugZap } from 'lucide-react';
import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';

/** Split layout for sign-in / register / password pages: brand panel on large screens. */
export function AuthLayout({ title, subtitle, children, footer }: { title: string; subtitle?: ReactNode; children: ReactNode; footer?: ReactNode }) {
  return (
    <div className="grid min-h-dvh lg:grid-cols-2">
      <a href="#main" className="skip-link">
        Skip to content
      </a>
      <aside className="relative hidden flex-col justify-between overflow-hidden bg-primary p-10 text-primary-foreground lg:flex" aria-hidden="true">
        <Link to="/" tabIndex={-1} className="w-fit [&_span.text-primary]:text-primary-foreground [&_span.bg-primary]:bg-primary-foreground [&_span.bg-primary]:text-primary">
          <Logo />
        </Link>
        <div className="max-w-md">
          <p className="text-3xl font-semibold leading-tight">Charge on your schedule, not the queue’s.</p>
          <ul className="mt-8 grid gap-4 text-primary-foreground/90">
            <li className="flex items-center gap-3">
              <MapPinned className="size-5" /> Live charger availability across Sri Lanka
            </li>
            <li className="flex items-center gap-3">
              <PlugZap className="size-5" /> Only chargers that fit your car
            </li>
            <li className="flex items-center gap-3">
              <CalendarCheck className="size-5" /> Guaranteed, right-sized time slots
            </li>
          </ul>
        </div>
        <p className="text-sm text-primary-foreground/80">Demo project · sample data</p>
      </aside>
      <div className="flex flex-col">
        <header className="flex items-center justify-between p-4 sm:p-6">
          <Link to="/" aria-label="ChargeSpot home" className="rounded-md lg:invisible">
            <Logo />
          </Link>
          <ThemeToggle />
        </header>
        <main id="main" tabIndex={-1} className="flex flex-1 items-start justify-center px-4 pb-12 pt-4 outline-none sm:items-center sm:px-6">
          <div className="w-full max-w-md">
            <h1 className="text-2xl sm:text-3xl">{title}</h1>
            {subtitle ? <p className="mt-2 text-muted-foreground">{subtitle}</p> : null}
            <div className="mt-8">{children}</div>
            {footer ? <div className="mt-8 text-center text-sm text-muted-foreground">{footer}</div> : null}
          </div>
        </main>
      </div>
    </div>
  );
}
