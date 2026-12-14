import {
  Button,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  Logo,
  ThemeToggle,
  cn,
} from '@chargespot/ui';
import { Bell, CalendarClock, Car, Globe, Heart, LayoutDashboard, LogOut, MapPinned, UserRound, type LucideIcon } from 'lucide-react';
import { Link, NavLink, Outlet, ScrollRestoration, useLocation, useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { ActiveVehicleProvider } from '@/app/ActiveVehicle';
import { useAuth } from '@/auth/AuthProvider';
import { useUnreadCount } from '@/lib/queries';

/** `mobile: false` keeps an item out of the 5-slot bottom tab bar (it stays in the sidebar and account menu). */
export const APP_NAV: { to: string; label: string; short: string; icon: LucideIcon; end?: boolean; mobile?: boolean }[] = [
  { to: '/app', label: 'Dashboard', short: 'Home', icon: LayoutDashboard, end: true },
  { to: '/app/find', label: 'Find & Book', short: 'Find', icon: MapPinned },
  { to: '/app/bookings', label: 'My bookings', short: 'Bookings', icon: CalendarClock },
  { to: '/app/vehicles', label: 'My vehicles', short: 'Vehicles', icon: Car },
  { to: '/app/favorites', label: 'Favorites', short: 'Favorites', icon: Heart, mobile: false },
  { to: '/app/profile', label: 'Profile & settings', short: 'Profile', icon: UserRound },
];

/** Bell with the unread count; links to the notifications page. */
function NotificationBell() {
  const { data: unread = 0 } = useUnreadCount();
  const label = unread ? `Notifications, ${unread} unread` : 'Notifications';
  return (
    <Button asChild variant="ghost" size="icon">
      <Link to="/app/notifications" aria-label={label} title={label} className="relative">
        <Bell className="size-5" aria-hidden="true" />
        {unread ? (
          <span
            className="absolute right-1.5 top-1.5 grid min-w-[1.125rem] place-items-center rounded-full bg-destructive px-1 text-[10px] font-semibold leading-[1.125rem] text-destructive-foreground tabular-nums"
            aria-hidden="true"
          >
            {unread > 9 ? '9+' : unread}
          </span>
        ) : null}
      </Link>
    </Button>
  );
}

function initials(name?: string) {
  return (name ?? '')
    .split(/\s+/)
    .slice(0, 2)
    .map((p) => p[0]?.toUpperCase())
    .join('');
}

function AccountMenu() {
  const { user, logout } = useAuth();
  const navigate = useNavigate();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon" aria-label={`Account menu for ${user?.full_name ?? 'you'}`}>
          <span className="grid size-9 place-items-center rounded-full bg-secondary text-sm font-semibold text-secondary-foreground">
            {initials(user?.full_name)}
          </span>
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuLabel>
          <span className="block font-medium">{user?.full_name}</span>
          <span className="block truncate text-xs text-muted-foreground">{user?.email}</span>
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        <DropdownMenuItem onSelect={() => navigate('/app/profile')}>
          <UserRound aria-hidden="true" /> Profile & settings
        </DropdownMenuItem>
        <DropdownMenuItem onSelect={() => navigate('/app/favorites')} className="lg:hidden">
          <Heart aria-hidden="true" /> Favorites
        </DropdownMenuItem>
        <DropdownMenuItem onSelect={() => navigate('/')}>
          <Globe aria-hidden="true" /> ChargeSpot website
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem
          onSelect={async () => {
            await logout();
            toast.success('Signed out');
            navigate('/');
          }}
        >
          <LogOut aria-hidden="true" /> Sign out
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/** Signed-in client app shell: sidebar on large screens, top bar + bottom tab bar on mobile. */
export function AppLayout() {
  const { user } = useAuth();
  const { pathname } = useLocation();
  const fullBleed = pathname.startsWith('/app/find');

  return (
    <ActiveVehicleProvider>
      <a href="#main" className="skip-link">
        Skip to content
      </a>

      {/* Sidebar (lg+) */}
      <aside className="fixed inset-y-0 left-0 z-header hidden w-64 flex-col border-r bg-card lg:flex">
        <div className="flex h-16 items-center justify-between pl-5 pr-3">
          <Link to="/app" aria-label="ChargeSpot dashboard" className="rounded-md">
            <Logo />
          </Link>
          <NotificationBell />
        </div>
        <nav aria-label="App" className="flex-1 px-3 py-2">
          <ul className="grid gap-1">
            {APP_NAV.map(({ to, label, icon: Icon, end }) => (
              <li key={to}>
                <NavLink
                  to={to}
                  end={end}
                  className={({ isActive }) =>
                    cn(
                      'flex min-h-touch items-center gap-3 rounded-md px-3 text-sm font-medium transition-colors duration-fast',
                      isActive ? 'bg-secondary text-secondary-foreground' : 'text-muted-foreground hover:bg-accent hover:text-foreground',
                    )
                  }
                >
                  <Icon className="size-5" aria-hidden="true" />
                  {label}
                </NavLink>
              </li>
            ))}
          </ul>
        </nav>
        <div className="grid gap-3 border-t p-4">
          <ThemeToggle className="w-fit" />
          <div className="flex items-center gap-2">
            <AccountMenu />
            <div className="min-w-0">
              <p className="truncate text-sm font-medium">{user?.full_name}</p>
              <p className="truncate text-xs text-muted-foreground">{user?.email}</p>
            </div>
          </div>
        </div>
      </aside>

      {/* Top bar (mobile) */}
      <header className="sticky top-0 z-header flex h-14 items-center justify-between border-b bg-background/90 px-4 backdrop-blur lg:hidden">
        <Link to="/app" aria-label="ChargeSpot dashboard" className="rounded-md">
          <Logo />
        </Link>
        <div className="flex items-center gap-1">
          <NotificationBell />
          <AccountMenu />
        </div>
      </header>

      <main
        id="main"
        tabIndex={-1}
        className={cn(
          'outline-none lg:pl-64',
          fullBleed ? '' : 'pb-[calc(5rem+env(safe-area-inset-bottom))] lg:pb-10',
        )}
      >
        <Outlet />
      </main>

      {/* Bottom tab bar (mobile) */}
      <nav
        aria-label="App"
        className="fixed inset-x-0 bottom-0 z-header border-t bg-card/95 pb-[env(safe-area-inset-bottom)] backdrop-blur lg:hidden"
      >
        <ul className="grid h-16 grid-cols-5">
          {APP_NAV.filter((n) => n.mobile !== false).map(({ to, short, icon: Icon, end }) => (
            <li key={to}>
              <NavLink
                to={to}
                end={end}
                className={({ isActive }) =>
                  cn(
                    'flex h-full flex-col items-center justify-center gap-0.5 text-[11px] font-medium transition-colors duration-fast',
                    isActive ? 'text-primary' : 'text-muted-foreground hover:text-foreground',
                  )
                }
              >
                <Icon className="size-5" aria-hidden="true" />
                {short}
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
      <ScrollRestoration />
    </ActiveVehicleProvider>
  );
}

/** Standard page wrapper inside the app shell. */
export function AppPage({ title, description, actions, children }: { title: string; description?: React.ReactNode; actions?: React.ReactNode; children: React.ReactNode }) {
  return (
    <div className="mx-auto max-w-6xl px-4 py-6 sm:px-6 lg:px-8 lg:py-10">
      <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl sm:text-3xl">{title}</h1>
          {description ? <p className="mt-1 text-muted-foreground">{description}</p> : null}
        </div>
        {actions}
      </div>
      {children}
    </div>
  );
}
