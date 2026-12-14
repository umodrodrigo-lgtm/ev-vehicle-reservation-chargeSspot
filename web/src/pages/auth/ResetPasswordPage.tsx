import { zodResolver } from '@hookform/resolvers/zod';
import { Button, Field } from '@chargespot/ui';
import { Loader2 } from 'lucide-react';
import { useState } from 'react';
import { useForm } from 'react-hook-form';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { toast } from 'sonner';
import { z } from 'zod';
import { FormAlert } from '@/components/common/FormAlert';
import { PasswordInput } from '@/components/common/PasswordInput';
import { api, toApiError } from '@/lib/api';
import { applyServerErrors } from '@/lib/forms';
import { usePageMeta } from '@/lib/seo';
import { passwordSchema } from '@/lib/validation';
import { AuthLayout } from './AuthLayout';

const schema = z
  .object({ password: passwordSchema, confirm: z.string() })
  .refine((v) => v.password === v.confirm, { path: ['confirm'], message: 'Passwords don’t match' });

export function ResetPasswordPage() {
  usePageMeta({ title: 'Choose a new password', noindex: true });
  const [params] = useSearchParams();
  const token = params.get('token') ?? '';
  const navigate = useNavigate();
  const [formError, setFormError] = useState<string | null>(null);
  const { register, handleSubmit, formState, setError } = useForm<z.infer<typeof schema>>({
    resolver: zodResolver(schema),
    defaultValues: { password: '', confirm: '' },
  });

  const onSubmit = handleSubmit(async (v) => {
    setFormError(null);
    try {
      await api.post('/auth/reset-password', { token, password: v.password });
      toast.success('Password updated. Sign in with your new password.');
      navigate('/login', { replace: true });
    } catch (e) {
      const err = toApiError(e);
      if (err.code === 'invalid_reset_token') setFormError('This reset link is invalid or has expired. Request a new one.');
      else if (!applyServerErrors(err, setError)) setFormError(err.message);
    }
  });

  return (
    <AuthLayout
      title="Choose a new password"
      subtitle="For your security, this signs you out on all devices."
      footer={
        <Link to="/forgot-password" className="font-medium text-primary underline-offset-2 hover:underline">
          Request a new link
        </Link>
      }
    >
      {!token ? (
        <FormAlert>This reset link is incomplete. Open the link from your email again, or request a new one.</FormAlert>
      ) : (
        <form onSubmit={onSubmit} noValidate className="grid gap-5">
          {formError ? <FormAlert>{formError}</FormAlert> : null}
          <Field label="New password" hint="8–72 characters with a letter and a number." error={formState.errors.password?.message} required>
            <PasswordInput autoComplete="new-password" autoFocus {...register('password')} />
          </Field>
          <Field label="Confirm new password" error={formState.errors.confirm?.message} required>
            <PasswordInput autoComplete="new-password" {...register('confirm')} />
          </Field>
          <Button type="submit" size="lg" disabled={formState.isSubmitting}>
            {formState.isSubmitting ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
            Update password
          </Button>
        </form>
      )}
    </AuthLayout>
  );
}
