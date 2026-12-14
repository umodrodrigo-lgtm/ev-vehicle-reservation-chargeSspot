import { cn } from '../lib/cn';
import { CHARGER_STATUS, type ChargerStatus } from '../status';

interface StatusBadgeProps {
  status: ChargerStatus;
  className?: string;
  /** Override the visible label (e.g. "2 of 4 available"). */
  label?: string;
}

/** Charger status pill: icon + text + color, so status never relies on color alone. */
export function StatusBadge({ status, className, label }: StatusBadgeProps) {
  const meta = CHARGER_STATUS[status];
  const Icon = meta.icon;
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-2.5 py-1 text-xs font-medium',
        meta.badgeClass,
        className,
      )}
    >
      <Icon className="size-3.5 shrink-0" aria-hidden="true" strokeWidth={2.25} />
      {label ?? meta.label}
    </span>
  );
}
