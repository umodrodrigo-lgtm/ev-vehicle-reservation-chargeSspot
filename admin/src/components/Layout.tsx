import {
  Button,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  Logo,
  Sheet,
  SheetContent,
  SheetTitle,
  ThemeToggle,
  cn,
} from '@chargespot/ui';
import { useQuery } from '@tanstack/react-query';
import {
  BatteryCharging,
  CalendarClock,
  Car,
  ClipboardList,
  ExternalLink,
  Gauge,
  LogOut,
  Mail,
  Menu,
  MessageSquareWarning,
  PhoneCall,
  Settings,
  Star,
  UserRound,
  Users,
  Zap,
  type LucideIcon,
} from 'lucide-react';
import { useState } from 'react';
import { NavLink, Outlet, useLocation } from 'react-router-dom';
import { useAuth } from '@/auth/AuthProvider';
import { api } from '@/lib/api';
import { useLiveConnected } from '@/lib/live';
import type { Dashboard } from '@/lib/types';

interface Item {
  to: string;
  label: string;
  icon: LucideIcon;
  badge?: (d: Dashboard) => number;
}

const NAV: { heading: string; items: Item[] }[] = [
  {
    heading: 'Operations',
    items: [
      { to: '/', label: 'Dashboard', icon: Gauge },
      { to: '/sessions', label: 'Live charging', icon: BatteryCharging, badge: (d) => d.counts.sessions_active },
      { to: '/bookings', label: 'Bookings', icon: CalendarClock },
      { to: '/stations', label: 'Stations', icon: Zap },
    ],
  },
  {
    heading: 'People',
    items: [
      { to: '/users', label: 'Users', icon: Users },
      { to: '/phone-verifications', label: 'Phone verification', icon: PhoneCall },
      { to: '/reports', label: 'Issue reports', icon: MessageSquareWarning, badge: (d) => d.counts.reports_open },
      { to: '/reviews', label: 'Reviews', icon: Star },
      { to: '/messages', label: 'Messages', icon: Mail, badge: (d) => d.counts.messages_new },
    ],
  },
  {
    heading: 'Setup',
    items: [
      { to: '/catalog', label: 'Vehicle catalog', icon: Car, badge: (d) => d.counts.vehicle_requests_pending },
      { to: '/settings', label: 'Booking rules', icon: Settings },
      { to: '/audit', label: 'Audit log', icon: ClipboardList },
    ],
  },
];

function NavList({ onNavigate }: { onNavigate?: () => void }) {
  // Shares the dashboard query for the badge counts (kept fresh by the live feed).
  const { data } = useQuery({ queryKey: ['dashboard'], queryFn: async () => (await api.get<Dashboard>('/admin/dashboard')).data });
  return (
    <nav aria-label="Admin" className="grid gap-6">
      {NAV.map((g) => (
        <div key={g.heading}>
          <p className="px-3 pb-1.5 text-xs font-semibold uppercase tracking-wider text-muted-foreground">{g.heading}</p>
          <ul className="grid gap-0.5">
            {g.items.map(({ to, label, icon: Icon, badge }) => {
              const n = data && badge ? badge(data) : 0;
              return (
                <li key={to}>
                  <NavLink
                    to={to}
                    end={to === '/'}
                    onClick={onNavigate}
                    className={({ isActive }) =>
                      cn(
                        'flex min-h-10 items-center gap-3 rounded-md px-3 text-sm font-medium transition-colors',
                        isActive ? 'bg-secondary text-secondary-foreground' : 'text-muted-foreground hover:bg-accent hover:text-foreground',
                      )
                    }
                  >
                    <Icon className="size-4 shrink-0" aria-hidden="true" />
                    <span className="flex-1">{label}</span>
                    {n > 0 ? (
                      <span className="rounded-full bg-primary px-1.5 text-xs font-semibold tabular-nums text-primary-foreground">
                        {n}
                        <span className="sr-only"> pending</span>
                      </span>
                    ) : null}
                  </NavLink>
                </li>
              );
            })}
          </ul>
        </div>
      ))}
    </nav>
  );
}

export function Layout() {
  const { user, logout } = useAuth();
  const live = useLiveConnected();
  const [open, setOpen] = useState(false);
  const loc = useLocation();

  return (
    <div className="min-h-dvh bg-muted/30 lg:grid lg:grid-cols-[15rem_1fr]">
      <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:left-2 focus:top-2 focus:z-50 focus:rounded focus:bg-background focus:p-2">
        Skip to content
      </a>
      <aside className="sticky top-0 hidden h-dvh flex-col gap-6 overflow-y-auto border-r bg-card p-4 lg:flex">
        <Logo suffix="Admin" />
        <NavList />
      </aside>

      <div className="flex min-w-0 flex-col">
        <header className="sticky top-0 z-30 flex h-14 items-center gap-2 border-b bg-card/95 px-3 backdrop-blur sm:px-5">
          <Button variant="ghost" size="icon" className="lg:hidden" onClick={() => setOpen(true)} aria-label="Open menu">
            <Menu aria-hidden="true" />
          </Button>
          <span className="lg:hidden">
            <Logo suffix="Admin" />
          </span>
          <div className="ml-auto flex items-center gap-2">
            <span
              className="hidden items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs text-muted-foreground sm:inline-flex"
              title={live ? 'Receiving live updates' : 'Live updates paused; reconnecting'}
            >
              <span className={cn('size-2 rounded-full', live ? 'bg-status-available' : 'bg-status-offline')} aria-hidden="true" />
              {live ? 'Live' : 'Offline'}
            </span>
            <ThemeToggle />
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" size="sm" className="gap-2">
                  <UserRound aria-hidden="true" />
                  <span className="hidden max-w-40 truncate sm:inline">{user?.full_name}</span>
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuLabel className="font-normal">
                  <p className="font-medium">{user?.full_name}</p>
                  <p className="text-xs text-muted-foreground">{user?.email}</p>
                </DropdownMenuLabel>
                <DropdownMenuSeparator />
                <DropdownMenuItem asChild>
                  <a href="http://localhost:5173" target="_blank" rel="noreferrer">
                    <ExternalLink aria-hidden="true" /> Open the website
                  </a>
                </DropdownMenuItem>
                <DropdownMenuItem onSelect={() => logout()}>
                  <LogOut aria-hidden="true" /> Sign out
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        </header>

        <Sheet open={open} onOpenChange={setOpen}>
          <SheetContent side="left" className="w-72">
            <SheetTitle className="sr-only">Menu</SheetTitle>
            <Logo suffix="Admin" />
            <NavList onNavigate={() => setOpen(false)} />
          </SheetContent>
        </Sheet>

        <main id="main" key={loc.pathname} className="mx-auto grid w-full max-w-7xl content-start gap-6 p-4 sm:p-6 lg:p-8">
          <Outlet />
        </main>
      </div>
    </div>
  );
}
