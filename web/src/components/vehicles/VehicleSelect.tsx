import { NativeSelect, cn } from '@chargespot/ui';
import { Car } from 'lucide-react';
import { useId } from 'react';
import { Link } from 'react-router-dom';
import { useActiveVehicle } from '@/app/ActiveVehicle';
import { vehicleName } from './vehicle';

/** Picks the car used for compatibility. Shows an "add a car" link when the user has none. */
export function VehicleSelect({ className, compact }: { className?: string; compact?: boolean }) {
  const { vehicles, active, setActiveId, isLoading } = useActiveVehicle();
  const id = useId();
  if (isLoading) return <div className={cn('h-11 w-48 animate-pulse rounded-md bg-muted', className)} aria-hidden="true" />;
  if (!vehicles.length) {
    return (
      <Link
        to="/app/vehicles/new"
        className={cn(
          'inline-flex h-11 items-center gap-2 rounded-md border border-dashed border-primary/60 px-3 text-sm font-medium text-primary transition-colors duration-fast hover:bg-secondary',
          className,
        )}
      >
        <Car className="size-4" aria-hidden="true" /> Add your car
      </Link>
    );
  }
  return (
    <div className={cn('relative', className)}>
      <label htmlFor={id} className={compact ? 'sr-only' : 'mb-2 block text-sm font-medium'}>
        Your car
      </label>
      <Car className={cn('pointer-events-none absolute left-3 z-[1] size-4 text-muted-foreground', compact ? 'top-3.5' : 'bottom-3.5')} aria-hidden="true" />
      <NativeSelect id={id} value={active?.id ?? ''} onChange={(e) => setActiveId(e.target.value)} className="pl-9">
        {vehicles.map((v) => (
          <option key={v.id} value={v.id}>
            {vehicleName(v)}
            {v.plate_no ? ` (${v.plate_no})` : ''}
          </option>
        ))}
      </NativeSelect>
    </div>
  );
}
