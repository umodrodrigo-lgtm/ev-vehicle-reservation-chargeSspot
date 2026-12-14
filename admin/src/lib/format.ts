import type { DayHours, DayKey } from './types';

/** All times are stored in UTC and shown in Sri Lanka time. */
export const TZ = 'Asia/Colombo';

export const DAYS: [DayKey, string][] = [
  ['mon', 'Monday'],
  ['tue', 'Tuesday'],
  ['wed', 'Wednesday'],
  ['thu', 'Thursday'],
  ['fri', 'Friday'],
  ['sat', 'Saturday'],
  ['sun', 'Sunday'],
];

export const formatKw = (kw: number) => `${Number.isInteger(kw) ? kw : kw.toFixed(1)} kW`;
export const formatKwh = (kwh: number) => `${kwh >= 100 ? Math.round(kwh).toLocaleString('en-LK') : kwh.toFixed(1)} kWh`;
export const formatNumber = (n: number) => n.toLocaleString('en-LK');

export function formatDateTime(iso: string, opts: Intl.DateTimeFormatOptions = { dateStyle: 'medium', timeStyle: 'short' }) {
  return new Intl.DateTimeFormat('en-LK', { timeZone: TZ, ...opts }).format(new Date(iso));
}

export const formatClock = (iso: string) =>
  new Intl.DateTimeFormat('en-LK', { timeZone: TZ, hour: 'numeric', minute: '2-digit', hour12: true }).format(new Date(iso)).toLowerCase();

export const formatDay = (iso: string) =>
  new Intl.DateTimeFormat('en-GB', { timeZone: TZ, weekday: 'short', day: 'numeric', month: 'short' }).format(new Date(iso));

/** "Mon 15 Dec, 10:30 am – 11:30 am". */
export const formatSlot = (start: string, end: string) => `${formatDay(start)}, ${formatClock(start)} – ${formatClock(end)}`;

/** "3 min ago", "2 h ago", or a date. */
export function timeAgo(iso: string) {
  const s = (Date.now() - new Date(iso).getTime()) / 1000;
  if (s < 60) return 'just now';
  if (s < 3600) return `${Math.floor(s / 60)} min ago`;
  if (s < 86_400) return `${Math.floor(s / 3600)} h ago`;
  if (s < 7 * 86_400) return `${Math.floor(s / 86_400)} d ago`;
  return formatDateTime(iso, { dateStyle: 'medium' });
}

/** YYYY-MM-DD of `d` in Sri Lanka time. */
export const localDateKey = (d: Date) =>
  new Intl.DateTimeFormat('en-CA', { timeZone: TZ, year: 'numeric', month: '2-digit', day: '2-digit' }).format(d);

/** A `datetime-local` value (Sri Lanka time) for an ISO instant. */
export function toLocalInput(iso: string) {
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone: TZ, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).formatToParts(new Date(iso));
  const g = (t: string) => parts.find((p) => p.type === t)?.value ?? '00';
  return `${g('year')}-${g('month')}-${g('day')}T${g('hour')}:${g('minute')}`;
}

/** Sri Lanka is UTC+5:30 all year (no DST), so a local input converts with a fixed offset. */
export const fromLocalInput = (v: string) => new Date(`${v}:00+05:30`).toISOString();

export const AMENITIES: Record<string, string> = {
  parking: 'Parking',
  restroom: 'Restrooms',
  cafe: 'Café',
  food: 'Food',
  wifi: 'Wi-Fi',
  shopping: 'Shopping',
  convenience_store: 'Convenience store',
};

export const CONNECTORS: { code: string; label: string; current: 'AC' | 'DC' }[] = [
  { code: 'TYPE2', label: 'Type 2', current: 'AC' },
  { code: 'CCS2', label: 'CCS2', current: 'DC' },
  { code: 'CHADEMO', label: 'CHAdeMO', current: 'DC' },
  { code: 'GBT', label: 'GB/T', current: 'DC' },
];
export const connectorLabel = (code: string) => CONNECTORS.find((c) => c.code === code)?.label ?? code;

export function formatDayHours(ranges: DayHours[] | undefined) {
  if (!ranges || ranges.length === 0) return 'Closed';
  if (ranges.length === 1 && ranges[0].open === '00:00' && ranges[0].close === '24:00') return '24 hours';
  return ranges.map((r) => `${r.open}–${r.close}`).join(', ');
}

export const ISSUE_LABELS: Record<string, string> = {
  charger_fault: 'Charger not working',
  connector_damaged: 'Damaged plug or cable',
  bay_blocked: 'Bay blocked',
  safety: 'Safety concern',
  wrong_info: 'Wrong information',
  other: 'Other',
};

export const END_REASON: Record<string, string> = {
  target_reached: 'Target reached',
  time_up: 'Booking ended',
  user_stopped: 'Stopped by driver',
  admin_stopped: 'Stopped by admin',
};

export const CHECKIN_METHOD: Record<string, string> = { app: 'In the app', pin: 'PIN on charger', qr: 'QR code', admin: 'By admin' };
