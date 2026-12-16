import { zodResolver } from '@hookform/resolvers/zod';
import { Button, Field, Input } from '@chargespot/ui';
import { Check, Loader2, X } from 'lucide-react';
import { useState } from 'react';
import { useForm } from 'react-hook-form';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { toast } from 'sonner';
import { z } from 'zod';
import { safeNext, useAuth } from '@/auth/AuthProvider';
import { FormAlert } from '@/components/common/FormAlert';
import { PasswordInput } from '@/components/common/PasswordInput';
import { toApiError } from '@/lib/api';
import { applyServerErrors } from '@/lib/forms';
import { usePageMeta } from '@/lib/seo';
import { VERIFY_PHONE_PATH } from '@/auth/RequireAuth';
import { passwordSchema, phoneSchema } from '@/lib/validation';
import { AuthLayout } from './AuthLayout';

const schema = z
  .object({
    full_name: z.string().trim().min(2, 'Enter your full name').max(120),
    email: z.string().trim().email('Enter a valid email address'),
    phone: phoneSchema,
    password: passwordSchema,
    confirm: z.string(),
    terms: z.literal(true, { errorMap: () => ({ message: 'Please accept the terms to continue' }) }),
  })
  .refine((v) => v.password === v.confirm, { path: ['confirm'], message: 'Passwords don’t match' });
type Values = z.input<typeof schema>;

function Rule({ ok, children }: { ok: boolean; children: string }) {
  return (
    <li className={ok ? 'flex items-center gap-1.5 text-status-available' : 'flex items-center gap-1.5 text-muted-foreground'}>
      {ok ? <Check className="size-3.5" aria-hidden="true" /> : <X className="size-3.5" aria-hidden="true" />}
      {children}
      <span className="sr-only">{ok ? ' (met)' : ' (not met)'}</span>
    </li>
  );
}

export function RegisterPage() {
  usePageMeta({ title: 'Create your account', description: 'Create a free ChargeSpot account to add your EV and reserve charging slots.' });
  const { register: signUp } = useAuth();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const [formError, setFormError] = useState<string | null>(null);
  const { register, handleSubmit, formState, watch, setError } = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { full_name: '', email: '', phone: '', password: '', confirm: '', terms: false as unknown as true },
  });
  const errors = formState.errors;
  const pw = watch('password') ?? '';

  const onSubmit = handleSubmit(async (v) => {
    setFormError(null);
    try {
      const user = await signUp({ full_name: v.full_name, email: v.email, phone: v.phone, password: v.password });
      toast.success(`Welcome to ChargeSpot, ${user.full_name.split(' ')[0]}! One last step: verify your mobile.`);
      navigate(`${VERIFY_PHONE_PATH}?next=${encodeURIComponent(safeNext(params.get('next')))}`, { replace: true });
    } catch (e) {
      const err = toApiError(e);
      if (err.code === 'email_taken') setError('email', { message: 'An account with this email already exists. Try signing in.' }, { shouldFocus: true });
      else if (err.code === 'phone_taken') setError('phone', { message: 'This mobile number is already registered.' }, { shouldFocus: true });
      else if (!applyServerErrors(err, setError)) setFormError(err.code === 'rate_limited' ? 'Too many attempts. Please wait a minute and try again.' : err.message);
    }
  });

  return (
    <AuthLayout
      title="Create your account"
      subtitle="Free, and takes under a minute. You’ll add your car next."
      footer={
        <>
          Already have an account?{' '}
          <Link to={`/login${params.get('next') ? `?next=${encodeURIComponent(params.get('next')!)}` : ''}`} className="font-medium text-primary underline-offset-2 hover:underline">
            Sign in
          </Link>
        </>
      }
    >
      <form onSubmit={onSubmit} noValidate className="grid gap-5">
        {formError ? <FormAlert>{formError}</FormAlert> : null}
        <Field label="Full name" error={errors.full_name?.message} required>
          <Input autoComplete="name" autoFocus {...register('full_name')} />
        </Field>
        <Field label="Email" error={errors.email?.message} required>
          <Input type="email" inputMode="email" autoComplete="email" {...register('email')} />
        </Field>
        <Field label="Mobile number" hint="We’ll call this number with a 4-digit code to verify it. Sri Lankan mobiles only." error={errors.phone?.message} required>
          <Input type="tel" inputMode="tel" autoComplete="tel" placeholder="077 123 4567" {...register('phone')} />
        </Field>
        <div className="grid gap-2">
          <Field label="Password" error={errors.password?.message} required>
            <PasswordInput autoComplete="new-password" {...register('password')} />
          </Field>
          <ul className="grid gap-1 text-xs" aria-label="Password requirements">
            <Rule ok={pw.length >= 8 && pw.length <= 72}>8–72 characters</Rule>
            <Rule ok={/[A-Za-z]/.test(pw)}>At least one letter</Rule>
            <Rule ok={/\d/.test(pw)}>At least one number</Rule>
          </ul>
        </div>
        <Field label="Confirm password" error={errors.confirm?.message} required>
          <PasswordInput autoComplete="new-password" {...register('confirm')} />
        </Field>
        <div className="grid gap-1">
          <label className="flex cursor-pointer items-start gap-3 text-sm">
            <input
              type="checkbox"
              className="mt-0.5 size-5 shrink-0 cursor-pointer accent-[hsl(var(--primary))]"
              aria-invalid={errors.terms ? true : undefined}
              aria-describedby={errors.terms ? 'terms-error' : undefined}
              {...register('terms')}
            />
            <span>
              I agree to the{' '}
              <Link to="/terms" target="_blank" className="font-medium text-primary underline underline-offset-2">
                terms of use
              </Link>{' '}
              and{' '}
              <Link to="/privacy" target="_blank" className="font-medium text-primary underline underline-offset-2">
                privacy policy
              </Link>
              .
            </span>
          </label>
          {errors.terms ? (
            <p id="terms-error" role="alert" className="text-sm font-medium text-destructive">
              {errors.terms.message}
            </p>
          ) : null}
        </div>
        <Button type="submit" size="lg" disabled={formState.isSubmitting}>
          {formState.isSubmitting ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
          {formState.isSubmitting ? 'Creating account…' : 'Create account'}
        </Button>
      </form>
    </AuthLayout>
  );
}
