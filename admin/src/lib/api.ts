import axios, { AxiosError, type InternalAxiosRequestConfig } from 'axios';
import type { Session } from './types';

/** Error envelope from the API: {"error":{"code","message","details"}}. */
export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public details?: Record<string, unknown>,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

export function toApiError(err: unknown): ApiError {
  if (err instanceof ApiError) return err;
  if (axios.isAxiosError(err)) {
    const e = err as AxiosError<{ error?: { code: string; message: string; details?: Record<string, unknown> } }>;
    const body = e.response?.data?.error;
    if (body) return new ApiError(e.response!.status, body.code, body.message, body.details);
    if (!e.response) return new ApiError(0, 'network_error', 'Can’t reach the ChargeSpot API. Is it running?');
    return new ApiError(e.response.status, 'http_error', 'Something went wrong. Please try again.');
  }
  return new ApiError(0, 'unknown', 'Something went wrong. Please try again.');
}

/** The first field error, else the message: for toasts. */
export function errorText(err: unknown) {
  const e = toApiError(err);
  const first = e.details ? Object.values(e.details).find((v) => typeof v === 'string') : undefined;
  return (first as string | undefined) ?? e.message;
}

/**
 * Admin sessions are separate from the website's: they use scope=admin, which gives them
 * their own refresh cookie (cs_admin_rt) and the admin claims the /admin API requires.
 */
const SCOPE = 'admin';
export const api = axios.create({ baseURL: '/api/v1', withCredentials: true, timeout: 20_000 });
const bare = axios.create({ baseURL: '/api/v1', withCredentials: true, timeout: 20_000 });

let accessToken: string | null = null;
type Listener = (s: Session | null) => void;
const listeners = new Set<Listener>();

export function setSession(s: Session | null) {
  accessToken = s?.access_token ?? null;
  listeners.forEach((l) => l(s));
}
export const getAccessToken = () => accessToken;
export function onSessionChange(l: Listener) {
  listeners.add(l);
  return () => listeners.delete(l);
}

let inflight: Promise<Session> | null = null;

/** Rotate the refresh cookie: single-flight per tab, serialised across tabs (Web Locks). */
export function refreshSession(): Promise<Session> {
  if (inflight) return inflight;
  const run = async () => {
    try {
      const { data } = await bare.post<Session>('/auth/refresh', { scope: SCOPE });
      if (data.user.role !== 'admin') throw new ApiError(403, 'forbidden', 'This account isn’t an admin.');
      setSession(data);
      return data;
    } catch (err) {
      setSession(null);
      throw toApiError(err);
    }
  };
  inflight = (navigator.locks ? navigator.locks.request('chargespot-admin-refresh', run) : run()).finally(() => {
    inflight = null;
  });
  return inflight;
}

export async function login(identifier: string, password: string) {
  const { data } = await bare.post<Session>('/auth/login', { identifier, password, scope: SCOPE }).catch((e) => {
    throw toApiError(e);
  });
  if (data.user.role !== 'admin') {
    await bare.post('/auth/logout', { scope: SCOPE }).catch(() => undefined);
    throw new ApiError(403, 'forbidden', 'This account doesn’t have admin access. Use the ChargeSpot website instead.');
  }
  setSession(data);
  return data.user;
}

export async function logout() {
  try {
    await bare.post('/auth/logout', { scope: SCOPE });
  } finally {
    setSession(null);
  }
}

api.interceptors.request.use((cfg) => {
  if (accessToken) cfg.headers.Authorization = `Bearer ${accessToken}`;
  return cfg;
});

api.interceptors.response.use(undefined, async (err: AxiosError) => {
  const cfg = err.config as (InternalAxiosRequestConfig & { _retried?: boolean }) | undefined;
  if (err.response?.status === 401 && cfg && !cfg._retried && accessToken) {
    cfg._retried = true;
    try {
      await refreshSession();
      return api(cfg);
    } catch {
      /* fall through */
    }
  }
  throw toApiError(err);
});

/** Download a file from the API with the admin's token (e.g. the CSV export). */
export async function download(path: string, params: Record<string, unknown>, fallbackName: string) {
  const res = await api.get<Blob>(path, { params, responseType: 'blob' });
  const cd = String(res.headers['content-disposition'] ?? '');
  const name = /filename="([^"]+)"/.exec(cd)?.[1] ?? fallbackName;
  const url = URL.createObjectURL(res.data);
  const a = Object.assign(document.createElement('a'), { href: url, download: name });
  document.body.append(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
