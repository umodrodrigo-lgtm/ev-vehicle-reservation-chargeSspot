import { Button } from '@chargespot/ui';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { BatteryCharging, CircleStop } from 'lucide-react';
import { useState } from 'react';
import { Link } from 'react-router-dom';
import { toast } from 'sonner';
import { ConfirmDialog, Empty, ErrorBox, PageHeader, Panel, Spinner } from '@/components/common';
import { api, errorText } from '@/lib/api';
import { formatClock, formatKw } from '@/lib/format';
import { usePageTitle } from '@/lib/hooks';
import { useLiveConnected } from '@/lib/live';
import type { LiveSession } from '@/lib/types';

function SocBar({ s }: { s: LiveSession }) {
  return (
    <div
      role="progressbar"
      aria-label={`Battery charge for booking ${s.code}`}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(s.current_soc)}
      aria-valuetext={`${Math.round(s.current_soc)}%, target ${s.target_soc}%`}
      className="relative h-3 overflow-hidden rounded-full bg-muted"
    >
      <div className="h-full rounded-full bg-status-charging transition-[width] duration-1000 ease-linear" style={{ width: `${s.current_soc}%` }} />
      <div className="absolute inset-y-0 w-0.5 bg-foreground/70" style={{ left: `${s.target_soc}%` }} aria-hidden="true" />
    </div>
  );
}

export function SessionsPage() {
  usePageTitle('Live charging');
  const live = useLiveConnected();
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ['sessions'],
    queryFn: async () => (await api.get<{ data: LiveSession[] }>('/admin/sessions/active')).data.data,
    refetchInterval: live ? 60_000 : 10_000, // the live feed updates progress in between
  });
  const [stopping, setStopping] = useState<LiveSession | null>(null);
  const stop = useMutation({
    mutationFn: async (id: string) => api.post(`/admin/reservations/${id}/stop`),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['sessions'] });
      qc.invalidateQueries({ queryKey: ['dashboard'] });
    },
  });

  return (
    <>
      <PageHeader
        title="Live charging"
        description={live ? 'Progress updates live every few seconds.' : 'Live updates paused; refreshing every 10 seconds.'}
      />
      {q.isLoading ? (
        <Spinner />
      ) : q.isError ? (
        <ErrorBox error={q.error} onRetry={() => q.refetch()} />
      ) : !q.data?.length ? (
        <Panel>
          <Empty icon={BatteryCharging} title="Nobody is charging right now">
            Sessions appear here as soon as a driver checks in.
          </Empty>
        </Panel>
      ) : (
        <ul className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
          {q.data.map((s) => (
            <li key={s.id}>
              <Panel className="grid gap-3 p-4">
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <Link to={`/bookings?q=${s.code}`} className="font-mono text-sm font-medium hover:text-primary hover:underline">
                      {s.code}
                    </Link>
                    <p className="truncate font-medium">{s.station_name}</p>
                    <p className="text-sm text-muted-foreground">
                      Charger {s.charger_label} ·{' '}
                      <Link to={`/users/${s.user_id}`} className="hover:underline">
                        {s.user_name}
                      </Link>
                    </p>
                  </div>
                  <p className="text-2xl font-semibold tabular-nums">{Math.round(s.current_soc)}%</p>
                </div>
                <SocBar s={s} />
                <dl className="grid grid-cols-3 gap-2 text-sm">
                  <div>
                    <dt className="text-xs text-muted-foreground">Energy</dt>
                    <dd className="tabular-nums">{s.kwh_delivered.toFixed(1)} kWh</dd>
                  </div>
                  <div>
                    <dt className="text-xs text-muted-foreground">Rate</dt>
                    <dd className="tabular-nums">{formatKw(s.charging_kw)}</dd>
                  </div>
                  <div>
                    <dt className="text-xs text-muted-foreground">Done by</dt>
                    <dd className="tabular-nums">{s.estimated_finish_at ? formatClock(s.estimated_finish_at) : '—'}</dd>
                  </div>
                </dl>
                <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
                  <span>
                    Started {formatClock(s.started_at)} · booking ends {formatClock(s.ends_by)}
                    {s.sim_speed > 1 ? ` · ${s.sim_speed}× sim` : ''}
                  </span>
                  <Button variant="outline" size="sm" onClick={() => setStopping(s)}>
                    <CircleStop aria-hidden="true" /> Stop
                  </Button>
                </div>
              </Panel>
            </li>
          ))}
        </ul>
      )}
      <ConfirmDialog
        open={!!stopping}
        onOpenChange={(o) => !o && setStopping(null)}
        title={`Stop charging for ${stopping?.code}?`}
        description={`${stopping?.user_name} at ${stopping?.station_name}, charger ${stopping?.charger_label}. The driver is notified, and the booking ends.`}
        confirmLabel="Stop charging"
        destructive
        pending={stop.isPending}
        onConfirm={async () => {
          try {
            await stop.mutateAsync(stopping!.reservation_id);
            toast.success('Charging stopped');
            setStopping(null);
          } catch (e) {
            toast.error(errorText(e));
          }
        }}
      />
    </>
  );
}
