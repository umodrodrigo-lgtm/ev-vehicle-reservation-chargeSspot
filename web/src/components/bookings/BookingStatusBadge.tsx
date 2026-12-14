import { cn } from '@chargespot/ui';
import { Ban, BatteryCharging, CircleCheck, CircleSlash, Clock, Flag, type LucideIcon } from 'lucide-react';
import type { ReservationStatus } from '@/lib/types';

const META: Record<ReservationStatus, { label: string; icon: LucideIcon; className: string }> = {
  pending: { label: 'Awaiting confirmation', icon: Clock, className: 'bg-status-reserved-bg text-status-reserved' },
  confirmed: { label: 'Confirmed', icon: CircleCheck, className: 'bg-status-available-bg text-status-available' },
  checked_in: { label: 'Charging', icon: BatteryCharging, className: 'bg-status-charging-bg text-status-charging' },
  completed: { label: 'Completed', icon: Flag, className: 'bg-muted text-muted-foreground' },
  cancelled: { label: 'Cancelled', icon: Ban, className: 'bg-muted text-muted-foreground' },
  no_show: { label: 'Missed', icon: CircleSlash, className: 'bg-status-offline-bg text-status-offline' },
};

/** Booking status pill: icon + label + color, never color alone. */
export function BookingStatusBadge({ status, ended, className }: { status: ReservationStatus; ended?: boolean; className?: string }) {
  // A confirmed booking whose time has passed is awaiting no-show processing; call it what the user sees.
  const meta = status === 'confirmed' && ended ? { ...META.confirmed, label: 'Ended' } : META[status];
  const Icon = meta.icon;
  return (
    <span className={cn('inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-2.5 py-1 text-xs font-medium', meta.className, className)}>
      <Icon className="size-3.5 shrink-0" aria-hidden="true" strokeWidth={2.25} />
      {meta.label}
    </span>
  );
}
