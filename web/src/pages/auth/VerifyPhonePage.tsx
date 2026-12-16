import { Button, Field, Input } from '@chargespot/ui';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { CheckCircle2, Loader2, Phone, PhoneCall, PhoneMissed, PhoneOff } from 'lucide-react';
import { useEffect, useState, type FormEvent } from 'react';
import { Navigate, useNavigate, useSearchParams } from 'react-router-dom';
import { toast } from 'sonner';
import { safeNext, useAuth } from '@/auth/AuthProvider';
import { needsPhoneVerification } from '@/auth/RequireAuth';
import { PageSpinner } from '@/components/common/States';
import { FormAlert } from '@/components/common/FormAlert';
import { api, toApiError } from '@/lib/api';
import { usePageMeta } from '@/lib/seo';
import type { CallStatus, PhoneVerificationStatus, User } from '@/lib/types';
import { phoneSchema } from '@/lib/validation';
import { AuthLayout } from './AuthLayout';

const ACTIVE: CallStatus[] = ['queued', 'ringing', 'answered'];

const CALL_TEXT: Record<CallStatus, { text: string; tone: 'live' | 'ok' | 'bad' }> = {
  queued: { text: 'Placing the call…', tone: 'live' },
  ringing: { text: 'Your phone is ringing. Answer it to hear your code.', tone: 'live' },
  answered: { text: 'Call answered. Listen for your 4-digit code (press 1 to hear it again).', tone: 'live' },
  completed: { text: 'Call ended. Enter the code you heard.', tone: 'ok' },
  no_answer: { text: 'You didn’t answer the call. Request a new one when you’re ready.', tone: 'bad' },
  busy: { text: 'Your line was busy. Request a new call in a moment.', tone: 'bad' },
  failed: { text: 'We couldn’t complete the call. Please request a new one.', tone: 'bad' },
};

/** "+94771234567" -> "+94 77 123 4567" */
function formatPhone(p: string | null | undefined) {
  const m = p?.match(/^\+94(\d{2})(\d{3})(\d{4})$/);
  return m ? `+94 ${m[1]} ${m[2]} ${m[3]}` : (p ?? '');
}

/** Seconds left until `until` (ms timestamp), ticking every second. */
function useCountdown(until: number) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    setNow(Date.now());
    if (until <= Date.now()) return;
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, [until]);
  return Math.max(0, Math.ceil((until - now) / 1000));
}

export function VerifyPhonePage() {
  usePageMeta({ title: 'Verify your mobile number', noindex: true });
  const { user, updateUser, logout } = useAuth();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const next = safeNext(params.get('next'));

  const status = useQuery({
    queryKey: ['phone-status'],
    queryFn: async () => (await api.get<PhoneVerificationStatus>('/auth/phone/status')).data,
    enabled: needsPhoneVerification(user),
    staleTime: 0,
    // Live updates arrive over the WebSocket; polling is the fallback while a call is in progress.
    refetchInterval: (q) => (q.state.data?.verification && ACTIVE.includes(q.state.data.verification.call_status) ? 2500 : false),
  });

  const [calling, setCalling] = useState(false);
  const [callError, setCallError] = useState<string | null>(null);
  const [code, setCode] = useState('');
  const [codeError, setCodeError] = useState<string | null>(null);
  const [verifying, setVerifying] = useState(false);
  const [editing, setEditing] = useState(false);

  const data = status.data;
  const v = data?.verification ?? null;
  const resendAt = data?.resend_after_seconds ? status.dataUpdatedAt + data.resend_after_seconds * 1000 : 0;
  const wait = useCountdown(resendAt);
  const expiresIn = useCountdown(v ? new Date(v.expires_at).getTime() : 0);

  if (!user) return <PageSpinner />;
  if (!needsPhoneVerification(user)) return <Navigate to={next} replace />;

  const callMe = async () => {
    setCallError(null);
    setCodeError(null);
    setCalling(true);
    try {
      const { data } = await api.post<PhoneVerificationStatus>('/auth/phone/call', {});
      qc.setQueryData(['phone-status'], data);
      setCode('');
    } catch (e) {
      const err = toApiError(e);
      setCallError(err.message);
      if (err.code === 'phone_already_verified') {
        const { data: me } = await api.get<User>('/me');
        updateUser(me);
      }
      void status.refetch();
    } finally {
      setCalling(false);
    }
  };

  const verify = async (e: FormEvent) => {
    e.preventDefault();
    if (!/^\d{4}$/.test(code)) {
      setCodeError('Enter the 4-digit code from the call.');
      return;
    }
    setCodeError(null);
    setVerifying(true);
    try {
      const { data } = await api.post<{ user: User }>('/auth/phone/verify', { code });
      toast.success('Mobile number verified. You’re all set!');
      updateUser(data.user);
      navigate(next, { replace: true });
    } catch (e) {
      const err = toApiError(e);
      const left = Number((err.details as Record<string, unknown> | undefined)?.attempts_left);
      setCodeError(err.code === 'code_incorrect' && left ? `${err.message} ${left} attempt${left === 1 ? '' : 's'} left.` : err.message);
      setCode('');
      void status.refetch();
    } finally {
      setVerifying(false);
    }
  };

  const active = !!v && ACTIVE.includes(v.call_status);
  const canEnterCode = !!v && !v.expired && v.attempts_left > 0 && v.call_status !== 'failed';
  const call = v ? CALL_TEXT[v.call_status] : null;
  const CallIcon = !call ? Phone : call.tone === 'live' ? PhoneCall : call.tone === 'ok' ? CheckCircle2 : v?.call_status === 'no_answer' ? PhoneMissed : PhoneOff;

  return (
    <AuthLayout
      title="Verify your mobile number"
      subtitle={
        <>
          We’ll call <strong className="text-foreground">{formatPhone(user.phone)}</strong> and read you a 4-digit code.
        </>
      }
      footer={
        <button type="button" onClick={() => void logout()} className="font-medium text-primary underline-offset-2 hover:underline">
          Sign out
        </button>
      }
    >
      <div className="grid gap-6">
        {editing ? (
          <ChangeNumber
            current={user.phone}
            onDone={(u) => {
              setEditing(false);
              if (u) {
                updateUser(u);
                setCode('');
                void qc.invalidateQueries({ queryKey: ['phone-status'] });
              }
            }}
          />
        ) : (
          <div className="flex items-center justify-between gap-3 rounded-md border bg-card p-3 text-sm">
            <span>
              <span className="text-muted-foreground">Calling </span>
              <span className="font-medium">{formatPhone(user.phone) || 'no number yet'}</span>
            </span>
            <Button type="button" variant="ghost" size="sm" onClick={() => setEditing(true)} disabled={active}>
              Change
            </Button>
          </div>
        )}

        {status.isLoading ? (
          <div className="flex justify-center py-4">
            <Loader2 className="size-5 animate-spin text-muted-foreground" aria-label="Loading" />
          </div>
        ) : (
          <>
            {call ? (
              <div
                role="status"
                aria-live="polite"
                className={
                  call.tone === 'bad'
                    ? 'flex gap-3 rounded-md border border-destructive/40 bg-status-offline-bg p-3 text-sm text-status-offline'
                    : 'flex gap-3 rounded-md border border-primary/30 bg-primary/5 p-3 text-sm'
                }
              >
                <CallIcon className={call.tone === 'live' ? 'mt-0.5 size-4 shrink-0 animate-pulse text-primary' : 'mt-0.5 size-4 shrink-0'} aria-hidden="true" />
                <span>{call.text}</span>
              </div>
            ) : null}
            {callError ? <FormAlert>{callError}</FormAlert> : null}

            {canEnterCode ? (
              <form onSubmit={verify} noValidate className="grid gap-4">
                <Field
                  label="Code from the call"
                  error={codeError ?? undefined}
                  hint={v ? (expiresIn > 0 ? `Expires in ${Math.floor(expiresIn / 60)}:${String(expiresIn % 60).padStart(2, '0')} · ${v.attempts_left} attempt${v.attempts_left === 1 ? '' : 's'} left` : 'This code has expired.') : undefined}
                >
                  <Input
                    value={code}
                    onChange={(e) => setCode(e.target.value.replace(/\D/g, '').slice(0, 4))}
                    inputMode="numeric"
                    autoComplete="one-time-code"
                    pattern="\d{4}"
                    maxLength={4}
                    placeholder="• • • •"
                    autoFocus
                    className="h-14 text-center font-mono text-2xl tracking-[0.6em]"
                  />
                </Field>
                <Button type="submit" size="lg" disabled={verifying || code.length !== 4}>
                  {verifying ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
                  {verifying ? 'Checking…' : 'Verify number'}
                </Button>
              </form>
            ) : v && !active ? (
              codeError ? <FormAlert>{codeError}</FormAlert> : v.expired || v.attempts_left === 0 ? <FormAlert>This code can’t be used any more. Request a new call.</FormAlert> : null
            ) : null}

            <Button
              type="button"
              size="lg"
              variant={v ? 'outline' : 'cta'}
              onClick={() => void callMe()}
              disabled={calling || wait > 0 || active || !user.phone}
            >
              {calling ? <Loader2 className="animate-spin" aria-hidden="true" /> : <PhoneCall aria-hidden="true" />}
              {calling ? 'Calling…' : wait > 0 ? `Call me again in ${wait}s` : v ? 'Call me again' : 'Call me now'}
            </Button>
            <p className="text-xs text-muted-foreground">
              The call comes from ChargeSpot’s number. You can request up to {data?.max_calls_per_hour ?? 3} calls an hour; each new call replaces the
              previous code.
            </p>
            {import.meta.env.DEV ? (
              <p className="rounded-md border border-dashed p-3 text-xs text-muted-foreground">
                Development: no real call is made yet. The code is printed in the API log (“fake voice call”).
              </p>
            ) : null}
          </>
        )}
      </div>
    </AuthLayout>
  );
}

function ChangeNumber({ current, onDone }: { current: string | null; onDone: (u?: User) => void }) {
  const [value, setValue] = useState(current?.replace(/^\+94/, '0') ?? '');
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const save = async (e: FormEvent) => {
    e.preventDefault();
    const parsed = phoneSchema.safeParse(value);
    if (!parsed.success) {
      setError(parsed.error.issues[0]?.message ?? 'Enter a valid mobile number');
      return;
    }
    setSaving(true);
    try {
      const { data } = await api.patch<User>('/me', { phone: parsed.data });
      onDone(data);
    } catch (err) {
      const apiErr = toApiError(err);
      setError(String(apiErr.details?.phone ?? apiErr.message));
    } finally {
      setSaving(false);
    }
  };

  return (
    <form onSubmit={save} noValidate className="grid gap-3 rounded-md border bg-card p-3">
      <Field label="New mobile number" error={error ?? undefined} required>
        <Input type="tel" inputMode="tel" autoComplete="tel" placeholder="077 123 4567" value={value} onChange={(e) => setValue(e.target.value)} autoFocus />
      </Field>
      <div className="flex justify-end gap-2">
        <Button type="button" variant="ghost" size="sm" onClick={() => onDone()}>
          Cancel
        </Button>
        <Button type="submit" size="sm" disabled={saving}>
          {saving ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
          Save number
        </Button>
      </div>
    </form>
  );
}
