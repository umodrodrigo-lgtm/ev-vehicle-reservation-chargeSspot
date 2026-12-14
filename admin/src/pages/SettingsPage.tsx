import { Button, Field, Input, NativeSelect } from '@chargespot/ui';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Loader2 } from 'lucide-react';
import { useEffect, useState } from 'react';
import { toast } from 'sonner';
import { ErrorBox, FormAlert, PageHeader, Panel, Spinner } from '@/components/common';
import { api, toApiError, type ApiError } from '@/lib/api';
import { formatDateTime } from '@/lib/format';
import { usePageTitle } from '@/lib/hooks';
import type { BookingRules } from '@/lib/types';

type NumKey = Exclude<keyof BookingRules, 'updated_at' | 'slot_minutes'>;

const FIELDS: { key: NumKey; label: string; hint: string; unit: string; min: number; max: number }[] = [
  { key: 'min_booking_minutes', label: 'Shortest booking', hint: 'At least 5 minutes.', unit: 'min', min: 5, max: 720 },
  { key: 'max_booking_minutes', label: 'Longest booking', hint: 'Up to 12 hours.', unit: 'min', min: 5, max: 720 },
  { key: 'buffer_minutes', label: 'Gap between bookings', hint: 'Kept free on a charger between two bookings.', unit: 'min', min: 0, max: 60 },
  { key: 'max_advance_days', label: 'Book ahead', hint: 'How far ahead drivers can book.', unit: 'days', min: 1, max: 90 },
  { key: 'hold_minutes', label: 'Hold time', hint: 'How long a slot is held while the driver confirms.', unit: 'min', min: 1, max: 30 },
  { key: 'grace_minutes', label: 'Late arrival grace', hint: 'Check-in stays open this long after the start.', unit: 'min', min: 0, max: 60 },
  { key: 'cancel_cutoff_minutes', label: 'Free cancellation until', hint: 'Minutes before the start; later cancellations aren’t allowed.', unit: 'min', min: 0, max: 1440 },
  { key: 'max_strikes', label: 'Missed bookings before pause', hint: 'No-shows that pause a driver’s booking.', unit: 'strikes', min: 1, max: 10 },
  { key: 'block_days', label: 'Booking pause', hint: 'How long the pause lasts.', unit: 'days', min: 1, max: 90 },
];

export function SettingsPage() {
  usePageTitle('Booking rules');
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ['booking-rules'], queryFn: async () => (await api.get<BookingRules>('/admin/settings/booking-rules')).data });
  const [v, setV] = useState<BookingRules | null>(null);
  const [error, setError] = useState<ApiError | null>(null);
  useEffect(() => {
    if (q.data) setV(q.data);
  }, [q.data]);
  const save = useMutation({
    mutationFn: async (body: BookingRules) => (await api.put<BookingRules>('/admin/settings/booking-rules', body)).data,
    onSuccess: (d) => qc.setQueryData(['booking-rules'], d),
  });

  if (q.isLoading || (!v && !q.isError)) return <Spinner />;
  if (q.isError || !v) return <ErrorBox error={q.error} onRetry={() => q.refetch()} />;
  const dirty = JSON.stringify(v) !== JSON.stringify(q.data);
  const fieldErr = (k: string) => error?.details?.[k] as string | undefined;

  return (
    <>
      <PageHeader
        title="Booking rules"
        description={<>Apply to new bookings straight away. Existing bookings keep the rules they were made under.{q.data?.updated_at ? ` Last changed ${formatDateTime(q.data.updated_at)}.` : ''}</>}
      />
      <Panel className="p-4 sm:p-6">
        <form
          className="grid gap-5"
          onSubmit={async (e) => {
            e.preventDefault();
            setError(null);
            try {
              await save.mutateAsync(v);
              toast.success('Booking rules saved');
            } catch (e2) {
              setError(toApiError(e2));
            }
          }}
        >
          {error && !error.details ? <FormAlert>{error.message}</FormAlert> : null}
          <div className="grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
            <Field label="Time step" hint="Booking times snap to this." error={fieldErr('slot_minutes')}>
              <NativeSelect value={v.slot_minutes} onChange={(e) => setV({ ...v, slot_minutes: Number(e.target.value) })}>
                {[5, 10, 15, 20, 30, 60].map((n) => (
                  <option key={n} value={n}>
                    {n} minutes
                  </option>
                ))}
              </NativeSelect>
            </Field>
            {FIELDS.map((fd) => (
              <Field key={fd.key} label={`${fd.label} (${fd.unit})`} hint={fd.hint} error={fieldErr(fd.key)}>
                <Input
                  type="number"
                  inputMode="numeric"
                  min={fd.min}
                  max={fd.max}
                  value={Number.isNaN(v[fd.key]) ? '' : v[fd.key]}
                  onChange={(e) => setV({ ...v, [fd.key]: e.target.value === '' ? NaN : Number(e.target.value) })}
                />
              </Field>
            ))}
          </div>
          <div className="flex gap-2">
            <Button type="submit" disabled={!dirty || save.isPending}>
              {save.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
              Save rules
            </Button>
            <Button type="button" variant="outline" disabled={!dirty} onClick={() => (setV(q.data!), setError(null))}>
              Reset
            </Button>
          </div>
        </form>
      </Panel>
    </>
  );
}
