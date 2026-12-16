import { useQueryClient, type QueryClient } from '@tanstack/react-query';
import { createContext, useContext, useEffect, useState, type ReactNode } from 'react';
import { getAccessToken, onSessionChange } from './api';
import type { ChargingSession, Reservation } from './types';

/**
 * Live updates over a WebSocket (/ws). Events are hints: each one refreshes the affected
 * queries, so the REST API stays the source of truth. If the socket drops, it reconnects
 * with backoff and refreshes everything it may have missed.
 */

type LiveEvent =
  | { type: 'charger.status'; data: { charger_id?: string; station_id?: string } }
  | { type: 'reservation.updated'; data: { id: string; status: string } }
  | { type: 'session.progress'; data: ChargingSession }
  | { type: 'notification.new'; data: { id: string; type: string; title: string } }
  | { type: 'phone.call'; data: { verification_id: string; call_status: string } }
  | { type: 'hello' | 'auth.ok' | 'auth.error' | 'pong'; data?: unknown };

const LiveContext = createContext(false);

/** True while the live connection is open. */
export const useLiveConnected = () => useContext(LiveContext);

function apply(qc: QueryClient, ev: LiveEvent) {
  switch (ev.type) {
    case 'charger.status':
      for (const key of ['station', 'stations', 'favorites', 'charger', 'availability']) qc.invalidateQueries({ queryKey: [key] });
      break;
    case 'reservation.updated':
      qc.invalidateQueries({ queryKey: ['reservations'] });
      qc.invalidateQueries({ queryKey: ['reservation', ev.data.id] });
      break;
    case 'session.progress':
      qc.setQueryData<Reservation>(['reservation', ev.data.reservation_id], (r) => (r ? { ...r, session: ev.data } : r));
      break;
    case 'notification.new':
      qc.invalidateQueries({ queryKey: ['notifications'] });
      break;
    case 'phone.call':
      qc.invalidateQueries({ queryKey: ['phone-status'] });
      break;
  }
}

function refreshAll(qc: QueryClient) {
  for (const key of ['station', 'stations', 'charger', 'availability', 'reservations', 'reservation', 'notifications'])
    qc.invalidateQueries({ queryKey: [key] });
}

export function LiveProvider({ children }: { children: ReactNode }) {
  const qc = useQueryClient();
  const [connected, setConnected] = useState(false);

  useEffect(() => {
    let ws: WebSocket | null = null;
    let retry = 0;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let stopped = false;
    let everOpened = false;

    const sendAuth = () => {
      if (ws?.readyState !== WebSocket.OPEN) return;
      const token = getAccessToken();
      ws.send(JSON.stringify(token ? { type: 'auth', token } : { type: 'logout' }));
    };

    const connect = () => {
      const url = `${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`;
      ws = new WebSocket(url);
      ws.onopen = () => {
        retry = 0;
        setConnected(true);
        sendAuth();
        if (everOpened) refreshAll(qc); // catch up on anything missed while offline
        everOpened = true;
      };
      ws.onmessage = (m) => {
        try {
          apply(qc, JSON.parse(m.data as string) as LiveEvent);
        } catch {
          /* ignore malformed frames */
        }
      };
      ws.onclose = () => {
        setConnected(false);
        if (stopped) return;
        const delay = Math.min(30_000, 1000 * 2 ** retry++) + Math.random() * 500;
        timer = setTimeout(connect, delay);
      };
    };

    connect();
    // Re-identify whenever the session changes (sign-in, refresh, sign-out).
    const off = onSessionChange(sendAuth);
    const onVisible = () => {
      if (document.visibilityState === 'visible' && ws?.readyState === WebSocket.CLOSED) {
        clearTimeout(timer);
        connect();
      }
    };
    document.addEventListener('visibilitychange', onVisible);
    return () => {
      stopped = true;
      clearTimeout(timer);
      off();
      document.removeEventListener('visibilitychange', onVisible);
      ws?.close();
    };
  }, [qc]);

  return <LiveContext.Provider value={connected}>{children}</LiveContext.Provider>;
}
