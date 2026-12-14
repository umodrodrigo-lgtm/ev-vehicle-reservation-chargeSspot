import { Button, Card, CardContent, Input, Logo, StatusBadge } from '@chargespot/ui';
import { BatteryCharging, CircleCheck, Delete, Loader2, Plug, PlugZap, QrCode, ScanLine } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import { PageSpinner } from '@/components/common/States';
import { FormAlert } from '@/components/common/FormAlert';
import { toApiError, type ApiError } from '@/lib/api';
import { connectorLabel, formatClock, formatKw } from '@/lib/format';
import { useCharger, useKioskCheckIn } from '@/lib/queries';
import { usePageMeta } from '@/lib/seo';
import type { CheckInResult } from '@/lib/types';

/**
 * A simulated charger screen. Real chargers would run this on their own touch screen with a
 * QR scanner; here it's a page you can open on any device, from your booking or by URL.
 */

function Shell({ children }: { children: ReactNode }) {
  return (
    <div className="flex min-h-dvh flex-col bg-muted/40">
      <header className="flex items-center justify-between border-b bg-background px-4 py-3 sm:px-6">
        <Link to="/" aria-label="ChargeSpot home">
          <Logo />
        </Link>
        <span className="rounded-full bg-secondary px-2.5 py-1 text-xs font-medium text-secondary-foreground">Charger screen · demo</span>
      </header>
      <main className="mx-auto grid w-full max-w-md flex-1 content-start gap-4 px-4 py-6 sm:py-10">{children}</main>
    </div>
  );
}

function Welcome({ res, onDone }: { res: CheckInResult; onDone?: () => void }) {
  return (
    <Card className="border-status-available/60">
      <CardContent className="grid justify-items-center gap-3 pt-8 pb-8 text-center" role="status">
        <span className="grid size-16 place-items-center rounded-full bg-status-available-bg text-status-available">
          <CircleCheck className="size-9" aria-hidden="true" />
        </span>
        <h2 className="text-2xl">Welcome, {res.first_name}!</h2>
        <p className="text-muted-foreground">
          Charging has started on charger <strong className="text-foreground">{res.charger_label}</strong> at {res.station_name}.
        </p>
        <p className="flex items-center gap-2 text-sm">
          <BatteryCharging className="size-4 text-status-charging" aria-hidden="true" />
          Charging to {res.target_soc}% · until {formatClock(res.ends_by)} at the latest
        </p>
        <p className="font-mono text-sm text-muted-foreground">Booking {res.code}</p>
        <p className="text-sm text-muted-foreground">Follow your charge live in the ChargeSpot app.</p>
        {onDone ? (
          <Button variant="outline" className="mt-2" onClick={onDone}>
            Done
          </Button>
        ) : null}
      </CardContent>
    </Card>
  );
}

const KEYS = ['1', '2', '3', '4', '5', '6', '7', '8', '9'];

/** /charger/:chargerId: enter the booking PIN (or a scanned QR code) to check in. */
export function ChargerScreenPage() {
  const { chargerId } = useParams();
  const { data: ch, isLoading, isError } = useCharger(chargerId);
  const { pin: pinCheckIn, qr: qrCheckIn } = useKioskCheckIn();
  const [pin, setPin] = useState('');
  const [mode, setMode] = useState<'pin' | 'qr'>('pin');
  const [scan, setScan] = useState('');
  const [error, setError] = useState<ApiError | null>(null);
  const [done, setDone] = useState<CheckInResult | null>(null);
  usePageMeta({ title: ch ? `Charger ${ch.label}` : 'Charger', noindex: true });

  // Like a real kiosk, go back to the start screen after a while.
  useEffect(() => {
    if (!done) return;
    const t = setTimeout(() => setDone(null), 20_000);
    return () => clearTimeout(t);
  }, [done]);

  if (isLoading) return <PageSpinner />;
  if (isError || !ch || !chargerId) {
    return (
      <Shell>
        <FormAlert>This charger doesn’t exist.</FormAlert>
      </Shell>
    );
  }

  const busy = pinCheckIn.isPending || qrCheckIn.isPending;
  const submitPin = async (value = pin) => {
    setError(null);
    try {
      setDone(await pinCheckIn.mutateAsync({ chargerId, pin: value }));
      setPin('');
    } catch (e) {
      setError(toApiError(e));
      setPin('');
    }
  };
  const submitScan = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    // Accept the scanned URL (…/check-in?t=TOKEN) or the bare token.
    let token = scan.trim();
    try {
      token = new URL(token).searchParams.get('t') ?? token;
    } catch {
      /* not a URL */
    }
    try {
      setDone(await qrCheckIn.mutateAsync({ token, chargerId }));
      setScan('');
    } catch (err) {
      setError(toApiError(err));
    }
  };
  const press = (k: string) => {
    if (busy || pin.length >= 6) return;
    const next = pin + k;
    setPin(next);
    if (next.length === 6) submitPin(next);
  };
  const PlugIcon = ch.current_type === 'DC' ? PlugZap : Plug;

  return (
    <Shell>
      <Card>
        <CardContent className="flex items-start justify-between gap-3 pt-6">
          <div>
            <p className="text-sm text-muted-foreground">{ch.station_name}</p>
            <h1 className="flex items-center gap-2 text-2xl">
              <PlugIcon className="size-6 text-primary" aria-hidden="true" /> Charger {ch.label}
            </h1>
            <p className="text-sm text-muted-foreground">
              {formatKw(ch.power_kw)} {ch.current_type} · {ch.connectors.map(connectorLabel).join(', ')}
            </p>
          </div>
          <StatusBadge status={ch.live_status} />
        </CardContent>
      </Card>

      {done ? (
        <Welcome res={done} onDone={() => setDone(null)} />
      ) : (
        <Card>
          <CardContent className="grid gap-4 pt-6">
            <div className="grid grid-cols-2 gap-1 rounded-lg bg-muted p-1" role="tablist" aria-label="Check-in method">
              {(['pin', 'qr'] as const).map((m) => (
                <button
                  key={m}
                  role="tab"
                  aria-selected={mode === m}
                  onClick={() => {
                    setMode(m);
                    setError(null);
                  }}
                  className={`min-h-touch rounded-md text-sm font-medium transition-colors ${mode === m ? 'bg-background shadow-sm' : 'text-muted-foreground hover:text-foreground'}`}
                >
                  {m === 'pin' ? 'Enter PIN' : 'Scan QR code'}
                </button>
              ))}
            </div>

            {error ? <FormAlert>{error.details?.pin ?? error.message}</FormAlert> : null}

            {mode === 'pin' ? (
              <>
                <p className="text-center text-sm text-muted-foreground">Enter the 6-digit PIN from your booking.</p>
                <div className="flex justify-center gap-2" aria-live="polite" aria-label={`${pin.length} of 6 digits entered`}>
                  {Array.from({ length: 6 }, (_, i) => (
                    <span
                      key={i}
                      className={`grid size-11 place-items-center rounded-md border-2 font-mono text-xl font-bold ${i < pin.length ? 'border-primary' : 'border-input'}`}
                      aria-hidden="true"
                    >
                      {i < pin.length ? '•' : ''}
                    </span>
                  ))}
                </div>
                <div className="grid grid-cols-3 gap-2">
                  {KEYS.map((k) => (
                    <Button key={k} variant="outline" size="lg" className="h-14 text-xl" disabled={busy} onClick={() => press(k)}>
                      {k}
                    </Button>
                  ))}
                  <Button variant="ghost" size="lg" className="h-14" disabled={busy || !pin} onClick={() => setPin('')}>
                    Clear
                  </Button>
                  <Button variant="outline" size="lg" className="h-14 text-xl" disabled={busy} onClick={() => press('0')}>
                    0
                  </Button>
                  <Button variant="ghost" size="lg" className="h-14" disabled={busy || !pin} onClick={() => setPin(pin.slice(0, -1))} aria-label="Delete last digit">
                    <Delete aria-hidden="true" />
                  </Button>
                </div>
                {busy ? (
                  <p className="flex items-center justify-center gap-2 text-sm text-muted-foreground" role="status">
                    <Loader2 className="size-4 animate-spin" aria-hidden="true" /> Checking…
                  </p>
                ) : null}
              </>
            ) : (
              <form onSubmit={submitScan} className="grid gap-3">
                <p className="flex items-start gap-2 text-sm text-muted-foreground">
                  <ScanLine className="mt-0.5 size-4 shrink-0" aria-hidden="true" />
                  A real charger reads the code with its camera. In this demo, paste the link from the QR code (open your booking, “Show QR
                  code”, and scan it with another device), or simply scan it with your phone.
                </p>
                <Input value={scan} onChange={(e) => setScan(e.target.value)} placeholder="https://…/check-in?t=…" aria-label="Scanned code" required />
                <Button type="submit" disabled={busy || !scan.trim()}>
                  {busy ? <Loader2 className="animate-spin" aria-hidden="true" /> : <QrCode aria-hidden="true" />}
                  Check in
                </Button>
              </form>
            )}
          </CardContent>
        </Card>
      )}
    </Shell>
  );
}

/** /check-in?t=TOKEN: where the booking's QR code leads when scanned with a phone. */
export function QrCheckInPage() {
  const [params] = useSearchParams();
  const token = params.get('t') ?? '';
  const { qr } = useKioskCheckIn();
  usePageMeta({ title: 'Check in', noindex: true });
  const err = qr.error ? toApiError(qr.error) : null;

  return (
    <Shell>
      {qr.data ? (
        <Welcome res={qr.data} />
      ) : (
        <Card>
          <CardContent className="grid gap-4 pt-6 text-center">
            <span className="mx-auto grid size-14 place-items-center rounded-full bg-secondary text-primary">
              <QrCode className="size-7" aria-hidden="true" />
            </span>
            <h1 className="text-2xl">Check in to your booking</h1>
            {!token ? (
              <FormAlert>This link is missing its check-in code. Scan the QR code in your booking again.</FormAlert>
            ) : (
              <>
                <p className="text-muted-foreground">Plug your car in at your booked charger, then start charging.</p>
                {err ? <FormAlert>{err.message}</FormAlert> : null}
                <Button variant="cta" size="lg" disabled={qr.isPending} onClick={() => qr.mutate({ token })}>
                  {qr.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : <BatteryCharging aria-hidden="true" />}
                  Start charging
                </Button>
              </>
            )}
          </CardContent>
        </Card>
      )}
    </Shell>
  );
}
