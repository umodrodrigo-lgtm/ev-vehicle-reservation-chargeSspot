import type { Reservation } from './types';

const stamp = (iso: string) => new Date(iso).toISOString().replace(/[-:]/g, '').replace(/\.\d{3}/, '');
const esc = (s: string) => s.replace(/\\/g, '\\\\').replace(/;/g, '\\;').replace(/,/g, '\\,').replace(/\n/g, '\\n');

/** Downloads an .ics file so the booking can be added to any calendar app. */
export function downloadIcs(r: Reservation) {
  const lines = [
    'BEGIN:VCALENDAR',
    'VERSION:2.0',
    'PRODID:-//ChargeSpot//Booking//EN',
    'CALSCALE:GREGORIAN',
    'BEGIN:VEVENT',
    `UID:${r.id}@chargespot`,
    `DTSTAMP:${stamp(new Date().toISOString())}`,
    `DTSTART:${stamp(r.start_time)}`,
    `DTEND:${stamp(r.end_time)}`,
    `SUMMARY:${esc(`EV charging · ${r.station.name}`)}`,
    `LOCATION:${esc(r.station.address)}`,
    `DESCRIPTION:${esc(`Booking ${r.code}, charger ${r.charger.label} (${r.connector.name}).\nOpen ChargeSpot for your check-in PIN.`)}`,
    `URL:${window.location.origin}/app/bookings/${r.id}`,
    'BEGIN:VALARM',
    'TRIGGER:-PT30M',
    'ACTION:DISPLAY',
    'DESCRIPTION:EV charging booking in 30 minutes',
    'END:VALARM',
    'END:VEVENT',
    'END:VCALENDAR',
  ];
  const blob = new Blob([lines.join('\r\n')], { type: 'text/calendar;charset=utf-8' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = `chargespot-${r.code}.ics`;
  a.click();
  URL.revokeObjectURL(url);
}
