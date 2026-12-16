import { zodResolver } from '@hookform/resolvers/zod';
import { Button, Card, CardContent, CardDescription, CardHeader, CardTitle, Field, Input, Switch, ThemeToggle } from '@chargespot/ui';
import { Loader2, LogOut } from 'lucide-react';
import { useId } from 'react';
import { Controller, useForm } from 'react-hook-form';
import { useNavigate } from 'react-router-dom';
import { toast } from 'sonner';
import { z } from 'zod';
import { useAuth } from '@/auth/AuthProvider';
import { PasswordInput } from '@/components/common/PasswordInput';
import { AppPage } from '@/components/layout/AppLayout';
import { api, toApiError } from '@/lib/api';
import { formatDateTime } from '@/lib/format';
import { applyServerErrors } from '@/lib/forms';
import { usePageMeta } from '@/lib/seo';
import type { User } from '@/lib/types';
import { optionalPhoneSchema, passwordSchema } from '@/lib/validation';

const profileSchema = z.object({
  full_name: z.string().trim().min(2, 'Enter your name').max(120),
  phone: optionalPhoneSchema,
  notify_email: z.boolean(),
  notify_in_app: z.boolean(),
});

function SwitchRow({ label, hint, checked, onChange }: { label: string; hint: string; checked: boolean; onChange: (v: boolean) => void }) {
  const id = useId();
  return (
    <div className="flex items-center justify-between gap-4 py-3">
      <div>
        <label htmlFor={id} className="text-sm font-medium">
          {label}
        </label>
        <p id={`${id}-hint`} className="text-sm text-muted-foreground">
          {hint}
        </p>
      </div>
      <Switch id={id} checked={checked} onCheckedChange={onChange} aria-describedby={`${id}-hint`} />
    </div>
  );
}

function ProfileForm({ user }: { user: User }) {
  const { updateUser } = useAuth();
  const { register, handleSubmit, control, formState, setError, reset } = useForm<z.infer<typeof profileSchema>>({
    resolver: zodResolver(profileSchema),
    values: { full_name: user.full_name, phone: user.phone ?? '', notify_email: user.notify_email, notify_in_app: user.notify_in_app },
  });
  const errors = formState.errors;

  const submit = handleSubmit(async (v) => {
    try {
      const { data } = await api.patch<User>('/me', { ...v, phone: v.phone || undefined });
      updateUser(data);
      reset({ full_name: data.full_name, phone: data.phone ?? '', notify_email: data.notify_email, notify_in_app: data.notify_in_app });
      toast.success('Profile saved');
    } catch (e) {
      const err = toApiError(e);
      if (!applyServerErrors(err, setError)) toast.error(err.message);
    }
  });

  return (
    <form onSubmit={submit} noValidate className="grid gap-4">
      <Field label="Full name" error={errors.full_name?.message} required>
        <Input autoComplete="name" {...register('full_name')} />
      </Field>
      <Field label="Email">
        <Input value={user.email} readOnly disabled autoComplete="email" />
      </Field>
      <Field
        label="Mobile number"
        hint={user.phone ? 'Used to sign in and for booking reminders. A new number must be verified with a call before you can keep using the app.' : 'Optional. Lets you sign in with your phone.'}
        error={errors.phone?.message}
      >
        <Input type="tel" inputMode="tel" autoComplete="tel" placeholder="077 123 4567" {...register('phone')} />
      </Field>
      <fieldset className="mt-2">
        <legend className="text-sm font-semibold">Notifications</legend>
        <div className="divide-y">
          <Controller
            control={control}
            name="notify_in_app"
            render={({ field }) => (
              <SwitchRow label="In-app notifications" hint="Booking confirmations, reminders and charging updates." checked={field.value} onChange={field.onChange} />
            )}
          />
          <Controller
            control={control}
            name="notify_email"
            render={({ field }) => (
              <SwitchRow label="Email notifications" hint="A copy of important booking updates by email." checked={field.value} onChange={field.onChange} />
            )}
          />
        </div>
      </fieldset>
      <div>
        <Button type="submit" disabled={formState.isSubmitting || !formState.isDirty}>
          {formState.isSubmitting ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
          Save profile
        </Button>
      </div>
    </form>
  );
}

const passwordFormSchema = z
  .object({
    current_password: z.string().min(1, 'Enter your current password'),
    new_password: passwordSchema,
    confirm: z.string(),
  })
  .refine((v) => v.new_password === v.confirm, { path: ['confirm'], message: 'Passwords don’t match' })
  .refine((v) => v.new_password !== v.current_password, { path: ['new_password'], message: 'Choose a password different from your current one' });

function PasswordForm() {
  const { logout } = useAuth();
  const navigate = useNavigate();
  const { register, handleSubmit, formState, setError } = useForm<z.infer<typeof passwordFormSchema>>({
    resolver: zodResolver(passwordFormSchema),
    defaultValues: { current_password: '', new_password: '', confirm: '' },
  });
  const errors = formState.errors;

  const submit = handleSubmit(async (v) => {
    try {
      await api.put('/me/password', { current_password: v.current_password, new_password: v.new_password });
      // The API revokes every session, including this one: sign in again with the new password.
      await logout().catch(() => undefined);
      toast.success('Password changed. Please sign in with your new password.');
      navigate('/login', { replace: true });
    } catch (e) {
      const err = toApiError(e);
      if (!applyServerErrors(err, setError)) toast.error(err.message);
    }
  });

  return (
    <form onSubmit={submit} noValidate className="grid gap-4">
      <Field label="Current password" error={errors.current_password?.message} required>
        <PasswordInput autoComplete="current-password" {...register('current_password')} />
      </Field>
      <Field label="New password" hint="8+ characters with a letter and a number." error={errors.new_password?.message} required>
        <PasswordInput autoComplete="new-password" {...register('new_password')} />
      </Field>
      <Field label="Confirm new password" error={errors.confirm?.message} required>
        <PasswordInput autoComplete="new-password" {...register('confirm')} />
      </Field>
      <p className="text-sm text-muted-foreground">You’ll be signed out on all devices.</p>
      <div>
        <Button type="submit" variant="outline" disabled={formState.isSubmitting}>
          {formState.isSubmitting ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
          Change password
        </Button>
      </div>
    </form>
  );
}

export function ProfilePage() {
  usePageMeta({ title: 'Profile & settings', noindex: true });
  const { user, logout } = useAuth();
  const navigate = useNavigate();
  if (!user) return null;

  return (
    <AppPage title="Profile & settings" description={`Member since ${formatDateTime(user.created_at, { dateStyle: 'long' })}`}>
      <div className="grid max-w-3xl gap-6">
        {user.no_show_strikes > 0 || user.booking_blocked_until ? (
          <Card className="border-status-reserved/40 bg-status-reserved-bg">
            <CardContent className="p-4 text-sm">
              {user.booking_blocked_until && new Date(user.booking_blocked_until) > new Date()
                ? `Booking is paused until ${formatDateTime(user.booking_blocked_until)} after repeated no-shows.`
                : `You have ${user.no_show_strikes} no-show strike${user.no_show_strikes === 1 ? '' : 's'}. Cancel bookings you can’t make to avoid a booking pause.`}
            </CardContent>
          </Card>
        ) : null}
        <Card>
          <CardHeader>
            <CardTitle>Profile</CardTitle>
            <CardDescription>Your name appears on reviews as first name and last initial.</CardDescription>
          </CardHeader>
          <CardContent>
            <ProfileForm user={user} />
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>Appearance</CardTitle>
            <CardDescription>Choose light, dark, or follow your device.</CardDescription>
          </CardHeader>
          <CardContent>
            <ThemeToggle />
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>Password</CardTitle>
          </CardHeader>
          <CardContent>
            <PasswordForm />
          </CardContent>
        </Card>
        <div>
          <Button
            variant="ghost"
            className="text-destructive hover:text-destructive"
            onClick={async () => {
              await logout();
              navigate('/', { replace: true });
            }}
          >
            <LogOut aria-hidden="true" /> Sign out
          </Button>
        </div>
      </div>
    </AppPage>
  );
}
