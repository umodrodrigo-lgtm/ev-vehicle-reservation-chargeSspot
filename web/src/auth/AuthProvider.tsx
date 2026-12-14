import { useQueryClient } from '@tanstack/react-query';
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { api, onSessionChange, refreshSession, setSession } from '@/lib/api';
import type { Session, User } from '@/lib/types';

type Status = 'loading' | 'authenticated' | 'anonymous';

export interface RegisterInput {
  full_name: string;
  email: string;
  phone?: string;
  password: string;
}

interface AuthContextValue {
  status: Status;
  user: User | null;
  login: (identifier: string, password: string) => Promise<User>;
  register: (input: RegisterInput) => Promise<User>;
  logout: () => Promise<void>;
  /** Replace the cached user after a profile update (the session itself is unchanged). */
  updateUser: (u: User) => void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const qc = useQueryClient();
  const [user, setUser] = useState<User | null>(null);
  const [status, setStatus] = useState<Status>('loading');

  useEffect(() => {
    const off = onSessionChange((s) => {
      setUser(s?.user ?? null);
      setStatus(s ? 'authenticated' : 'anonymous');
    });
    // Restore the session from the HttpOnly refresh cookie (single-flight, so StrictMode's
    // double effect can't rotate the token twice).
    refreshSession().catch(() => undefined);
    return () => {
      off();
    };
  }, []);

  const login = useCallback(async (identifier: string, password: string) => {
    const { data } = await api.post<Session>('/auth/login', { identifier, password, scope: 'web' });
    setSession(data);
    return data.user;
  }, []);

  const register = useCallback(async (input: RegisterInput) => {
    const { data } = await api.post<Session>('/auth/register', { ...input, phone: input.phone || undefined });
    setSession(data);
    return data.user;
  }, []);

  const logout = useCallback(async () => {
    try {
      await api.post('/auth/logout', {});
    } finally {
      setSession(null);
      qc.clear();
    }
  }, [qc]);

  const updateUser = useCallback((u: User) => setUser(u), []);

  const value = useMemo(
    () => ({ status, user, login, register, logout, updateUser }),
    [status, user, login, register, logout, updateUser],
  );
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth() {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error('useAuth must be used inside <AuthProvider>');
  return ctx;
}

/** Only allow same-site relative redirects after login (no open redirects). */
export function safeNext(next: string | null | undefined, fallback = '/app') {
  return next && next.startsWith('/') && !next.startsWith('//') && !next.includes('\\') ? next : fallback;
}
