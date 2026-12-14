import { zodResolver } from '@hookform/resolvers/zod';
import {
  Badge,
  Button,
  Card,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Field,
  Input,
  Skeleton,
  Textarea,
} from '@chargespot/ui';
import { Car, HelpCircle, Loader2, Pencil, Plus, Star, Trash2 } from 'lucide-react';
import { useState } from 'react';
import { useForm } from 'react-hook-form';
import { Link } from 'react-router-dom';
import { toast } from 'sonner';
import { z } from 'zod';
import { EmptyState, ErrorState } from '@/components/common/States';
import { AppPage } from '@/components/layout/AppLayout';
import { SpecGrid } from '@/components/vehicles/SpecGrid';
import { modelTitle, vehicleName, yearRange } from '@/components/vehicles/vehicle';
import { toApiError } from '@/lib/api';
import { formatDateTime } from '@/lib/format';
import { applyServerErrors } from '@/lib/forms';
import { useMyVehicles, useVehicleMutations, useVehicleRequests } from '@/lib/queries';
import { usePageMeta } from '@/lib/seo';
import type { UserVehicle } from '@/lib/types';

export const plateSchema = z
  .string()
  .trim()
  .max(15, 'Use 15 characters or fewer')
  .refine((v) => v === '' || /^[A-Za-z0-9][A-Za-z0-9 -]{1,13}[A-Za-z0-9]$/.test(v), 'Use letters, numbers, spaces or dashes, e.g. CAB-1234');

const editSchema = z.object({
  nickname: z.string().trim().max(40, 'Use 40 characters or fewer'),
  plate_no: plateSchema,
});

function EditVehicleDialog({ vehicle, onClose }: { vehicle: UserVehicle | null; onClose: () => void }) {
  const { update } = useVehicleMutations();
  const form = useForm<z.infer<typeof editSchema>>({
    resolver: zodResolver(editSchema),
    values: { nickname: vehicle?.nickname ?? '', plate_no: vehicle?.plate_no ?? '' },
  });
  const { register, handleSubmit, formState, setError } = form;
  const submit = handleSubmit(async (v) => {
    if (!vehicle) return;
    try {
      await update.mutateAsync({ id: vehicle.id, ...v });
      toast.success('Vehicle updated');
      onClose();
    } catch (e) {
      const err = toApiError(e);
      if (err.code === 'plate_taken') setError('plate_no', { message: 'You already have a car with this plate.' });
      else if (!applyServerErrors(err, setError)) toast.error(err.message);
    }
  });
  return (
    <Dialog open={!!vehicle} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Edit vehicle</DialogTitle>
          <DialogDescription>{vehicle ? `${modelTitle(vehicle.variant)} · ${vehicle.variant.variant_name}` : ''}</DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} noValidate className="grid gap-4">
          <Field label="Nickname" hint="Optional, e.g. “Family car”." error={formState.errors.nickname?.message}>
            <Input autoComplete="off" {...register('nickname')} />
          </Field>
          <Field label="Number plate" hint="Optional. Helps station staff find your booking." error={formState.errors.plate_no?.message}>
            <Input autoComplete="off" className="font-mono uppercase" {...register('plate_no')} />
          </Field>
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={update.isPending}>
              {update.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
              Save changes
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function RemoveVehicleDialog({ vehicle, onClose }: { vehicle: UserVehicle | null; onClose: () => void }) {
  const { remove } = useVehicleMutations();
  return (
    <Dialog open={!!vehicle} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Remove {vehicle ? vehicleName(vehicle) : 'vehicle'}?</DialogTitle>
          <DialogDescription>
            It will no longer appear in your garage or be used for compatibility.
            {vehicle?.is_default ? ' Your oldest remaining car becomes the default.' : ''}
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose}>
            Keep it
          </Button>
          <Button
            variant="destructive"
            disabled={remove.isPending}
            onClick={async () => {
              if (!vehicle) return;
              try {
                await remove.mutateAsync(vehicle.id);
                toast.success('Vehicle removed');
                onClose();
              } catch (e) {
                const err = toApiError(e);
                toast.error(err.code === 'vehicle_in_use' ? 'This car has an upcoming booking. Cancel it first, then remove the car.' : err.message);
              }
            }}
          >
            {remove.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : <Trash2 aria-hidden="true" />}
            Remove
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

const requestSchema = z.object({
  brand_name: z.string().trim().min(1, 'Enter the brand').max(60),
  model_name: z.string().trim().min(1, 'Enter the model').max(60),
  variant_name: z.string().trim().max(80),
  year: z
    .string()
    .trim()
    .refine((v) => v === '' || (/^\d{4}$/.test(v) && +v >= 2000 && +v <= 2100), 'Enter a year between 2000 and 2100'),
  notes: z.string().trim().max(1000),
});

export function VehicleRequestDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const { request } = useVehicleMutations();
  const { register, handleSubmit, formState, reset, setError } = useForm<z.infer<typeof requestSchema>>({
    resolver: zodResolver(requestSchema),
    defaultValues: { brand_name: '', model_name: '', variant_name: '', year: '', notes: '' },
  });
  const errors = formState.errors;
  const submit = handleSubmit(async (v) => {
    try {
      await request.mutateAsync({
        brand_name: v.brand_name,
        model_name: v.model_name,
        variant_name: v.variant_name || undefined,
        year: v.year ? Number(v.year) : undefined,
        notes: v.notes || undefined,
      });
      toast.success('Request sent. We’ll add your car to the catalog after checking its specs.');
      reset();
      onOpenChange(false);
    } catch (e) {
      const err = toApiError(e);
      if (err.code === 'request_limit') toast.error('You already have 5 pending requests. We’ll review them soon.');
      else if (!applyServerErrors(err, setError)) toast.error(err.message);
    }
  });
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Can’t find your car?</DialogTitle>
          <DialogDescription>Tell us what you drive and we’ll add it to the catalog with verified specs.</DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} noValidate className="grid gap-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label="Brand" error={errors.brand_name?.message} required>
              <Input placeholder="e.g. Zeekr" {...register('brand_name')} />
            </Field>
            <Field label="Model" error={errors.model_name?.message} required>
              <Input placeholder="e.g. 001" {...register('model_name')} />
            </Field>
            <Field label="Variant / battery" error={errors.variant_name?.message}>
              <Input placeholder="e.g. Long Range 100 kWh" {...register('variant_name')} />
            </Field>
            <Field label="Year" error={errors.year?.message}>
              <Input inputMode="numeric" placeholder="e.g. 2024" {...register('year')} />
            </Field>
          </div>
          <Field label="Anything else?" hint="e.g. import country or plug type, if you know it." error={errors.notes?.message}>
            <Textarea rows={3} {...register('notes')} />
          </Field>
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={request.isPending}>
              {request.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
              Send request
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

const REQUEST_STATUS: Record<string, string> = {
  pending: 'border-transparent bg-status-reserved-bg text-status-reserved',
  approved: 'border-transparent bg-status-available-bg text-status-available',
  rejected: 'border-transparent bg-status-offline-bg text-status-offline',
};

function VehicleRequests() {
  const { data } = useVehicleRequests();
  if (!data?.length) return null;
  return (
    <section aria-labelledby="requests-title" className="mt-10">
      <h2 id="requests-title" className="text-lg font-semibold">
        Your catalog requests
      </h2>
      <ul className="mt-3 divide-y rounded-lg border bg-card">
        {data.map((r) => (
          <li key={r.id} className="flex flex-wrap items-center justify-between gap-2 px-4 py-3">
            <div>
              <p className="font-medium">
                {r.brand_name} {r.model_name}
                {r.variant_name ? <span className="font-normal text-muted-foreground"> · {r.variant_name}</span> : null}
                {r.year ? <span className="font-normal text-muted-foreground"> ({r.year})</span> : null}
              </p>
              <p className="text-xs text-muted-foreground">
                Sent {formatDateTime(r.created_at, { dateStyle: 'medium' })}
                {r.admin_note ? ` · “${r.admin_note}”` : ''}
              </p>
            </div>
            <Badge className={REQUEST_STATUS[r.status]}>{r.status[0].toUpperCase() + r.status.slice(1)}</Badge>
          </li>
        ))}
      </ul>
    </section>
  );
}

export function VehiclesPage() {
  usePageMeta({ title: 'My vehicles', noindex: true });
  const { data, isLoading, isError, refetch } = useMyVehicles();
  const { setDefault } = useVehicleMutations();
  const [editing, setEditing] = useState<UserVehicle | null>(null);
  const [removing, setRemoving] = useState<UserVehicle | null>(null);
  const [requestOpen, setRequestOpen] = useState(false);

  return (
    <AppPage
      title="My vehicles"
      description="Your cars decide which chargers we show and how fast they’ll charge."
      actions={
        <Button asChild>
          <Link to="/app/vehicles/new">
            <Plus aria-hidden="true" /> Add vehicle
          </Link>
        </Button>
      }
    >
      {isError ? (
        <ErrorState onRetry={() => refetch()} />
      ) : isLoading ? (
        <div className="grid gap-4 md:grid-cols-2" aria-hidden="true">
          <Skeleton className="h-64" />
          <Skeleton className="h-64" />
        </div>
      ) : !data?.length ? (
        <EmptyState
          icon={Car}
          title="No vehicles yet"
          action={
            <Button asChild>
              <Link to="/app/vehicles/new">
                <Plus aria-hidden="true" /> Add your first car
              </Link>
            </Button>
          }
        >
          Add your car to see only compatible chargers and accurate charging times.
        </EmptyState>
      ) : (
        <ul className="grid gap-4 md:grid-cols-2">
          {data.map((v) => (
            <li key={v.id}>
              <Card className="flex h-full flex-col p-5">
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <h2 className="text-lg font-semibold leading-snug">{vehicleName(v)}</h2>
                    <p className="text-sm text-muted-foreground">
                      {v.nickname ? `${modelTitle(v.variant)} · ` : ''}
                      {v.variant.variant_name} · {yearRange(v.variant)}
                    </p>
                  </div>
                  {v.is_default ? (
                    <Badge className="shrink-0 border-transparent bg-secondary text-secondary-foreground">
                      <Star className="size-3 fill-current" aria-hidden="true" /> Default
                    </Badge>
                  ) : null}
                </div>
                {v.plate_no ? (
                  <p className="mt-3 w-fit rounded-md border-2 border-foreground/80 px-2 py-0.5 font-mono text-sm font-semibold tracking-wider">
                    <span className="sr-only">Number plate </span>
                    {v.plate_no}
                  </p>
                ) : null}
                <SpecGrid v={v.variant} className="mt-4" />
                <div className="mt-auto flex flex-wrap gap-2 pt-5">
                  {!v.is_default ? (
                    <Button
                      variant="outline"
                      size="sm"
                      disabled={setDefault.isPending}
                      onClick={async () => {
                        try {
                          await setDefault.mutateAsync(v.id);
                          toast.success(`${vehicleName(v)} is now your default car`);
                        } catch (e) {
                          toast.error(toApiError(e).message);
                        }
                      }}
                    >
                      <Star aria-hidden="true" /> Make default
                    </Button>
                  ) : null}
                  <Button variant="outline" size="sm" onClick={() => setEditing(v)} aria-label={`Edit ${vehicleName(v)}`}>
                    <Pencil aria-hidden="true" /> Edit
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    className="text-destructive hover:text-destructive"
                    onClick={() => setRemoving(v)}
                    aria-label={`Remove ${vehicleName(v)}`}
                  >
                    <Trash2 aria-hidden="true" /> Remove
                  </Button>
                </div>
              </Card>
            </li>
          ))}
        </ul>
      )}

      <div className="mt-6 flex items-center gap-2 text-sm text-muted-foreground">
        <HelpCircle className="size-4" aria-hidden="true" />
        Car not in our catalog?
        <Button variant="link" className="h-auto p-0" onClick={() => setRequestOpen(true)}>
          Request it
        </Button>
      </div>
      <p className="mt-2 text-xs text-muted-foreground">Vehicle specifications are sample data — verify before relying on them.</p>

      <VehicleRequests />
      <EditVehicleDialog vehicle={editing} onClose={() => setEditing(null)} />
      <RemoveVehicleDialog vehicle={removing} onClose={() => setRemoving(null)} />
      <VehicleRequestDialog open={requestOpen} onOpenChange={setRequestOpen} />
    </AppPage>
  );
}
