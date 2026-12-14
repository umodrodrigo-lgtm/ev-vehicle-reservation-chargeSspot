import { Badge } from '@chargespot/ui';
import { connectorLabel, formatKw } from '@/lib/format';
import type { Variant } from '@/lib/types';

/** Auto-filled vehicle specs (never typed by the user). */
export function SpecGrid({ v, className }: { v: Variant; className?: string }) {
  const items: [string, string][] = [
    ['Battery', `${v.battery_capacity_kwh} kWh (${v.usable_battery_kwh} usable)`],
    ['AC charging', `up to ${formatKw(v.max_ac_power_kw)}`],
    ['DC fast charging', v.max_dc_power_kw ? `up to ${formatKw(v.max_dc_power_kw)}` : 'Not supported'],
    ['Range', `${v.range_km} km (claimed)`],
  ];
  return (
    <div className={className}>
      <dl className="grid grid-cols-2 gap-x-4 gap-y-3 text-sm">
        {items.map(([k, val]) => (
          <div key={k}>
            <dt className="text-muted-foreground">{k}</dt>
            <dd className="font-medium tabular-nums">{val}</dd>
          </div>
        ))}
      </dl>
      <div className="mt-3">
        <p className="text-sm text-muted-foreground">Connectors</p>
        <ul className="mt-1 flex flex-wrap gap-1.5">
          {v.connectors.map((c) => (
            <li key={c}>
              <Badge className="border-primary/30 bg-secondary text-secondary-foreground">{connectorLabel(c)}</Badge>
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
