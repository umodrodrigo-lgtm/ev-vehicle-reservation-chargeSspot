import { useState } from 'react';

export interface Bar {
  key: string;
  label: string; // axis label
  value: number;
  /** Tooltip lines below the headline value. */
  detail?: string[];
}

/**
 * A single-series column chart (one hue, so no legend): thin bars with rounded tops on a
 * recessive baseline, a hover/focus tooltip per bar, and a screen-reader table.
 */
export function BarChart({
  bars,
  title,
  unit,
  labelEvery = 1,
  height = 160,
}: {
  bars: Bar[];
  title: string;
  unit: string;
  labelEvery?: number;
  height?: number;
}) {
  const [active, setActive] = useState<number | null>(null);
  const max = Math.max(1, ...bars.map((b) => b.value));
  const a = active != null ? bars[active] : null;

  return (
    <figure className="grid gap-2">
      <div className="relative" style={{ height }} onMouseLeave={() => setActive(null)}>
        {/* recessive gridlines at 50% and 100% */}
        <div className="absolute inset-x-0 top-0 border-t border-dashed border-border" aria-hidden="true" />
        <div className="absolute inset-x-0 top-1/2 border-t border-dashed border-border/60" aria-hidden="true" />
        <span className="absolute -top-2 right-0 bg-card pl-1 text-[10px] tabular-nums text-muted-foreground" aria-hidden="true">
          {max}
        </span>
        <div className="absolute inset-0 flex items-end gap-[2px] border-b border-border" aria-hidden="true">
          {bars.map((b, i) => (
            <div
              key={b.key}
              className="group relative flex h-full flex-1 items-end"
              onMouseEnter={() => setActive(i)}
            >
              <div
                className={`w-full rounded-t-[4px] transition-colors ${active === i ? 'bg-primary' : 'bg-primary/70'}`}
                style={{ height: `${(b.value / max) * 100}%`, minHeight: b.value > 0 ? 2 : 0 }}
              />
            </div>
          ))}
        </div>
        {a ? (
          <div
            className="pointer-events-none absolute -top-1 z-10 -translate-x-1/2 -translate-y-full whitespace-nowrap rounded-md border bg-popover px-2.5 py-1.5 text-xs text-popover-foreground shadow-md"
            style={{ left: `${((active! + 0.5) / bars.length) * 100}%` }}
          >
            <p className="font-medium">{a.label}</p>
            <p className="tabular-nums">
              {a.value} {unit}
            </p>
            {a.detail?.map((d) => (
              <p key={d} className="text-muted-foreground">
                {d}
              </p>
            ))}
          </div>
        ) : null}
      </div>
      <div className="flex gap-[2px]" aria-hidden="true">
        {bars.map((b, i) => (
          <span key={b.key} className="flex-1 truncate text-center text-[10px] text-muted-foreground">
            {i % labelEvery === 0 ? b.label : ''}
          </span>
        ))}
      </div>
      <table className="sr-only">
        <caption>{title}</caption>
        <tbody>
          {bars.map((b) => (
            <tr key={b.key}>
              <th scope="row">{b.label}</th>
              <td>
                {b.value} {unit}
                {b.detail?.length ? ` (${b.detail.join(', ')})` : ''}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </figure>
  );
}
