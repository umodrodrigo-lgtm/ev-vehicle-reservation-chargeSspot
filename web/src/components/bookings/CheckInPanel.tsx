import { Button, Card, CardContent } from '@chargespot/ui';
import { CircleAlert, KeyRound, Loader2, MapPinCheck, MonitorSmartphone, QrCode } from 'lucide-react';
import { QRCodeSVG } from 'qrcode.react';
import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { toast } from 'sonner';
import { toApiError } from '@/lib/api';
import { formatClock } from '@/lib/format';
import { useBookingMutations } from '@/lib/queries';
import type { Reservation } from '@/lib/types';

/** Re-renders every `ms` so time-based UI (window open/closed) stays current. */
export function useNow(ms = 1000) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), ms);
    return () => clearInterval(t);
  }, [ms]);
  return now;
}

/** The URL inside the booking's QR code: scanning it (at the charger or with a phone) checks in. */
export const qrCheckInUrl = (token: string) => `${window.location.origin}/check-in?t=${encodeURIComponent(token)}`;

function untilText(ms: number) {
  const m = Math.ceil(ms / 60_000);
  if (m < 60) return `${m} min`;
  const h = Math.floor(m / 60);
  return `${h} h ${m % 60} min`;
}

/** Check-in for a confirmed booking: PIN, QR code and the in-app "I'm here" button. */
export function CheckInPanel({ r }: { r: Reservation }) {
  const now = useNow(1000);
  const { checkIn } = useBookingMutations();
  const [showQr, setShowQr] = useState(false);
  if (!r.pin || !r.checkin_opens_at || !r.checkin_closes_at) return null;

  const opens = new Date(r.checkin_opens_at).getTime();
  const closes = new Date(r.checkin_closes_at).getTime();
  const state = now < opens ? 'early' : now < closes ? 'open' : 'closed';

  const doCheckIn = async () => {
    try {
      await checkIn.mutateAsync(r.id);
      toast.success('Checked in. Charging has started.');
    } catch (e) {
      toast.error(toApiError(e).message);
    }
  };

  return (
    <Card className={state === 'open' ? 'border-status-available/60' : 'border-primary/40'}>
      <CardContent className="grid gap-5 pt-6">
        <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex items-center gap-3">
            <KeyRound className="size-6 shrink-0 text-primary" aria-hidden="true" />
            <div>
              <p className="font-semibold">Check-in PIN</p>
              <p className="text-sm text-muted-foreground">Type it on the charger’s screen, or check in below. Keep it to yourself.</p>
            </div>
          </div>
          <p className="font-mono text-3xl font-bold tracking-[0.3em] tabular-nums" aria-label={`PIN ${r.pin.split('').join(' ')}`}>
            {r.pin}
          </p>
        </div>

        <div aria-live="polite">
          {state === 'early' ? (
            <p className="text-sm">
              Check-in opens at <strong className="tabular-nums">{formatClock(r.checkin_opens_at)}</strong>
              <span className="text-muted-foreground"> · in {untilText(opens - now)}</span>. It stays open until{' '}
              <span className="tabular-nums">{formatClock(r.checkin_closes_at)}</span>.
            </p>
          ) : state === 'open' ? (
            <p className="text-sm">
              <strong>Check-in is open</strong> until <span className="tabular-nums">{formatClock(r.checkin_closes_at)}</span>
              <span className="text-muted-foreground"> · {untilText(closes - now)} left</span>. If nobody checks in by then, the booking
              counts as missed.
            </p>
          ) : (
            <p className="flex items-start gap-2 text-sm text-destructive">
              <CircleAlert className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
              The check-in window closed at {formatClock(r.checkin_closes_at)}.
            </p>
          )}
        </div>

        <div className="flex flex-wrap gap-2">
          <Button variant="cta" size="lg" disabled={state !== 'open' || checkIn.isPending} onClick={doCheckIn}>
            {checkIn.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : <MapPinCheck aria-hidden="true" />}
            I’m at the charger · Check in
          </Button>
          <Button variant="outline" size="lg" onClick={() => setShowQr((v) => !v)} aria-expanded={showQr}>
            <QrCode aria-hidden="true" /> {showQr ? 'Hide QR code' : 'Show QR code'}
          </Button>
          <Button asChild variant="ghost" size="lg">
            <Link to={`/charger/${r.charger.id}`}>
              <MonitorSmartphone aria-hidden="true" /> Charger screen (demo)
            </Link>
          </Button>
        </div>

        {showQr && r.qr_token ? (
          <div className="flex flex-col items-center gap-3 rounded-lg border bg-white p-4 text-slate-900 sm:flex-row sm:items-center">
            <QRCodeSVG value={qrCheckInUrl(r.qr_token)} size={168} level="M" marginSize={2} title={`Check-in code for booking ${r.code}`} />
            <p className="text-sm">
              Hold this up to the charger’s scanner, or scan it with your phone camera when you’re at the charger. It works only during
              your check-in window, on charger <strong>{r.charger.label}</strong>.
            </p>
          </div>
        ) : null}
      </CardContent>
    </Card>
  );
}
