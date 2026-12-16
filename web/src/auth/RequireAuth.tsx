import { Navigate, Outlet, useLocation, useSearchParams } from 'react-router-dom';
import { PageSpinner } from '@/components/common/States';
import type { User } from '@/lib/types';
import { safeNext, useAuth } from './AuthProvider';

export const VERIFY_PHONE_PATH = '/app/verify-phone';

/** Client accounts must verify their mobile number before using the app (admins are exempt). */
export const needsPhoneVerification = (u: User | null) => !!u && u.role !== 'admin' && !u.phone_verified_at;

export function RequireAuth() {
  const { status, user } = useAuth();
  const loc = useLocation();
  if (status === 'loading') return <PageSpinner label="Checking your session" />;
  const next = encodeURIComponent(loc.pathname + loc.search);
  if (status === 'anonymous') return <Navigate to={`/login?next=${next}`} replace />;
  if (needsPhoneVerification(user) && loc.pathname !== VERIFY_PHONE_PATH) {
    return <Navigate to={`${VERIFY_PHONE_PATH}?next=${next}`} replace />;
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
