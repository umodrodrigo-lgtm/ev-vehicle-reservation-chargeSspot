import { zodResolver } from '@hookform/resolvers/zod';
import { Button, Field, Input } from '@chargespot/ui';
import { Loader2 } from 'lucide-react';
import { useState } from 'react';
import { useForm } from 'react-hook-form';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { toast } from 'sonner';
import { z } from 'zod';
import { safeNext, useAuth } from '@/auth/AuthProvider';
import { FormAlert } from '@/components/common/FormAlert';
import { PasswordInput } from '@/components/common/PasswordInput';
import { toApiError } from '@/lib/api';
import { usePageMeta } from '@/lib/seo';
import { AuthLayout } from './AuthLayout';

const schema = z.object({
  identifier: z.string().trim().min(3, 'Enter your email or mobile number'),
  password: z.string().min(1, 'Enter your password'),
});
type Values = z.infer<typeof schema>;

export function LoginPage() {
  usePageMeta({ title: 'Sign in', description: 'Sign in to ChargeSpot to reserve EV charging slots.' });
  const { login } = useAuth();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const [formError, setFormError] = useState<string | null>(null);
  const { register, handleSubmit, formState } = useForm<Values>({ resolver: zodResolver(schema), defaultValues: { identifier: '', password: '' } });
  const errors = formState.errors;

  const onSubmit = handleSubmit(async (v) => {
    setFormError(null);
    try {
      const user = await login(v.identifier, v.password);
      toast.success(`Welcome back, ${user.full_name.split(' ')[0]}`);
      navigate(safeNext(params.get('next')), { replace: true });
    } catch (e) {
      const err = toApiError(e);
      setFormError(
        err.code === 'invalid_credentials'
          ? 'That email/mobile number and password don’t match. Check them and try again.'
          : err.code === 'account_blocked'
            ? 'This account is blocked. Contact support if you think this is a mistake.'
            : err.code === 'rate_limited'
              ? `Too many sign-in attempts. Try again in ${err.retryAfter ?? 60} seconds.`
              : err.message,
      );
    }
  });

  return (
    <AuthLayout
      title="Sign in"
      subtitle="Welcome back. Sign in to book chargers and manage your reservations."
      footer={
        <>
          New to ChargeSpot?{' '}
          <Link to={`/register${params.get('next') ? `?next=${encodeURIComponent(params.get('next')!)}` : ''}`} className="font-medium text-primary underline-offset-2 hover:underline">
            Create an account
          </Link>
        </>
      }
    >
      <form onSubmit={onSubmit} noValidate className="grid gap-5">
        {formError ? <FormAlert>{formError}</FormAlert> : null}
        <Field label="Email or mobile number" error={errors.identifier?.message} required>
          <Input autoComplete="username" autoFocus {...register('identifier')} />
        </Field>
        <div className="grid gap-2">
          <Field label="Password" error={errors.password?.message} required>
            <PasswordInput autoComplete="current-password" {...register('password')} />
          </Field>
          <Link to="/forgot-password" className="inline-flex min-h-10 items-center justify-self-end text-sm font-medium text-primary underline-offset-2 hover:underline">
            Forgot password?
          </Link>
        </div>
        <Button type="submit" size="lg" disabled={formState.isSubmitting}>
          {formState.isSubmitting ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
          {formState.isSubmitting ? 'Signing in…' : 'Sign in'}
        </Button>
      </form>
    </AuthLayout>
  );
}
