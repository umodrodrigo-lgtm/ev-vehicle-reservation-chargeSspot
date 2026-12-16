import axios, { AxiosError, type InternalAxiosRequestConfig } from 'axios';
import type { Session } from './types';

/** Error envelope from the API: {"error":{"code","message","details"}}. */
export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public details?: Record<string, string>,
    public retryAfter?: number,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

export function toApiError(err: unknown): ApiError {
  if (err instanceof ApiError) return err;
  if (axios.isAxiosError(err)) {
    const e = err as AxiosError<{ error?: { code: string; message: string; details?: Record<string, string> } }>;
    const body = e.response?.data?.error;
    const retry = Number(e.response?.headers?.['retry-after']);
    if (body) return new ApiError(e.response!.status, body.code, body.message, body.details, retry || undefined);
    if (!e.response) return new ApiError(0, 'network_error', 'Can’t reach ChargeSpot. Check your connection and try again.');
    return new ApiError(e.response.status, 'http_error', 'Something went wrong. Please try again.');
  }
  return new ApiError(0, 'unknown', 'Something went wrong. Please try again.');
}

/** Same-origin in dev (Vite proxies /api), so the HttpOnly refresh cookie just works. */
export const api = axios.create({ baseURL: '/api/v1', withCredentials: true, timeout: 15_000 });
const bare = axios.create({ baseURL: '/api/v1', withCredentials: true, timeout: 15_000 });

// The access token lives only in memory; the refresh token is an HttpOnly cookie.
let accessToken: string | null = null;
type Listener = (s: Session | null) => void;
const listeners = new Set<Listener>();

export function setSession(s: Session | null) {
  accessToken = s?.access_token ?? null;
  listeners.forEach((l) => l(s));
}
/** The current access token (memory only), for the WebSocket handshake. */
export const getAccessToken = () => accessToken;

export function onSessionChange(l: Listener) {
  listeners.add(l);
  return () => listeners.delete(l);
}

let inflight: Promise<Session> | null = null;

/**
 * Rotate the refresh cookie for a new access token. Single-flight within a tab, and
 * serialised across tabs with the Web Locks API: refresh tokens are single-use, and the
 * server revokes the whole session if an old one is replayed.
 */
export function refreshSession(): Promise<Session> {
  if (inflight) return inflight;
  const run = async () => {
    try {
      const { data } = await bare.post<Session>('/auth/refresh', {});
      setSession(data);
      return data;
    } catch (err) {
      setSession(null);
      throw toApiError(err);
    }
  };
  inflight = (navigator.locks ? navigator.locks.request('chargespot-refresh', run) : run()).finally(() => {
    inflight = null;
  });
  return inflight;
}

api.interceptors.request.use((cfg) => {
  if (accessToken) cfg.headers.Authorization = `Bearer ${accessToken}`;
  return cfg;
});

api.interceptors.response.use(undefined, async (err: AxiosError) => {
  const cfg = err.config as (InternalAxiosRequestConfig & { _retried?: boolean }) | undefined;
  // Session endpoints never retry; the phone-verification routes are ordinary signed-in calls.
  const isAuthCall = cfg?.url?.startsWith('/auth/') && !cfg.url.startsWith('/auth/phone/');
  if (err.response?.status === 401 && cfg && !cfg._retried && !isAuthCall && accessToken) {
    cfg._retried = true;
    try {
      await refreshSession();
      return api(cfg);
    } catch {
      /* fall through to the original error */
    }
  }
  throw toApiError(err);
});
