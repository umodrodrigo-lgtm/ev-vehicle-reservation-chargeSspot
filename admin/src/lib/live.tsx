import { useQueryClient, type QueryClient } from '@tanstack/react-query';
import { createContext, useContext, useEffect, useState, type ReactNode } from 'react';
import { getAccessToken, onSessionChange } from './api';
import type { ChargingSession, LiveSession } from './types';

/**
 * The admin feed over the WebSocket: charger status, booking changes, live session progress
 * and activity (check-ins, new reports). Events refresh the affected queries.
 */

type LiveEvent =
  | { type: 'charger.status'; data: { charger_id?: string; station_id?: string } }
  | { type: 'reservation.updated'; data: { id: string; status: string } }
  | { type: 'session.progress'; data: ChargingSession }
  | { type: 'admin.activity'; data: { kind: string } }
  | { type: string; data?: unknown };

const LiveContext = createContext(false);
export const useLiveConnected = () => useContext(LiveContext);

function apply(qc: QueryClient, ev: LiveEvent) {
  switch (ev.type) {
    case 'charger.status':
      qc.invalidateQueries({ queryKey: ['stations'] });
      qc.invalidateQueries({ queryKey: ['station'] });
      qc.invalidateQueries({ queryKey: ['dashboard'] });
      break;
    case 'reservation.updated': {
      const { id } = ev.data as { id: string };
      qc.invalidateQueries({ queryKey: ['bookings'] });
      qc.invalidateQueries({ queryKey: ['booking', id] });
      qc.invalidateQueries({ queryKey: ['sessions'] });
      qc.invalidateQueries({ queryKey: ['dashboard'] });
      break;
    }
    case 'session.progress': {
      const s = ev.data as ChargingSession;
      qc.setQueryData<LiveSession[]>(['sessions'], (list) => list?.map((x) => (x.id === s.id ? { ...x, ...s } : x)));
      qc.setQueryData<{ session?: ChargingSession }>(['booking', s.reservation_id], (b) => (b ? { ...b, session: s } : b));
      break;
    }
    case 'phone.call':
      qc.invalidateQueries({ queryKey: ['phone-verifications'] });
      qc.invalidateQueries({ queryKey: ['users'] });
      qc.invalidateQueries({ queryKey: ['user'] });
      break;
    case 'admin.activity': {
      const { kind } = ev.data as { kind: string };
      qc.invalidateQueries({ queryKey: ['dashboard'] });
      if (kind === 'report') qc.invalidateQueries({ queryKey: ['reports'] });
      if (kind === 'checked_in') qc.invalidateQueries({ queryKey: ['sessions'] });
      break;
    }
  }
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
      const token = getAccessToken();
      if (ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify(token ? { type: 'auth', token } : { type: 'logout' }));
    };
    const connect = () => {
      ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/ws`);
      ws.onopen = () => {
        retry = 0;
        setConnected(true);
        sendAuth();
        if (everOpened) qc.invalidateQueries();
        everOpened = true;
      };
      ws.onmessage = (m) => {
        try {
          apply(qc, JSON.parse(m.data as string) as LiveEvent);
        } catch {
          /* ignore */
        }
      };
      ws.onclose = () => {
        setConnected(false);
        if (!stopped) timer = setTimeout(connect, Math.min(30_000, 1000 * 2 ** retry++) + Math.random() * 500);
      };
    };
    connect();
    const off = onSessionChange(sendAuth);
    return () => {
      stopped = true;
      clearTimeout(timer);
      off();
      ws?.close();
    };
  }, [qc]);

  return <LiveContext.Provider value={connected}>{children}</LiveContext.Provider>;
}
