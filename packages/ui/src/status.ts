import { BatteryCharging, CalendarClock, CircleCheck, Unplug, Wrench, type LucideIcon } from 'lucide-react';

export type ChargerStatus = 'available' | 'reserved' | 'charging' | 'maintenance' | 'offline';

export interface StatusMeta {
  label: string;
  icon: LucideIcon;
  /** Tailwind classes for text + tinted background (contrast verified in MASTER.md). */
  badgeClass: string;
  /** Tailwind class for solid fills such as map markers and dots. */
  fillClass: string;
  /** CSS variable name, for non-Tailwind consumers (Leaflet divIcon, Recharts). */
  cssVar: string;
}

export const CHARGER_STATUS: Record<ChargerStatus, StatusMeta> = {
  available: {
    label: 'Available',
    icon: CircleCheck,
    badgeClass: 'bg-status-available-bg text-status-available',
    fillClass: 'bg-status-available',
    cssVar: '--status-available',
  },
  reserved: {
    label: 'Reserved',
    icon: CalendarClock,
    badgeClass: 'bg-status-reserved-bg text-status-reserved',
    fillClass: 'bg-status-reserved',
    cssVar: '--status-reserved',
  },
  charging: {
    label: 'Charging',
    icon: BatteryCharging,
    badgeClass: 'bg-status-charging-bg text-status-charging',
    fillClass: 'bg-status-charging',
    cssVar: '--status-charging',
  },
  maintenance: {
    label: 'Maintenance',
    icon: Wrench,
    badgeClass: 'bg-status-maintenance-bg text-status-maintenance',
    fillClass: 'bg-status-maintenance',
    cssVar: '--status-maintenance',
  },
  offline: {
    label: 'Offline',
    icon: Unplug,
    badgeClass: 'bg-status-offline-bg text-status-offline',
    fillClass: 'bg-status-offline',
    cssVar: '--status-offline',
  },
};
