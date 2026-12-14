import { zodResolver } from '@hookform/resolvers/zod';
import { Button, Card, Field, Input, NativeSelect, Textarea } from '@chargespot/ui';
import { CheckCircle2, Clock, Loader2, Mail, MapPin } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { useForm } from 'react-hook-form';
import { Link, useSearchParams } from 'react-router-dom';
import { toast } from 'sonner';
import { z } from 'zod';
import { PageHeader } from '@/components/common/PageHeader';
import { api, toApiError } from '@/lib/api';
import { applyServerErrors } from '@/lib/forms';
import { usePageMeta } from '@/lib/seo';

const TOPICS = {
  general: 'General question',
  booking: 'Help with a booking',
  station: 'Problem at a station',
  operator: 'I run a charging station',
  vehicle: 'My car is missing',
} as const;

const schema = z.object({
  name: z.string().trim().min(2, 'Enter your name').max(120),
  email: z.string().trim().email('Enter a valid email address').max(254),
  topic: z.enum(Object.keys(TOPICS) as [keyof typeof TOPICS, ...(keyof typeof TOPICS)[]]),
  subject: z.string().trim().min(2, 'Add a short subject').max(160),
  message: z.string().trim().min(10, 'Tell us a little more (at least 10 characters)').max(5000, 'Keep it under 5000 characters'),
  website: z.string().max(200).optional(),
});
type Values = z.infer<typeof schema>;

export function ContactPage() {
  usePageMeta({ title: 'Contact us', description: 'Questions about ChargeSpot, a booking, or listing your charging station? Send us a message.' });
  const [params] = useSearchParams();
  const [sent, setSent] = useState<string | null>(null);
  const sentHeading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (sent) sentHeading.current?.focus();
  }, [sent]);
  const initialTopic = (params.get('topic') as keyof typeof TOPICS) in TOPICS ? (params.get('topic') as keyof typeof TOPICS) : 'general';
  const form = useForm<Values>({
    resolver: zodResolver(schema),
    defaultValues: { name: '', email: '', topic: initialTopic, subject: '', message: '', website: '' },
  });
  const { register, handleSubmit, formState, reset, watch, setError } = form;
  const errors = formState.errors;
  const messageLength = watch('message')?.length ?? 0;

  const onSubmit = handleSubmit(async (v) => {
    try {
      const { data } = await api.post<{ message: string }>('/contact', {
        name: v.name,
        email: v.email,
        subject: `[${TOPICS[v.topic]}] ${v.subject}`,
        message: v.message,
        website: v.website,
      });
      setSent(data.message);
      reset();
    } catch (e) {
      const err = toApiError(e);
      if (!applyServerErrors(err, setError)) {
        toast.error(err.code === 'rate_limited' ? 'You’ve sent several messages already. Please wait a minute.' : err.message);
      }
    }
  });

  return (
    <>
      <PageHeader eyebrow="Contact" title="We’re here to help">
        Questions about a booking, a station, or adding your charger to ChargeSpot — send us a message.
      </PageHeader>
      <div className="container grid gap-10 py-16 lg:grid-cols-[1fr_20rem]">
        <Card className="p-6 sm:p-8">
          {sent ? (
            <div role="status" className="flex flex-col items-start gap-4">
              <CheckCircle2 className="size-10 text-status-available" aria-hidden="true" />
              <h2 ref={sentHeading} tabIndex={-1} className="scroll-mt-24 text-2xl outline-none">
                Message sent
              </h2>
              <p className="text-muted-foreground">{sent}</p>
              <Button variant="outline" onClick={() => setSent(null)}>
                Send another message
              </Button>
            </div>
          ) : (
            <form onSubmit={onSubmit} noValidate className="grid gap-5">
              <h2 className="text-xl">Send a message</h2>
              <div className="grid gap-5 sm:grid-cols-2">
                <Field label="Your name" error={errors.name?.message} required>
                  <Input autoComplete="name" {...register('name')} />
                </Field>
                <Field label="Email" error={errors.email?.message} required>
                  <Input type="email" autoComplete="email" inputMode="email" {...register('email')} />
                </Field>
              </div>
              <Field label="Topic" error={errors.topic?.message}>
                <NativeSelect {...register('topic')}>
                  {Object.entries(TOPICS).map(([k, label]) => (
                    <option key={k} value={k}>
                      {label}
                    </option>
                  ))}
                </NativeSelect>
              </Field>
              <Field label="Subject" error={errors.subject?.message} required>
                <Input {...register('subject')} />
              </Field>
              <Field label="Message" error={errors.message?.message} hint={`${messageLength} / 5000 characters`} required>
                <Textarea rows={6} {...register('message')} />
              </Field>
              {/* Honeypot: hidden from people and assistive tech; bots tend to fill it in. */}
              <div className="hidden" aria-hidden="true">
                <label>
                  Website
                  <input tabIndex={-1} autoComplete="off" {...register('website')} />
                </label>
              </div>
              <p className="text-xs text-muted-foreground">
                We use your details only to reply to this message. See our{' '}
                <Link to="/privacy" className="text-primary underline underline-offset-2">
                  privacy policy
                </Link>
                .
              </p>
              <Button type="submit" disabled={formState.isSubmitting} className="w-full sm:w-auto sm:justify-self-start">
                {formState.isSubmitting ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
                {formState.isSubmitting ? 'Sending…' : 'Send message'}
              </Button>
            </form>
          )}
        </Card>
        <aside className="grid content-start gap-4" aria-label="Other ways to reach us">
          {[
            { icon: Mail, title: 'Email', body: 'support@chargespot.local (demo address)' },
            { icon: MapPin, title: 'Office', body: 'Colombo 03, Sri Lanka' },
            { icon: Clock, title: 'Support hours', body: 'Mon–Sat, 8 am – 8 pm (Sri Lanka time)' },
          ].map((c) => (
            <Card key={c.title} className="flex gap-4 p-5">
              <span className="grid size-11 shrink-0 place-items-center rounded-lg bg-secondary text-secondary-foreground">
                <c.icon className="size-5" aria-hidden="true" />
              </span>
              <div>
                <h3 className="font-semibold">{c.title}</h3>
                <p className="text-sm text-muted-foreground">{c.body}</p>
              </div>
            </Card>
          ))}
        </aside>
      </div>
    </>
  );
}
