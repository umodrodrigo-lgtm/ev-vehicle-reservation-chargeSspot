import type { DayHours, OpeningHours } from './types';

/** All times are stored in UTC and shown in Sri Lanka time. */
export const TZ = 'Asia/Colombo';

export const DAYS = [
  ['mon', 'Monday'],
  ['tue', 'Tuesday'],
  ['wed', 'Wednesday'],
  ['thu', 'Thursday'],
  ['fri', 'Friday'],
  ['sat', 'Saturday'],
  ['sun', 'Sunday'],
] as const;
export type DayKey = (typeof DAYS)[number][0];

export function todayKey(now = new Date()): DayKey {
  const wd = new Intl.DateTimeFormat('en-US', { timeZone: TZ, weekday: 'short' }).format(now).toLowerCase();
  return wd.slice(0, 3) as DayKey;
}

export function formatDistance(m: number | null | undefined) {
  if (m == null) return null;
  return m < 1000 ? `${Math.round(m / 10) * 10} m` : `${(m / 1000).toFixed(m < 10_000 ? 1 : 0)} km`;
}

export const formatKw = (kw: number) => `${Number.isInteger(kw) ? kw : kw.toFixed(1)} kW`;

const fmt12 = (hhmm: string) => {
  const [h, m] = hhmm.split(':').map(Number);
  if (h === 24 || (h === 0 && m === 0 && hhmm === '24:00')) return 'midnight';
  const suffix = h >= 12 ? 'pm' : 'am';
  const hr = h % 12 === 0 ? 12 : h % 12;
  return m ? `${hr}:${String(m).padStart(2, '0')} ${suffix}` : `${hr} ${suffix}`;
};

export function formatDayHours(ranges: DayHours[] | undefined) {
  if (!ranges || ranges.length === 0) return 'Closed';
  if (ranges.length === 1 && ranges[0].open === '00:00' && ranges[0].close === '24:00') return 'Open 24 hours';
  return ranges.map((r) => `${fmt12(r.open)} – ${fmt12(r.close)}`).join(', ');
}

export function is24x7(h: OpeningHours) {
  return DAYS.every(([k]) => formatDayHours(h[k]) === 'Open 24 hours');
}

/** Short label for cards: "Open 24/7", or today's hours. */
export function hoursSummary(h: OpeningHours) {
  if (is24x7(h)) return 'Open 24/7';
  return `Today: ${formatDayHours(h[todayKey()])}`;
}

export function formatDateTime(iso: string, opts: Intl.DateTimeFormatOptions = { dateStyle: 'medium', timeStyle: 'short' }) {
  return new Intl.DateTimeFormat('en-LK', { timeZone: TZ, ...opts }).format(new Date(iso));
}

export const AMENITY_LABELS: Record<string, string> = {
  cafe: 'Café',
  convenience_store: 'Convenience store',
  food: 'Food',
  parking: 'Parking',
  restroom: 'Restrooms',
  shopping: 'Shopping',
  wifi: 'Wi-Fi',
};

export const CONNECTOR_INFO: Record<string, { label: string; current: 'AC' | 'DC'; blurb: string }> = {
  TYPE2: { label: 'Type 2', current: 'AC', blurb: 'The everyday AC plug for most European and Chinese EVs. Up to 22 kW.' },
  CCS2: { label: 'CCS2', current: 'DC', blurb: 'DC fast charging for BYD, MG, Hyundai, Kia, Tesla and most new EVs.' },
  CHADEMO: { label: 'CHAdeMO', current: 'DC', blurb: 'DC fast charging for the Nissan Leaf and other Japanese imports.' },
  GBT: { label: 'GB/T', current: 'DC', blurb: 'Chinese national standard, found on some imported Chinese-market EVs.' },
};

export const connectorLabel = (code: string) => CONNECTOR_INFO[code]?.label ?? code;

/** OpenStreetMap directions to a point (no Google Maps). */
export const osmDirectionsUrl = (lat: number, lng: number) =>
  `https://www.openstreetmap.org/directions?engine=fossgis_osrm_car&route=%3B${lat}%2C${lng}#map=15/${lat}/${lng}`;

/** "45 min", "1 h", "2 h 15 min". */
export function formatDuration(minutes: number) {
  const m = Math.round(minutes);
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  const rest = m % 60;
  return rest ? `${h} h ${rest} min` : `${h} h`;
}

/** "10:30 am" in Sri Lanka time. */
export const formatClock = (iso: string) =>
  new Intl.DateTimeFormat('en-LK', { timeZone: TZ, hour: 'numeric', minute: '2-digit', hour12: true })
    .format(new Date(iso))
    .toLowerCase();

/** "Mon, 15 Dec". */
export const formatDay = (iso: string) =>
  new Intl.DateTimeFormat('en-GB', { timeZone: TZ, weekday: 'short', day: 'numeric', month: 'short' }).format(new Date(iso));

/** "10:30 am – 11:30 am", adding the end date when a booking runs past midnight. */
export function formatClockRange(start: string, end: string) {
  const sameDay = localDateKey(new Date(start)) === localDateKey(new Date(end));
  return `${formatClock(start)} – ${sameDay ? formatClock(end) : `${formatDay(end)}, ${formatClock(end)}`}`;
}

/** YYYY-MM-DD of `d` in Sri Lanka time. */
export const localDateKey = (d: Date) =>
  new Intl.DateTimeFormat('en-CA', { timeZone: TZ, year: 'numeric', month: '2-digit', day: '2-digit' }).format(d);

/** Adds whole days to a YYYY-MM-DD key (calendar arithmetic, independent of the browser's zone). */
export function addDaysKey(key: string, days: number) {
  const [y, m, d] = key.split('-').map(Number);
  const t = new Date(Date.UTC(y, m - 1, d + days));
  return t.toISOString().slice(0, 10);
}

/** Hour of day (0–23) of `iso` in Sri Lanka time. */
export const localHour = (iso: string) =>
  Number(new Intl.DateTimeFormat('en-GB', { timeZone: TZ, hour: 'numeric', hourCycle: 'h23' }).format(new Date(iso)));
