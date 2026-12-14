import { Badge, StatusBadge, cn } from '@chargespot/ui';
import { Clock, Heart, MapPin, PlugZap, Star, Zap } from 'lucide-react';
import { forwardRef } from 'react';
import { Link } from 'react-router-dom';
import { connectorLabel, formatDistance, formatKw, hoursSummary } from '@/lib/format';
import type { StationSummary } from '@/lib/types';
import { stationState } from './status';

interface Props {
  station: StationSummary;
  selected?: boolean;
  onSelect?: () => void;
  href: string;
}

/** List item for a station. The title link is the primary action; the card body selects it on the map. */
export const StationCard = forwardRef<HTMLLIElement, Props>(({ station: s, selected, onSelect, href }, ref) => {
  const st = stationState(s);
  const distance = formatDistance(s.distance_m);
  return (
    <li
      ref={ref}
      className={cn(
        'group relative rounded-lg border bg-card p-4 shadow-sm transition-colors duration-fast ease-standard hover:border-primary/50',
        selected && 'border-primary ring-1 ring-primary',
      )}
    >
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h3 className="text-base font-semibold leading-snug">
            <Link
              to={href}
              className="after:absolute after:inset-0 after:rounded-lg focus-visible:ring-0 after:focus-visible:ring-2 after:focus-visible:ring-ring"
              onFocus={onSelect}
              onMouseEnter={onSelect}
            >
              {s.name}
            </Link>
          </h3>
          <p className="mt-1 flex items-start gap-1.5 text-sm text-muted-foreground">
            <MapPin className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
            <span className="line-clamp-2">
              {s.address}
              {distance ? <span className="font-medium text-foreground"> · {distance}</span> : null}
            </span>
          </p>
        </div>
        <div className="flex shrink-0 flex-col items-end gap-1.5">
          <StatusBadge status={st.status} label={st.label} />
          {s.is_favorite ? (
            <span className="inline-flex items-center gap-1 text-xs text-muted-foreground">
              <Heart className="size-3.5 fill-destructive text-destructive" aria-hidden="true" /> Favorite
            </span>
          ) : null}
        </div>
      </div>

      <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-2 text-sm">
        <span className="inline-flex items-center gap-1.5">
          <Zap className="size-4 text-primary" aria-hidden="true" />
          <span className="tabular-nums">Up to {formatKw(s.max_power_kw)}</span>
        </span>
        <span className="inline-flex items-center gap-1.5 text-muted-foreground">
          <Clock className="size-4" aria-hidden="true" />
          {hoursSummary(s.opening_hours)}
        </span>
        {s.review_count > 0 ? (
          <span className="inline-flex items-center gap-1 text-muted-foreground">
            <Star className="size-4 fill-status-reserved text-status-reserved" aria-hidden="true" />
            <span className="tabular-nums">{s.avg_rating.toFixed(1)}</span>
            <span className="sr-only">out of 5,</span> ({s.review_count})
          </span>
        ) : null}
      </div>

      {s.chargers_compatible != null ? (
        <p
          className={cn(
            'mt-3 inline-flex items-center gap-1.5 text-sm font-medium',
            s.chargers_compatible > 0 ? 'text-status-available' : 'text-muted-foreground',
          )}
        >
          <PlugZap className="size-4" aria-hidden="true" />
          {s.chargers_compatible > 0
            ? `${s.chargers_compatible} ${s.chargers_compatible === 1 ? 'charger fits' : 'chargers fit'} your car`
            : 'No chargers fit your car'}
        </p>
      ) : null}

      <ul className="mt-3 flex flex-wrap gap-1.5" aria-label="Connectors">
        {[s.has_ac && 'AC', s.has_dc && 'DC'].filter(Boolean).map((c) => (
          <li key={c as string}>
            <Badge className="border-transparent bg-secondary text-secondary-foreground">{c}</Badge>
          </li>
        ))}
        {s.connectors.map((c) => (
          <li key={c}>
            <Badge>{connectorLabel(c)}</Badge>
          </li>
        ))}
      </ul>
    </li>
  );
});
StationCard.displayName = 'StationCard';
