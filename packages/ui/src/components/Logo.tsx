import { Zap } from 'lucide-react';
import { cn } from '../lib/cn';

interface LogoProps {
  className?: string;
  /** Show only the mark (an accessible name is still provided). */
  markOnly?: boolean;
  suffix?: string;
}

export function Logo({ className, markOnly, suffix }: LogoProps) {
  return (
    <span className={cn('inline-flex items-center gap-2 font-semibold tracking-tight', className)}>
      <span className="grid size-8 place-items-center rounded-md bg-primary text-primary-foreground" aria-hidden="true">
        <Zap className="size-[18px]" strokeWidth={2.5} />
      </span>
      {markOnly ? (
        <span className="sr-only">ChargeSpot</span>
      ) : (
        <span className="text-lg">
          Charge<span className="text-primary">Spot</span>
          {suffix ? <span className="ml-1.5 text-sm font-medium text-muted-foreground">{suffix}</span> : null}
        </span>
      )}
    </span>
  );
}
