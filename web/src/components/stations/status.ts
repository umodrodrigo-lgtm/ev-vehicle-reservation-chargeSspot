import type { ChargerStatus } from '@chargespot/ui';
import type { StationSummary } from '@/lib/types';

/**
 * Station-level marker state, derived from its chargers. Uses the shared status scale so
 * map pins, list badges and the legend agree: free charger → Available, open but all
 * chargers in use/reserved → Busy, closed or no usable charger → Closed/Unavailable.
 */
export interface StationState {
  status: ChargerStatus;
  label: string;
}

export function stationState(s: Pick<StationSummary, 'chargers_available' | 'chargers_total' | 'is_open_now'>): StationState {
  if (!s.is_open_now) return { status: 'maintenance', label: 'Closed now' };
  if (s.chargers_available > 0)
    return { status: 'available', label: `${s.chargers_available} of ${s.chargers_total} available` };
  return { status: 'reserved', label: 'All chargers busy' };
}

export const LEGEND: { status: ChargerStatus; label: string }[] = [
  { status: 'available', label: 'Charger free' },
  { status: 'reserved', label: 'All busy' },
  { status: 'maintenance', label: 'Closed' },
];
