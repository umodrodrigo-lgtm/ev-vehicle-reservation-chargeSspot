import { Navigate, Outlet, useLocation, useSearchParams } from 'react-router-dom';
import { PageSpinner } from '@/components/common/States';
import { safeNext, useAuth } from './AuthProvider';

export function RequireAuth() {
  const { status } = useAuth();
  const loc = useLocation();
  if (status === 'loading') return <PageSpinner label="Checking your session" />;
  if (status === 'anonymous') {
    const next = encodeURIComponent(loc.pathname + loc.search);
    return <Navigate to={`/login?next=${next}`} replace />;
  }
  return <Outlet />;
}

/** Signed-in users visiting /login or /register go straight to the app. */
export function GuestOnly() {
  const { status } = useAuth();
  const [params] = useSearchParams();
  if (status === 'loading') return <PageSpinner label="Checking your session" />;
  // Also covers the moment right after a successful sign-in: honour ?next= so the
  // user lands where they were heading (e.g. booking a specific station).
  if (status === 'authenticated') return <Navigate to={safeNext(params.get('next'))} replace />;
  return <Outlet />;
}
