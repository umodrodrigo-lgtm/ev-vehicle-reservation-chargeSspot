import { zodResolver } from '@hookform/resolvers/zod';
import { Button, Field, Input } from '@chargespot/ui';
import { Loader2 } from 'lucide-react';
import { useState } from 'react';
import { useForm } from 'react-hook-form';
import { Link } from 'react-router-dom';
import { z } from 'zod';
import { FormAlert } from '@/components/common/FormAlert';
import { api, toApiError } from '@/lib/api';
import { usePageMeta } from '@/lib/seo';
import { AuthLayout } from './AuthLayout';

const schema = z.object({ email: z.string().trim().email('Enter the email address you signed up with') });

export function ForgotPasswordPage() {
  usePageMeta({ title: 'Reset your password', noindex: true });
  const [sentTo, setSentTo] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  const { register, handleSubmit, formState } = useForm<z.infer<typeof schema>>({ resolver: zodResolver(schema), defaultValues: { email: '' } });

  const onSubmit = handleSubmit(async (v) => {
    setFormError(null);
    try {
      await api.post('/auth/forgot-password', v);
      setSentTo(v.email);
    } catch (e) {
      const err = toApiError(e);
      setFormError(err.code === 'rate_limited' ? 'Too many requests. Please wait a minute and try again.' : err.message);
    }
  });

  return (
    <AuthLayout
      title="Forgot your password?"
      subtitle="Enter your email and we’ll send you a link to choose a new one."
      footer={
        <Link to="/login" className="font-medium text-primary underline-offset-2 hover:underline">
          Back to sign in
        </Link>
      }
    >
      {sentTo ? (
        <FormAlert tone="success">
          If an account exists for <strong>{sentTo}</strong>, a reset link is on its way. It expires in 1 hour. Check your spam
          folder if it doesn’t arrive.
        </FormAlert>
      ) : (
        <form onSubmit={onSubmit} noValidate className="grid gap-5">
          {formError ? <FormAlert>{formError}</FormAlert> : null}
          <Field label="Email" error={formState.errors.email?.message} required>
            <Input type="email" inputMode="email" autoComplete="email" autoFocus {...register('email')} />
          </Field>
          <Button type="submit" size="lg" disabled={formState.isSubmitting}>
            {formState.isSubmitting ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
            Send reset link
          </Button>
        </form>
      )}
    </AuthLayout>
  );
}
