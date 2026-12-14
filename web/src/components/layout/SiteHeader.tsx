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
  SheetDescription,
  SheetTitle,
  SheetTrigger,
  ThemeToggle,
  cn,
} from '@chargespot/ui';
import { LayoutDashboard, LogOut, Menu, UserRound } from 'lucide-react';
import { useState } from 'react';
import { Link, NavLink, useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { useAuth } from '@/auth/AuthProvider';

export const NAV = [
  { to: '/stations', label: 'Find stations' },
  { to: '/how-it-works', label: 'How it works', hash: true },
  { to: '/about', label: 'About' },
  { to: '/faq', label: 'FAQ' },
  { to: '/contact', label: 'Contact' },
] as const;

const navHref = (item: (typeof NAV)[number]) => ('hash' in item ? '/#how-it-works' : item.to);

function UserMenu() {
  const { user, logout } = useAuth();
  const navigate = useNavigate();
  if (!user) return null;
  const initials = user.full_name
    .split(/\s+/)
    .slice(0, 2)
    .map((p) => p[0]?.toUpperCase())
    .join('');
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon" aria-label={`Account menu for ${user.full_name}`}>
          <span className="grid size-9 place-items-center rounded-full bg-secondary text-sm font-semibold text-secondary-foreground">
            {initials || <UserRound aria-hidden="true" />}
          </span>
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuLabel>
          <span className="block font-medium">{user.full_name}</span>
          <span className="block truncate text-xs text-muted-foreground">{user.email}</span>
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        <DropdownMenuItem onSelect={() => navigate('/app')}>
          <LayoutDashboard aria-hidden="true" /> Dashboard
        </DropdownMenuItem>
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

export function SiteHeader() {
  const { status } = useAuth();
  const [open, setOpen] = useState(false);
  const linkClass = ({ isActive }: { isActive: boolean }) =>
    cn(
      'inline-flex min-h-touch items-center rounded-md px-3 text-sm font-medium transition-colors duration-fast hover:text-primary',
      isActive ? 'text-primary' : 'text-muted-foreground',
    );

  return (
    <header className="sticky top-0 z-header border-b bg-background/85 backdrop-blur supports-[backdrop-filter]:bg-background/70">
      <div className="container flex h-16 items-center gap-4">
        <Link to="/" className="rounded-md" aria-label="ChargeSpot home">
          <Logo />
        </Link>

        <nav aria-label="Main" className="ml-4 hidden lg:block">
          <ul className="flex items-center gap-1">
            {NAV.map((item) => (
              <li key={item.to}>
                {'hash' in item ? (
                  <Link to={navHref(item)} className={linkClass({ isActive: false })}>
                    {item.label}
                  </Link>
                ) : (
                  <NavLink to={item.to} className={linkClass}>
                    {item.label}
                  </NavLink>
                )}
              </li>
            ))}
          </ul>
        </nav>

        <div className="ml-auto flex items-center gap-2">
          <ThemeToggle className="hidden md:inline-flex" />
          {status === 'authenticated' ? (
            <>
              <Button asChild className="hidden sm:inline-flex">
                <Link to="/app">Open app</Link>
              </Button>
              <UserMenu />
            </>
          ) : status === 'anonymous' ? (
            <>
              <Button asChild variant="ghost" className="hidden sm:inline-flex">
                <Link to="/login">Sign in</Link>
              </Button>
              <Button asChild className="hidden sm:inline-flex">
                <Link to="/register">Create account</Link>
              </Button>
            </>
          ) : (
            <span className="hidden h-11 w-40 sm:block" aria-hidden="true" />
          )}

          <Sheet open={open} onOpenChange={setOpen}>
            <SheetTrigger asChild>
              <Button variant="ghost" size="icon" className="lg:hidden" aria-label="Open menu">
                <Menu className="!size-6" aria-hidden="true" />
              </Button>
            </SheetTrigger>
            <SheetContent side="right" aria-describedby={undefined}>
              <SheetTitle className="sr-only">Menu</SheetTitle>
              <SheetDescription className="sr-only">Site navigation</SheetDescription>
              <Logo />
              <nav aria-label="Mobile">
                <ul className="flex flex-col gap-1">
                  {NAV.map((item) => (
                    <li key={item.to}>
                      <Link
                        to={navHref(item)}
                        onClick={() => setOpen(false)}
                        className="flex min-h-touch items-center rounded-md px-3 font-medium transition-colors duration-fast hover:bg-accent"
                      >
                        {item.label}
                      </Link>
                    </li>
                  ))}
                </ul>
              </nav>
              <div className="mt-auto grid gap-3">
                {status === 'authenticated' ? (
                  <Button asChild onClick={() => setOpen(false)}>
                    <Link to="/app">Open app</Link>
                  </Button>
                ) : (
                  <>
                    <Button asChild onClick={() => setOpen(false)}>
                      <Link to="/register">Create account</Link>
                    </Button>
                    <Button asChild variant="outline" onClick={() => setOpen(false)}>
                      <Link to="/login">Sign in</Link>
                    </Button>
                  </>
                )}
                <div className="flex items-center justify-between rounded-md border p-2 pl-3">
                  <span className="text-sm text-muted-foreground">Theme</span>
                  <ThemeToggle />
                </div>
              </div>
            </SheetContent>
          </Sheet>
        </div>
      </div>
    </header>
  );
}
