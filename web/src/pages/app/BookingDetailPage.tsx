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
  Field,
  Skeleton,
  Textarea,
} from '@chargespot/ui';
import {
  ArrowLeft,
  BatteryCharging,
  CalendarPlus,
  Car,
  CircleCheck,
  Clock,
  Loader2,
  MapPin,
  MessageSquareWarning,
  Navigation,
  Plug,
  PlugZap,
  RotateCcw,
  TimerReset,
} from 'lucide-react';
import { useEffect, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { toast } from 'sonner';
import { useAuth } from '@/auth/AuthProvider';
import { BookingStatusBadge } from '@/components/bookings/BookingStatusBadge';
import { ChargingPanel } from '@/components/bookings/ChargingPanel';
import { CheckInPanel } from '@/components/bookings/CheckInPanel';
import { ReportProblemDialog } from '@/components/bookings/ReportProblemDialog';
import { EmptyState, ErrorState } from '@/components/common/States';
import { FormAlert } from '@/components/common/FormAlert';
import { api, toApiError } from '@/lib/api';
import { downloadIcs } from '@/lib/calendar';
import { TZ, formatClockRange, formatDateTime, formatDuration, formatKw, osmDirectionsUrl } from '@/lib/format';
import { useBookingMutations, useBookingRules, useReservation } from '@/lib/queries';
import { usePageMeta } from '@/lib/seo';
import type { Reservation, User } from '@/lib/types';

function useCountdown(until: string | null) {
  const [left, setLeft] = useState(() => (until ? new Date(until).getTime() - Date.now() : 0));
  useEffect(() => {
    if (!until) return;
    const tick = () => setLeft(new Date(until).getTime() - Date.now());
    tick();
    const t = setInterval(tick, 1000);
    return () => clearInterval(t);
  }, [until]);
  return Math.max(0, left);
}

const mmss = (ms: number) => {
  const s = Math.ceil(ms / 1000);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
};

function HoldPanel({ r }: { r: Reservation }) {
  const navigate = useNavigate();
  const { confirm, release } = useBookingMutations();
  const left = useCountdown(r.hold_expires_at);
  const expired = left <= 0;

  if (expired) {
    return (
      <FormAlert>
        <p className="font-medium">Your hold on this time has expired.</p>
        <p className="mt-1">Someone else may book it now. Pick a time again to continue.</p>
        <Button asChild variant="outline" className="mt-3">
          <Link to={`/app/book/${r.charger.id}`}>Pick a time again</Link>
        </Button>
      </FormAlert>
    );
  }
  return (
    <Card className="border-status-reserved/50">
      <CardContent className="flex flex-col gap-4 pt-6 sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-center gap-3">
          <TimerReset className="size-6 shrink-0 text-status-reserved" aria-hidden="true" />
          <div>
            <p className="font-semibold">Review and confirm</p>
            <p className="text-sm text-muted-foreground">
              We’re holding this time for you for{' '}
              <span className="font-mono font-semibold text-foreground" role="timer" aria-live="off">
                {mmss(left)}
              </span>
              .
            </p>
          </div>
        </div>
        <div className="flex flex-col-reverse gap-2 sm:flex-row">
          <Button
            variant="outline"
            disabled={release.isPending || confirm.isPending}
            onClick={async () => {
              try {
                await release.mutateAsync(r.id);
                navigate(`/app/book/${r.charger.id}`);
              } catch (e) {
                toast.error(toApiError(e).message);
              }
            }}
          >
            <RotateCcw aria-hidden="true" /> Change time
          </Button>
          <Button
            variant="cta"
            size="lg"
            disabled={confirm.isPending || release.isPending}
            onClick={async () => {
              try {
                await confirm.mutateAsync(r.id);
                toast.success('Booking confirmed');
              } catch (e) {
                toast.error(toApiError(e).message);
              }
            }}
          >
            {confirm.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : <CircleCheck aria-hidden="true" />}
            Confirm booking
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}

function CancelDialog({ r, open, onOpenChange }: { r: Reservation; open: boolean; onOpenChange: (o: boolean) => void }) {
  const { cancel } = useBookingMutations();
  const { data: rules } = useBookingRules();
  const { user, updateUser } = useAuth();
  const [reason, setReason] = useState('');
  const late = !!r.free_cancel_until && new Date() >= new Date(r.free_cancel_until);
  const strikes = user?.no_show_strikes ?? 0;

  const submit = async () => {
    try {
      const res = await cancel.mutateAsync({ id: r.id, reason: reason.trim() });
      onOpenChange(false);
      if (res.blocked_until) toast.warning(`Booking cancelled. Booking is paused until ${formatDateTime(res.blocked_until)}.`);
      else if (res.late) toast.warning('Booking cancelled. It counted as a missed-booking strike.');
      else toast.success('Booking cancelled');
      // Strikes and blocks live on the user; refresh it.
      if (res.late) api.get<User>('/me').then(({ data }) => updateUser(data), () => undefined);
    } catch (e) {
      toast.error(toApiError(e).message);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Cancel this booking?</DialogTitle>
          <DialogDescription>
            {r.station.name}, {formatDateTime(r.start_time, { weekday: 'short', day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' })}
          </DialogDescription>
        </DialogHeader>
        {late ? (
          <FormAlert>
            <p className="font-medium">This is a late cancellation.</p>
            <p className="mt-1">
              Free cancellation ended at {formatDateTime(r.free_cancel_until!, { hour: 'numeric', minute: '2-digit' })}. Cancelling now counts as a missed
              booking{rules ? ` (strike ${strikes + 1} of ${rules.max_strikes}; at ${rules.max_strikes}, booking pauses for ${rules.block_days} days)` : ''}.
            </p>
          </FormAlert>
        ) : (
          <p className="text-sm text-muted-foreground">Cancelling is free until {r.free_cancel_until ? formatDateTime(r.free_cancel_until) : 'shortly before the start'}.</p>
        )}
        <Field label="Reason (optional)" hint="Helps us improve. Only you and our team can see it.">
          <Textarea rows={3} maxLength={500} value={reason} onChange={(e) => setReason(e.target.value)} />
        </Field>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            Keep booking
          </Button>
          <Button variant="destructive" disabled={cancel.isPending} onClick={submit}>
            {cancel.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
            {late ? 'Cancel anyway' : 'Cancel booking'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function Row({ icon: Icon, label, children }: { icon: typeof Clock; label: string; children: React.ReactNode }) {
  return (
    <div className="flex gap-3 py-3">
      <Icon className="mt-0.5 size-5 shrink-0 text-primary" aria-hidden="true" />
      <div className="min-w-0">
        <dt className="text-sm text-muted-foreground">{label}</dt>
        <dd className="font-medium">{children}</dd>
      </div>
    </div>
  );
}

export function BookingDetailPage() {
  const { id } = useParams();
  const { data: r, isLoading, isError, error, refetch } = useReservation(id);
  const [cancelOpen, setCancelOpen] = useState(false);
  const [reportOpen, setReportOpen] = useState(false);
  usePageMeta({ title: r ? `Booking ${r.code}` : 'Booking', noindex: true });

  if (isLoading) {
    return (
      <div className="mx-auto grid max-w-3xl gap-4 px-4 py-6 sm:px-6 lg:py-10" aria-busy="true" aria-label="Loading booking">
        <Skeleton className="h-8 w-48" />
        <Skeleton className="h-40" />
        <Skeleton className="h-72" />
      </div>
    );
  }
  if (isError || !r) {
    const notFound = (error as { status?: number } | null)?.status === 404;
    return (
      <div className="mx-auto max-w-xl px-4 py-16">
        {notFound ? (
          <EmptyState title="Booking not found" action={<Button asChild><Link to="/app/bookings">My bookings</Link></Button>}>
            It may have been an unconfirmed hold that expired.
          </EmptyState>
        ) : (
          <ErrorState message={error?.message} onRetry={() => refetch()} />
        )}
      </div>
    );
  }

  const ended = new Date(r.end_time) <= new Date();
  const PlugIcon = r.charger.current_type === 'DC' ? PlugZap : Plug;
  const longDate = new Intl.DateTimeFormat('en-GB', { timeZone: TZ, weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' }).format(new Date(r.start_time));

  return (
    <div className="mx-auto grid max-w-3xl gap-6 px-4 py-6 sm:px-6 lg:py-10">
      <div>
        <Link to="/app/bookings" className="inline-flex min-h-touch items-center gap-1 text-sm text-muted-foreground hover:text-primary">
          <ArrowLeft className="size-4" aria-hidden="true" /> My bookings
        </Link>
        <div className="mt-1 flex flex-wrap items-center gap-3">
          <h1 className="text-2xl sm:text-3xl">{r.status === 'pending' ? 'Confirm your booking' : r.station.name}</h1>
          <BookingStatusBadge status={r.status} ended={ended} />
        </div>
        <p className="mt-1 text-muted-foreground">
          Booking reference <span className="font-mono font-medium text-foreground">{r.code}</span>
        </p>
      </div>

      {r.status === 'pending' ? <HoldPanel r={r} /> : null}

      {r.status === 'confirmed' && !ended ? <CheckInPanel r={r} /> : null}
      {r.session ? <ChargingPanel r={r} /> : null}
      {r.status === 'no_show' ? (
        <FormAlert>
          <p className="font-medium">Nobody checked in to this booking.</p>
          <p className="mt-1">It was marked as missed and counts as a strike. If that’s a mistake, contact us.</p>
        </FormAlert>
      ) : null}

      <Card>
        <CardHeader>
          <CardTitle>Details</CardTitle>
        </CardHeader>
        <CardContent>
          <dl className="divide-y">
            <Row icon={Clock} label="When">
              {longDate}
              <br />
              <span className="tabular-nums">{formatClockRange(r.start_time, r.end_time)}</span>
              <span className="font-normal text-muted-foreground"> · {formatDuration(r.duration_minutes)}</span>
            </Row>
            <Row icon={MapPin} label="Where">
              <Link to={`/app/stations/${r.station.id}`} className="text-primary underline-offset-2 hover:underline">
                {r.station.name}
              </Link>
              <br />
              <span className="font-normal text-muted-foreground">{r.station.address}</span>
            </Row>
            <Row icon={PlugIcon} label="Charger">
              {r.charger.label} · {r.connector.name}
              <span className="font-normal text-muted-foreground">
                {' '}
                · up to <span className="tabular-nums">{formatKw(r.effective_power_kw)}</span> for your car
              </span>
            </Row>
            <Row icon={Car} label="Car">
              {r.vehicle.name}
              <span className="font-normal text-muted-foreground">
                {' '}
                · {r.vehicle.name !== r.vehicle.model ? `${r.vehicle.model} ` : ''}
                {r.vehicle.variant_name}
                {r.vehicle.plate_no ? ` · ${r.vehicle.plate_no}` : ''}
              </span>
            </Row>
            <Row icon={BatteryCharging} label="Charge plan">
              <span className="tabular-nums">
                {r.start_soc}% → {r.target_soc}%
              </span>
              <span className="font-normal text-muted-foreground">
                {' '}
                · ≈ <span className="tabular-nums">{r.estimated_kwh}</span> kWh (estimate)
              </span>
            </Row>
          </dl>
        </CardContent>
      </Card>

      {r.status === 'cancelled' ? (
        <p className="text-sm text-muted-foreground">
          Cancelled {r.cancelled_at ? formatDateTime(r.cancelled_at) : ''}
          {r.cancel_reason ? ` · “${r.cancel_reason}”` : ''}
        </p>
      ) : null}

      <div className="flex flex-wrap gap-2">
        <Button asChild variant="outline">
          <a href={osmDirectionsUrl(r.station.lat, r.station.lng)} target="_blank" rel="noreferrer">
            <Navigation aria-hidden="true" /> Directions
            <span className="sr-only">(opens OpenStreetMap in a new tab)</span>
          </a>
        </Button>
        {r.status === 'confirmed' && !ended ? (
          <Button variant="outline" onClick={() => downloadIcs(r)}>
            <CalendarPlus aria-hidden="true" /> Add to calendar
          </Button>
        ) : null}
        {['confirmed', 'checked_in', 'completed'].includes(r.status) ? (
          <Button variant="ghost" onClick={() => setReportOpen(true)}>
            <MessageSquareWarning aria-hidden="true" /> Report a problem
          </Button>
        ) : null}
        {r.can_cancel ? (
          <Button variant="ghost" className="text-destructive hover:text-destructive sm:ml-auto" onClick={() => setCancelOpen(true)}>
            Cancel booking
          </Button>
        ) : null}
        {['cancelled', 'completed', 'no_show'].includes(r.status) || (r.status === 'confirmed' && ended) ? (
          <Button asChild variant="cta" className="sm:ml-auto">
            <Link to={`/app/book/${r.charger.id}`}>Book again</Link>
          </Button>
        ) : null}
      </div>

      {r.status === 'confirmed' && !ended && r.free_cancel_until ? (
        <p className="text-sm text-muted-foreground">
          {new Date() < new Date(r.free_cancel_until)
            ? `Free cancellation until ${formatDateTime(r.free_cancel_until)}.`
            : 'The free-cancellation window has passed; cancelling now counts as a missed booking.'}
        </p>
      ) : null}

      <ReportProblemDialog
        open={reportOpen}
        onOpenChange={setReportOpen}
        stationId={r.station.id}
        stationName={r.station.name}
        chargerId={r.charger.id}
        chargerLabel={r.charger.label}
        reservationId={r.id}
      />
      {r.can_cancel ? <CancelDialog r={r} open={cancelOpen} onOpenChange={setCancelOpen} /> : null}
    </div>
  );
}
