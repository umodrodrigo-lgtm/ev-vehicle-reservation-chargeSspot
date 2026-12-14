import { Button, CHARGER_STATUS, StatusBadge, cn, type ChargerStatus } from '@chargespot/ui';
import { useQuery } from '@tanstack/react-query';
import { ArrowRight, BatteryCharging, CalendarClock, Car, Mail, MessageSquareWarning, Users, Zap, type LucideIcon } from 'lucide-react';
import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { BarChart } from '@/components/BarChart';
import { ErrorBox, PageHeader, Panel, Spinner } from '@/components/common';
import { api } from '@/lib/api';
import { formatDateTime, formatKwh, formatNumber } from '@/lib/format';
import { usePageTitle } from '@/lib/hooks';
import type { Dashboard } from '@/lib/types';

function Kpi({ icon: Icon, label, value, sub, to }: { icon: LucideIcon; label: string; value: ReactNode; sub?: ReactNode; to?: string }) {
  const body = (
    <>
      <p className="flex items-center gap-2 text-sm text-muted-foreground">
        <Icon className="size-4" aria-hidden="true" /> {label}
      </p>
      <p className="mt-2 text-3xl font-semibold tabular-nums">{value}</p>
      {sub ? <p className="mt-1 text-xs text-muted-foreground">{sub}</p> : null}
    </>
  );
  return to ? (
    <Link to={to} className="rounded-lg border bg-card p-4 transition-colors hover:border-primary/50">
      {body}
    </Link>
  ) : (
    <div className="rounded-lg border bg-card p-4">{body}</div>
  );
}

const dayLabel = (key: string) =>
  new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' }).format(new Date(`${key}T00:00:00Z`));

export function DashboardPage() {
  usePageTitle('Dashboard');
  const q = useQuery({
    queryKey: ['dashboard'],
    queryFn: async () => (await api.get<Dashboard>('/admin/dashboard')).data,
    refetchInterval: 60_000,
  });
  if (q.isLoading) return <Spinner />;
  if (q.isError || !q.data) return <ErrorBox error={q.error} onRetry={() => q.refetch()} />;
  const d = q.data;
  const totalChargers = Object.values(d.chargers).reduce((a, b) => a + b, 0);
  const todayTotal = Object.values(d.today).reduce((a, b) => a + (b ?? 0), 0);
  const attention = [
    { n: d.counts.reports_open, label: 'open issue reports', to: '/reports', icon: MessageSquareWarning },
    { n: d.counts.vehicle_requests_pending, label: 'car requests to review', to: '/catalog?tab=requests', icon: Car },
    { n: d.counts.messages_new, label: 'new contact messages', to: '/messages', icon: Mail },
  ].filter((a) => a.n > 0);

  return (
    <>
      <PageHeader
        title="Dashboard"
        description={`Network overview · updated ${formatDateTime(d.generated_at, { timeStyle: 'short' })} (Sri Lanka time)`}
      />

      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Kpi icon={BatteryCharging} label="Charging now" value={d.live_sessions} sub="live sessions" to="/sessions" />
        <Kpi
          icon={CalendarClock}
          label="Bookings today"
          value={todayTotal}
          sub={`${d.today.completed ?? 0} done · ${d.today.no_show ?? 0} no-shows · ${d.today.cancelled ?? 0} cancelled`}
          to="/bookings"
        />
        <Kpi icon={Zap} label="Energy today" value={formatKwh(d.energy_today.kwh)} sub={`${formatKwh(d.energy_30d.kwh)} in the last 30 days`} />
        <Kpi
          icon={Users}
          label="Drivers"
          value={formatNumber(d.counts.users_total)}
          sub={`+${d.counts.users_new_7d} this week · no-show rate ${(d.no_show_rate_30d * 100).toFixed(0)}% (30 d)`}
          to="/users"
        />
      </div>

      {attention.length ? (
        <Panel className="border-status-reserved/50">
          <ul className="divide-y">
            {attention.map((a) => (
              <li key={a.to}>
                <Link to={a.to} className="flex items-center gap-3 px-4 py-3 text-sm hover:bg-accent">
                  <a.icon className="size-4 text-status-reserved" aria-hidden="true" />
                  <span className="flex-1">
                    <strong className="tabular-nums">{a.n}</strong> {a.label}
                  </span>
                  <ArrowRight className="size-4 text-muted-foreground" aria-hidden="true" />
                </Link>
              </li>
            ))}
          </ul>
        </Panel>
      ) : null}

      <div className="grid gap-6 lg:grid-cols-3">
        <Panel className="p-4 lg:col-span-2">
          <h2 className="font-semibold">Bookings, last 14 days</h2>
          <p className="mb-6 text-sm text-muted-foreground">By start day; holds excluded. Hover a bar for the breakdown.</p>
          <BarChart
            title="Bookings per day, last 14 days"
            unit="bookings"
            labelEvery={2}
            bars={d.by_day.map((x) => ({
              key: x.day,
              label: dayLabel(x.day),
              value: x.total,
              detail: [`${x.completed} completed`, `${x.cancelled} cancelled`, `${x.no_show} no-shows`, formatKwh(x.kwh)],
            }))}
          />
        </Panel>

        <Panel className="p-4">
          <h2 className="font-semibold">Chargers right now</h2>
          <p className="mb-4 text-sm text-muted-foreground">
            {totalChargers} chargers at {d.counts.stations_active} active stations
          </p>
          <ul className="grid gap-3">
            {(Object.keys(CHARGER_STATUS) as ChargerStatus[]).map((s) => {
              const n = d.chargers[s] ?? 0;
              return (
                <li key={s} className="grid gap-1.5">
                  <div className="flex items-center justify-between">
                    <StatusBadge status={s} />
                    <span className="text-sm font-semibold tabular-nums">{n}</span>
                  </div>
                  <div className="h-1.5 overflow-hidden rounded-full bg-muted" aria-hidden="true">
                    <div className={cn('h-full rounded-full', CHARGER_STATUS[s].fillClass)} style={{ width: `${totalChargers ? (n / totalChargers) * 100 : 0}%` }} />
                  </div>
                </li>
              );
            })}
          </ul>
        </Panel>
      </div>

      <div className="grid gap-6 lg:grid-cols-2">
        <Panel className="p-4">
          <h2 className="font-semibold">Busiest hours</h2>
          <p className="mb-6 text-sm text-muted-foreground">Bookings by start hour, last 30 days</p>
          <BarChart
            title="Bookings by start hour, last 30 days"
            unit="bookings"
            labelEvery={3}
            height={120}
            bars={d.by_hour.map((v, h) => ({ key: String(h), label: `${String(h).padStart(2, '0')}:00`, value: v }))}
          />
        </Panel>

        <Panel>
          <div className="flex items-center justify-between p-4 pb-2">
            <div>
              <h2 className="font-semibold">Top stations</h2>
              <p className="text-sm text-muted-foreground">By bookings, last 30 days</p>
            </div>
            <Button asChild variant="ghost" size="sm">
              <Link to="/stations">All stations</Link>
            </Button>
          </div>
          {d.top_stations.length === 0 ? (
            <p className="px-4 pb-6 text-sm text-muted-foreground">No bookings in the last 30 days yet.</p>
          ) : (
            <table className="w-full text-sm">
              <thead>
                <tr className="text-left text-xs uppercase tracking-wide text-muted-foreground">
                  <th scope="col" className="px-4 py-2 font-semibold">Station</th>
                  <th scope="col" className="px-4 py-2 text-right font-semibold">Bookings</th>
                  <th scope="col" className="px-4 py-2 text-right font-semibold">Energy</th>
                  <th scope="col" className="px-4 py-2 text-right font-semibold">No-shows</th>
                </tr>
              </thead>
              <tbody>
                {d.top_stations.map((s) => (
                  <tr key={s.id} className="border-t">
                    <td className="px-4 py-2.5">
                      <Link to={`/stations/${s.id}`} className="font-medium hover:text-primary hover:underline">
                        {s.name}
                      </Link>
                      <span className="block text-xs text-muted-foreground">{s.city}</span>
                    </td>
                    <td className="px-4 py-2.5 text-right tabular-nums">{s.bookings}</td>
                    <td className="px-4 py-2.5 text-right tabular-nums">{formatKwh(s.kwh)}</td>
                    <td className="px-4 py-2.5 text-right tabular-nums">{s.no_shows}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </Panel>
      </div>
    </>
  );
}
