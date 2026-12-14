import {
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  cn,
} from '@chargespot/ui';
import { BatteryCharging, CircleStop, Flag, Gauge, Loader2, Timer, Zap } from 'lucide-react';
import { useState } from 'react';
import { toast } from 'sonner';
import { toApiError } from '@/lib/api';
import { formatClock, formatKw } from '@/lib/format';
import { useLiveConnected } from '@/lib/live';
import { useBookingMutations } from '@/lib/queries';
import type { ChargingSession, Reservation } from '@/lib/types';

const END_REASON: Record<NonNullable<ChargingSession['end_reason']>, string> = {
  target_reached: 'Reached your target charge',
  time_up: 'Your booked time ended',
  user_stopped: 'You stopped charging',
  admin_stopped: 'Stopped by ChargeSpot staff',
};

/** A battery-style progress bar from start to target charge. */
export function SocBar({ s, className }: { s: ChargingSession; className?: string }) {
  const pct = Math.max(0, Math.min(100, s.current_soc));
  return (
    <div className={cn('grid gap-1.5', className)}>
      <div
        role="progressbar"
        aria-label="Battery charge"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={Math.round(pct)}
        aria-valuetext={`${Math.round(pct)}%, target ${s.target_soc}%`}
        className="relative h-4 overflow-hidden rounded-full bg-muted"
      >
        <div
          className={cn('h-full rounded-full transition-[width] duration-1000 ease-linear', s.status === 'active' ? 'bg-status-charging' : 'bg-primary')}
          style={{ width: `${pct}%` }}
        />
        {/* target marker */}
        <div className="absolute inset-y-0 w-0.5 bg-foreground/70" style={{ left: `${s.target_soc}%` }} aria-hidden="true" />
      </div>
      <div className="flex justify-between text-xs text-muted-foreground tabular-nums">
        <span>Start {s.start_soc}%</span>
        <span>Target {s.target_soc}%</span>
      </div>
    </div>
  );
}

function Stat({ icon: Icon, label, value }: { icon: typeof Zap; label: string; value: string }) {
  return (
    <div className="rounded-lg border bg-card p-3">
      <dt className="flex items-center gap-1.5 text-xs text-muted-foreground">
        <Icon className="size-3.5" aria-hidden="true" /> {label}
      </dt>
      <dd className="mt-1 text-lg font-semibold tabular-nums">{value}</dd>
    </div>
  );
}

/** Live charging (checked in) or the charge summary (completed). */
export function ChargingPanel({ r }: { r: Reservation }) {
  const s = r.session;
  const live = useLiveConnected();
  const { stop } = useBookingMutations();
  const [confirmStop, setConfirmStop] = useState(false);
  if (!s) return null;
  const active = s.status === 'active';

  return (
    <Card className={active ? 'border-status-charging/60' : undefined}>
      <CardHeader className="flex-row items-center justify-between gap-3 space-y-0">
        <CardTitle className="flex items-center gap-2">
          {active ? (
            <BatteryCharging className="size-5 text-status-charging" aria-hidden="true" />
          ) : (
            <Flag className="size-5 text-primary" aria-hidden="true" />
          )}
          {active ? 'Charging now' : 'Charge summary'}
        </CardTitle>
        {active ? (
          <span className="inline-flex items-center gap-1.5 text-xs text-muted-foreground" title={live ? 'Live updates on' : 'Reconnecting…'}>
            <span className={cn('size-2 rounded-full', live ? 'animate-pulse bg-status-available' : 'bg-status-offline')} aria-hidden="true" />
            {live ? 'Live' : 'Reconnecting…'}
          </span>
        ) : null}
      </CardHeader>
      <CardContent className="grid gap-5">
        <div className="flex items-end gap-3">
          <p className="text-5xl font-bold tabular-nums" aria-live="off">
            {Math.round(s.current_soc)}
            <span className="text-2xl">%</span>
          </p>
          <p className="pb-1.5 text-sm text-muted-foreground">
            {active ? `charging to ${s.target_soc}%` : s.end_reason ? END_REASON[s.end_reason] : 'Finished'}
          </p>
        </div>
        <SocBar s={s} />
        <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          <Stat icon={Zap} label="Energy added" value={`${s.kwh_delivered.toFixed(1)} kWh`} />
          <Stat icon={Gauge} label={active ? 'Charging at' : 'Max power'} value={formatKw(active ? s.charging_kw : s.power_kw)} />
          {active ? (
            <>
              <Stat icon={Timer} label="Expected done" value={s.estimated_finish_at ? formatClock(s.estimated_finish_at) : '—'} />
              <Stat icon={Flag} label="Booking ends" value={formatClock(s.ends_by)} />
            </>
          ) : (
            <>
              <Stat icon={Timer} label="Started" value={formatClock(s.started_at)} />
              <Stat icon={Flag} label="Finished" value={s.ended_at ? formatClock(s.ended_at) : '—'} />
            </>
          )}
        </dl>
        {active && s.sim_speed > 1 ? (
          <p className="text-xs text-muted-foreground">Demo mode: this simulated charge runs {s.sim_speed}× faster than real time.</p>
        ) : null}
        {active ? (
          <div className="flex flex-wrap items-center gap-3">
            <Button variant="outline" onClick={() => setConfirmStop(true)}>
              <CircleStop aria-hidden="true" /> Stop charging
            </Button>
            <p className="text-sm text-muted-foreground">Charging stops by itself at {s.target_soc}% or when your booking ends.</p>
          </div>
        ) : (
          <p className="text-sm text-muted-foreground">Please move your car so the next driver can charge. Thanks for using ChargeSpot.</p>
        )}
      </CardContent>

      <Dialog open={confirmStop} onOpenChange={setConfirmStop}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Stop charging now?</DialogTitle>
            <DialogDescription>
              Your car is at {Math.round(s.current_soc)}%. Stopping ends this booking; you can’t restart it.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirmStop(false)}>
              Keep charging
            </Button>
            <Button
              variant="destructive"
              disabled={stop.isPending}
              onClick={async () => {
                try {
                  await stop.mutateAsync(r.id);
                  setConfirmStop(false);
                  toast.success('Charging stopped');
                } catch (e) {
                  toast.error(toApiError(e).message);
                }
              }}
            >
              {stop.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
              Stop charging
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </Card>
  );
}
