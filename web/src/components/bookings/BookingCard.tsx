import { Card } from '@chargespot/ui';
import { Car, ChevronRight, Plug, PlugZap } from 'lucide-react';
import { Link } from 'react-router-dom';
import { TZ, formatClockRange, formatDuration, formatKw } from '@/lib/format';
import type { Reservation } from '@/lib/types';
import { BookingStatusBadge } from './BookingStatusBadge';

function DateBlock({ iso }: { iso: string }) {
  const d = new Date(iso);
  const part = (o: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat('en-GB', { timeZone: TZ, ...o }).format(d);
  return (
    <div className="grid w-14 shrink-0 place-items-center rounded-lg bg-secondary py-2 text-secondary-foreground" aria-hidden="true">
      <span className="text-xs font-semibold uppercase">{part({ month: 'short' })}</span>
      <span className="text-2xl font-bold leading-none tabular-nums">{part({ day: 'numeric' })}</span>
      <span className="text-xs">{part({ weekday: 'short' })}</span>
    </div>
  );
}

export function BookingCard({ r }: { r: Reservation }) {
  const Icon = r.charger.current_type === 'DC' ? PlugZap : Plug;
  const ended = new Date(r.end_time) <= new Date();
  const when = new Intl.DateTimeFormat('en-GB', { timeZone: TZ, weekday: 'long', day: 'numeric', month: 'long' }).format(new Date(r.start_time));
  return (
    <li>
      <Link to={`/app/bookings/${r.id}`} className="group block rounded-lg">
        <Card className="flex items-center gap-4 p-4 transition-colors duration-fast group-hover:border-primary/50">
          <DateBlock iso={r.start_time} />
          <div className="min-w-0 flex-1">
            <p className="truncate font-semibold">
              <span className="sr-only">{when}, </span>
              {r.station.name}
            </p>
            <p className="text-sm tabular-nums">
              {formatClockRange(r.start_time, r.end_time)}
              <span className="text-muted-foreground"> · {formatDuration(r.duration_minutes)}</span>
            </p>
            <p className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted-foreground">
              <span className="inline-flex items-center gap-1">
                <Icon className="size-3.5" aria-hidden="true" />
                {r.charger.label} · {r.connector.name} · <span className="tabular-nums">{formatKw(r.effective_power_kw)}</span>
              </span>
              <span className="inline-flex items-center gap-1">
                <Car className="size-3.5" aria-hidden="true" />
                {r.vehicle.name}
              </span>
              <span className="font-mono">{r.code}</span>
            </p>
          </div>
          <div className="flex shrink-0 flex-col items-end gap-2">
            <BookingStatusBadge status={r.status} ended={ended} />
            <ChevronRight className="size-5 text-muted-foreground" aria-hidden="true" />
          </div>
        </Card>
      </Link>
    </li>
  );
}
