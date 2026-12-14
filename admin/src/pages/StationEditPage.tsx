import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Field,
  Input,
  NativeSelect,
  StatusBadge,
  Textarea,
} from '@chargespot/ui';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, CalendarX2, Copy, Loader2, MonitorSmartphone, Pencil, Plus, Trash2, Wrench, X } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { toast } from 'sonner';
import { ConfirmDialog, ErrorBox, FormAlert, PageHeader, Panel, Spinner, Table, Td, Th } from '@/components/common';
import { api, errorText, toApiError, type ApiError } from '@/lib/api';
import { AMENITIES, CONNECTORS, DAYS, connectorLabel, formatDateTime, formatKw, fromLocalInput, toLocalInput } from '@/lib/format';
import { usePageTitle } from '@/lib/hooks';
import type {
  AdminCharger,
  ChargerInput,
  ConflictBooking,
  DayHours,
  DayKey,
  MaintenanceBlock,
  OpeningHours,
  StationDetail,
  StationInput,
} from '@/lib/types';

const EMPTY: StationInput = {
  name: '',
  description: null,
  address: '',
  city: '',
  lat: 6.9271,
  lng: 79.8612,
  opening_hours: Object.fromEntries(DAYS.map(([k]) => [k, [{ open: '06:00', close: '22:00' }]])) as OpeningHours,
  amenities: ['parking'],
  phone: null,
  status: 'disabled',
};

const err = (e: ApiError | null, k: string) => (e?.details?.[k] as string | undefined) ?? undefined;

// ---- Opening hours editor

function HoursEditor({ value, onChange, error }: { value: OpeningHours; onChange: (h: OpeningHours) => void; error: ApiError | null }) {
  const set = (day: DayKey, ranges: DayHours[]) => onChange({ ...value, [day]: ranges });
  const is24 = (r?: DayHours[]) => r?.length === 1 && r[0].open === '00:00' && r[0].close === '24:00';
  return (
    <fieldset className="grid gap-2">
      <legend className="mb-1 text-sm font-medium">Opening hours (Sri Lanka time)</legend>
      {err(error, 'opening_hours') ? <p className="text-sm text-destructive">{err(error, 'opening_hours')}</p> : null}
      {DAYS.map(([key, name]) => {
        const ranges = value[key] ?? [];
        const mode = ranges.length === 0 ? 'closed' : is24(ranges) ? '24h' : 'hours';
        const dayErr = err(error, `opening_hours.${key}`);
        return (
          <div key={key} className="grid gap-2 rounded-md border p-2 sm:grid-cols-[6.5rem_9rem_1fr] sm:items-start">
            <span className="pt-2 text-sm font-medium">{name}</span>
            <NativeSelect
              className="h-9"
              aria-label={`${name} opening`}
              value={mode}
              onChange={(e) => {
                const m = e.target.value;
                set(key, m === 'closed' ? [] : m === '24h' ? [{ open: '00:00', close: '24:00' }] : [{ open: '06:00', close: '22:00' }]);
              }}
            >
              <option value="hours">Set hours</option>
              <option value="24h">Open 24 hours</option>
              <option value="closed">Closed</option>
            </NativeSelect>
            <div className="grid gap-1.5">
              {mode === 'hours'
                ? ranges.map((r, i) => (
                    <div key={i} className="flex flex-wrap items-center gap-1.5">
                      <Input
                        type="time"
                        className="h-9 w-32"
                        aria-label={`${name} period ${i + 1} opens`}
                        value={r.open}
                        onChange={(e) => set(key, ranges.map((x, j) => (j === i ? { ...x, open: e.target.value } : x)))}
                      />
                      <span aria-hidden="true">–</span>
                      <Input
                        type="time"
                        className="h-9 w-32"
                        aria-label={`${name} period ${i + 1} closes (00:00 means midnight)`}
                        value={r.close === '24:00' ? '00:00' : r.close}
                        onChange={(e) => set(key, ranges.map((x, j) => (j === i ? { ...x, close: e.target.value === '00:00' ? '24:00' : e.target.value } : x)))}
                      />
                      {ranges.length > 1 ? (
                        <Button type="button" variant="ghost" size="sm" aria-label={`Remove ${name} period ${i + 1}`} onClick={() => set(key, ranges.filter((_, j) => j !== i))}>
                          <X aria-hidden="true" />
                        </Button>
                      ) : null}
                      {i === ranges.length - 1 && ranges.length < 4 ? (
                        <Button type="button" variant="ghost" size="sm" onClick={() => set(key, [...ranges, { open: '18:00', close: '22:00' }])}>
                          <Plus aria-hidden="true" /> Period
                        </Button>
                      ) : null}
                    </div>
                  ))
                : null}
              {dayErr ? <p className="text-sm text-destructive">{dayErr}</p> : null}
            </div>
          </div>
        );
      })}
      <div>
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => onChange(Object.fromEntries(DAYS.map(([k]) => [k, (value.mon ?? []).map((r) => ({ ...r }))])) as OpeningHours)}
        >
          <Copy aria-hidden="true" /> Copy Monday to every day
        </Button>
      </div>
    </fieldset>
  );
}

// ---- Station form

function StationForm({ initial, id }: { initial: StationInput; id?: string }) {
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [v, setV] = useState<StationInput>(initial);
  const [error, setError] = useState<ApiError | null>(null);
  useEffect(() => setV(initial), [initial]);
  const save = useMutation({
    mutationFn: async (body: StationInput) =>
      (id ? await api.put<StationDetail>(`/admin/stations/${id}`, body) : await api.post<StationDetail>('/admin/stations', body)).data,
    onSuccess: (s) => {
      qc.setQueryData(['station', s.id], s);
      qc.invalidateQueries({ queryKey: ['stations'] });
    },
  });
  const up = <K extends keyof StationInput>(k: K, val: StationInput[K]) => setV((x) => ({ ...x, [k]: val }));

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    try {
      const s = await save.mutateAsync({ ...v, description: v.description?.trim() || null, phone: v.phone?.trim() || null });
      toast.success(id ? 'Station saved' : 'Station created. Now add its chargers.');
      if (!id) navigate(`/stations/${s.id}`, { replace: true });
    } catch (e2) {
      setError(toApiError(e2));
    }
  };

  return (
    <form onSubmit={submit} className="grid gap-5 p-4 sm:p-6" noValidate>
      {error && !error.details ? <FormAlert>{error.message}</FormAlert> : null}
      {error?.details ? <FormAlert>Please fix the highlighted fields.</FormAlert> : null}
      <div className="grid gap-4 sm:grid-cols-2">
        <Field label="Name" required error={err(error, 'name')}>
          <Input value={v.name} onChange={(e) => up('name', e.target.value)} maxLength={120} />
        </Field>
        <Field label="Status" hint="Disabled stations are hidden from drivers.">
          <NativeSelect value={v.status} onChange={(e) => up('status', e.target.value as StationInput['status'])}>
            <option value="active">Active</option>
            <option value="disabled">Disabled</option>
          </NativeSelect>
        </Field>
        <Field label="Address" required error={err(error, 'address')}>
          <Input value={v.address} onChange={(e) => up('address', e.target.value)} maxLength={200} />
        </Field>
        <Field label="City" required error={err(error, 'city')}>
          <Input value={v.city} onChange={(e) => up('city', e.target.value)} maxLength={60} />
        </Field>
        <Field label="Latitude" required error={err(error, 'lat')} hint="e.g. 6.9271 (Colombo)">
          <Input type="number" step="0.000001" value={v.lat} onChange={(e) => up('lat', Number(e.target.value))} />
        </Field>
        <Field label="Longitude" required error={err(error, 'lng')} hint="e.g. 79.8612">
          <Input type="number" step="0.000001" value={v.lng} onChange={(e) => up('lng', Number(e.target.value))} />
        </Field>
        <Field label="Phone" error={err(error, 'phone')} hint="International format, e.g. +94112000101">
          <Input type="tel" value={v.phone ?? ''} onChange={(e) => up('phone', e.target.value)} />
        </Field>
        <Field label="Description" error={err(error, 'description')}>
          <Textarea rows={2} maxLength={1000} value={v.description ?? ''} onChange={(e) => up('description', e.target.value)} />
        </Field>
      </div>
      <fieldset>
        <legend className="mb-2 text-sm font-medium">Amenities</legend>
        <div className="flex flex-wrap gap-2">
          {Object.entries(AMENITIES).map(([k, label]) => {
            const on = v.amenities.includes(k);
            return (
              <label key={k} className={`flex min-h-9 cursor-pointer items-center gap-2 rounded-md border px-3 text-sm ${on ? 'border-primary bg-secondary' : ''}`}>
                <input
                  type="checkbox"
                  className="size-4 accent-[hsl(var(--primary))]"
                  checked={on}
                  onChange={() => up('amenities', on ? v.amenities.filter((a) => a !== k) : [...v.amenities, k])}
                />
                {label}
              </label>
            );
          })}
        </div>
      </fieldset>
      <HoursEditor value={v.opening_hours} onChange={(h) => up('opening_hours', h)} error={error} />
      <div className="flex gap-2">
        <Button type="submit" disabled={save.isPending}>
          {save.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
          {id ? 'Save changes' : 'Create station'}
        </Button>
        <Button type="button" variant="outline" onClick={() => setV(initial)} disabled={save.isPending}>
          Reset
        </Button>
      </div>
    </form>
  );
}

// ---- Chargers

function ChargerDialog({
  stationId,
  charger,
  open,
  onOpenChange,
}: {
  stationId: string;
  charger: AdminCharger | null;
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const qc = useQueryClient();
  const blank: ChargerInput = { label: '', power_kw: 22, current_type: 'AC', status: 'available', connectors: ['TYPE2'] };
  const [v, setV] = useState<ChargerInput>(blank);
  const [error, setError] = useState<ApiError | null>(null);
  useEffect(() => {
    if (open) {
      setError(null);
      setV(charger ? { label: charger.label, power_kw: charger.power_kw, current_type: charger.current_type, status: charger.status, connectors: charger.connectors } : blank);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, charger]);
  const save = useMutation({
    mutationFn: async (body: ChargerInput) =>
      (charger ? await api.put<StationDetail>(`/admin/chargers/${charger.id}`, body) : await api.post<StationDetail>(`/admin/stations/${stationId}/chargers`, body)).data,
    onSuccess: (s) => {
      qc.setQueryData(['station', stationId], s);
      qc.invalidateQueries({ queryKey: ['stations'] });
    },
  });
  const plugs = CONNECTORS.filter((c) => c.current === v.current_type);

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form
          className="grid gap-4"
          onSubmit={async (e) => {
            e.preventDefault();
            setError(null);
            try {
              await save.mutateAsync({ ...v, label: v.label.trim() });
              toast.success(charger ? 'Charger saved' : 'Charger added');
              onOpenChange(false);
            } catch (e2) {
              setError(toApiError(e2));
            }
          }}
        >
          <DialogHeader>
            <DialogTitle>{charger ? `Edit charger ${charger.label}` : 'Add a charger'}</DialogTitle>
            <DialogDescription>Status “maintenance” or “offline” stops new bookings; existing ones are kept.</DialogDescription>
          </DialogHeader>
          {error && !error.details ? <FormAlert>{error.message}</FormAlert> : null}
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label="Label" required error={err(error, 'label')} hint="Short, e.g. A1 or DC-2">
              <Input value={v.label} maxLength={20} onChange={(e) => setV({ ...v, label: e.target.value })} />
            </Field>
            <Field label="Power (kW)" required error={err(error, 'power_kw')}>
              <Input type="number" min={1} max={400} step="0.1" value={v.power_kw} onChange={(e) => setV({ ...v, power_kw: Number(e.target.value) })} />
            </Field>
            <Field label="Current">
              <NativeSelect
                value={v.current_type}
                onChange={(e) => {
                  const ct = e.target.value as 'AC' | 'DC';
                  setV({ ...v, current_type: ct, connectors: [ct === 'AC' ? 'TYPE2' : 'CCS2'] });
                }}
              >
                <option value="AC">AC</option>
                <option value="DC">DC (fast)</option>
              </NativeSelect>
            </Field>
            <Field label="Status">
              <NativeSelect value={v.status} onChange={(e) => setV({ ...v, status: e.target.value as ChargerInput['status'] })}>
                <option value="available">In service</option>
                <option value="maintenance">Maintenance</option>
                <option value="offline">Offline</option>
              </NativeSelect>
            </Field>
          </div>
          <fieldset>
            <legend className="mb-2 text-sm font-medium">Plugs</legend>
            {err(error, 'connectors') ? <p className="mb-2 text-sm text-destructive">{err(error, 'connectors')}</p> : null}
            <div className="flex flex-wrap gap-2">
              {plugs.map((c) => {
                const on = v.connectors.includes(c.code);
                return (
                  <label key={c.code} className={`flex min-h-9 cursor-pointer items-center gap-2 rounded-md border px-3 text-sm ${on ? 'border-primary bg-secondary' : ''}`}>
                    <input
                      type="checkbox"
                      className="size-4"
                      checked={on}
                      onChange={() => setV({ ...v, connectors: on ? v.connectors.filter((x) => x !== c.code) : [...v.connectors, c.code] })}
                    />
                    {c.label}
                  </label>
                );
              })}
            </div>
          </fieldset>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={save.isPending || !v.label.trim() || v.connectors.length === 0}>
              {save.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
              {charger ? 'Save' : 'Add charger'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function MaintenanceDialog({ charger, onClose }: { charger: AdminCharger | null; onClose: () => void }) {
  const qc = useQueryClient();
  const now = new Date();
  const [start, setStart] = useState('');
  const [end, setEnd] = useState('');
  const [reason, setReason] = useState('');
  const [conflicts, setConflicts] = useState<ConflictBooking[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    if (charger) {
      const s = new Date(Math.ceil(now.getTime() / 3_600_000) * 3_600_000);
      setStart(toLocalInput(s.toISOString()));
      setEnd(toLocalInput(new Date(s.getTime() + 2 * 3_600_000).toISOString()));
      setReason('');
      setConflicts(null);
      setError(null);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [charger]);
  const list = useQuery({
    queryKey: ['maintenance', charger?.id],
    queryFn: async () => (await api.get<{ data: MaintenanceBlock[] }>(`/admin/chargers/${charger!.id}/maintenance`)).data.data,
    enabled: !!charger,
  });
  const create = useMutation({
    mutationFn: async (cancelConflicting: boolean) =>
      (
        await api.post<{ cancelled_bookings: number }>(`/admin/chargers/${charger!.id}/maintenance`, {
          start_time: fromLocalInput(start),
          end_time: fromLocalInput(end),
          reason: reason.trim(),
          cancel_conflicting: cancelConflicting,
        })
      ).data,
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['maintenance', charger?.id] });
      qc.invalidateQueries({ queryKey: ['station'] });
    },
  });
  const remove = useMutation({
    mutationFn: async (id: string) => api.delete(`/admin/maintenance/${id}`),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['maintenance', charger?.id] }),
  });

  const submit = async (cancelConflicting: boolean) => {
    setError(null);
    try {
      const res = await create.mutateAsync(cancelConflicting);
      toast.success(res.cancelled_bookings ? `Maintenance scheduled; ${res.cancelled_bookings} booking(s) cancelled and drivers notified.` : 'Maintenance scheduled');
      setConflicts(null);
      setReason('');
    } catch (e) {
      const ae = toApiError(e);
      if (ae.code === 'maintenance_conflicts') {
        setConflicts((ae.details?.bookings as ConflictBooking[]) ?? []);
        setError(ae.message);
      } else setError(errorText(e));
    }
  };

  return (
    <Dialog open={!!charger} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>Maintenance · charger {charger?.label}</DialogTitle>
          <DialogDescription>Planned maintenance blocks bookings in that window. Times are Sri Lanka time.</DialogDescription>
        </DialogHeader>
        <div className="grid gap-2">
          <h3 className="text-sm font-medium">Scheduled</h3>
          {list.isLoading ? (
            <Spinner />
          ) : list.data?.length ? (
            <ul className="divide-y rounded-md border text-sm">
              {list.data.map((m) => {
                const past = new Date(m.end_time) < now;
                return (
                  <li key={m.id} className="flex items-start justify-between gap-2 p-2.5">
                    <div>
                      <p className={past ? 'text-muted-foreground' : 'font-medium'}>
                        {formatDateTime(m.start_time)} – {formatDateTime(m.end_time, { timeStyle: 'short' })}
                        {past ? ' (ended)' : ''}
                      </p>
                      <p className="text-muted-foreground">
                        {m.reason}
                        {m.created_by_name ? ` · ${m.created_by_name}` : ''}
                      </p>
                    </div>
                    {!past ? (
                      <Button variant="ghost" size="sm" aria-label="Remove this maintenance block" disabled={remove.isPending} onClick={() => remove.mutate(m.id)}>
                        <Trash2 aria-hidden="true" />
                      </Button>
                    ) : null}
                  </li>
                );
              })}
            </ul>
          ) : (
            <p className="text-sm text-muted-foreground">Nothing scheduled.</p>
          )}
        </div>
        <form
          className="grid gap-3 border-t pt-4"
          onSubmit={(e) => {
            e.preventDefault();
            submit(false);
          }}
        >
          <h3 className="text-sm font-medium">Schedule maintenance</h3>
          {error ? (
            <FormAlert>
              {error}
              {conflicts?.length ? (
                <ul className="mt-2 list-disc pl-4">
                  {conflicts.map((c) => (
                    <li key={c.id}>
                      <span className="font-mono">{c.code}</span> · {c.full_name} · {formatDateTime(c.start_time, { timeStyle: 'short' })}
                    </li>
                  ))}
                </ul>
              ) : null}
            </FormAlert>
          ) : null}
          <div className="grid gap-3 sm:grid-cols-2">
            <Field label="Starts">
              <Input type="datetime-local" value={start} onChange={(e) => setStart(e.target.value)} />
            </Field>
            <Field label="Ends">
              <Input type="datetime-local" value={end} onChange={(e) => setEnd(e.target.value)} />
            </Field>
          </div>
          <Field label="Reason" hint="Shown to drivers whose bookings are cancelled.">
            <Input value={reason} maxLength={200} onChange={(e) => setReason(e.target.value)} placeholder="e.g. Cable replacement" />
          </Field>
          <DialogFooter>
            {conflicts?.length && !conflicts.some((c) => c.status === 'checked_in') ? (
              <Button type="button" variant="destructive" disabled={create.isPending} onClick={() => submit(true)}>
                Schedule and cancel {conflicts.length} booking(s)
              </Button>
            ) : null}
            <Button type="submit" disabled={create.isPending || reason.trim().length < 3 || !start || !end}>
              {create.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : <Wrench aria-hidden="true" />}
              Schedule
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function Chargers({ station }: { station: StationDetail }) {
  const qc = useQueryClient();
  const [editing, setEditing] = useState<AdminCharger | null>(null);
  const [adding, setAdding] = useState(false);
  const [maint, setMaint] = useState<AdminCharger | null>(null);
  const [deleting, setDeleting] = useState<AdminCharger | null>(null);
  const del = useMutation({
    mutationFn: async (id: string) => api.delete(`/admin/chargers/${id}`),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['station', station.id] });
      qc.invalidateQueries({ queryKey: ['stations'] });
    },
  });

  return (
    <Panel>
      <div className="flex flex-wrap items-center justify-between gap-2 p-4">
        <div>
          <h2 className="font-semibold">Chargers</h2>
          <p className="text-sm text-muted-foreground">Live status updates automatically.</p>
        </div>
        <Button onClick={() => setAdding(true)}>
          <Plus aria-hidden="true" /> Add charger
        </Button>
      </div>
      <Table label="Chargers">
        <thead>
          <tr>
            <Th>Charger</Th>
            <Th>Plugs</Th>
            <Th>Live status</Th>
            <Th>Next booking</Th>
            <Th className="text-right">Actions</Th>
          </tr>
        </thead>
        <tbody>
          {station.chargers.length === 0 ? (
            <tr>
              <Td colSpan={5} className="py-8 text-center text-muted-foreground">
                No chargers yet. Add one so drivers can book here.
              </Td>
            </tr>
          ) : (
            station.chargers.map((c) => (
              <tr key={c.id}>
                <Td>
                  <span className="font-medium">{c.label}</span>
                  <span className="block text-xs text-muted-foreground">
                    {formatKw(c.power_kw)} {c.current_type}
                  </span>
                </Td>
                <Td>{c.connectors.map(connectorLabel).join(', ')}</Td>
                <Td>
                  <StatusBadge status={c.live_status} />
                </Td>
                <Td className="whitespace-nowrap text-muted-foreground">
                  {c.next_reservation_at ? formatDateTime(c.next_reservation_at, { weekday: 'short', hour: 'numeric', minute: '2-digit' }) : '—'}
                </Td>
                <Td className="text-right">
                  <div className="flex justify-end gap-1">
                    <Button variant="ghost" size="sm" onClick={() => setEditing(c)} aria-label={`Edit charger ${c.label}`}>
                      <Pencil aria-hidden="true" />
                    </Button>
                    <Button variant="ghost" size="sm" onClick={() => setMaint(c)} aria-label={`Maintenance for charger ${c.label}`}>
                      <CalendarX2 aria-hidden="true" />
                    </Button>
                    <Button asChild variant="ghost" size="sm">
                      <a href={`http://localhost:5173/charger/${c.id}`} target="_blank" rel="noreferrer" aria-label={`Open charger ${c.label} screen (demo)`}>
                        <MonitorSmartphone aria-hidden="true" />
                      </a>
                    </Button>
                    <Button variant="ghost" size="sm" className="text-destructive" onClick={() => setDeleting(c)} aria-label={`Delete charger ${c.label}`}>
                      <Trash2 aria-hidden="true" />
                    </Button>
                  </div>
                </Td>
              </tr>
            ))
          )}
        </tbody>
      </Table>
      <ChargerDialog stationId={station.id} charger={editing} open={adding || !!editing} onOpenChange={(o) => !o && (setAdding(false), setEditing(null))} />
      <MaintenanceDialog charger={maint} onClose={() => setMaint(null)} />
      <ConfirmDialog
        open={!!deleting}
        onOpenChange={(o) => !o && setDeleting(null)}
        title={`Delete charger ${deleting?.label}?`}
        description="Only chargers that have never been booked can be deleted. Otherwise set it offline."
        confirmLabel="Delete"
        destructive
        pending={del.isPending}
        onConfirm={async () => {
          try {
            await del.mutateAsync(deleting!.id);
            toast.success('Charger deleted');
            setDeleting(null);
          } catch (e) {
            toast.error(errorText(e));
          }
        }}
      />
    </Panel>
  );
}

export function StationEditPage() {
  const { id } = useParams();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const isNew = !id;
  const q = useQuery({
    queryKey: ['station', id],
    queryFn: async () => (await api.get<StationDetail>(`/admin/stations/${id}`)).data,
    enabled: !isNew,
  });
  usePageTitle(isNew ? 'New station' : (q.data?.name ?? 'Station'));
  const [deleting, setDeleting] = useState(false);
  const del = useMutation({ mutationFn: async () => api.delete(`/admin/stations/${id}`) });
  const s = q.data;
  // Stable form values: they change only when the station itself is saved (updated_at), not
  // when live updates refresh its chargers.
  const initial = useMemo<StationInput | null>(
    () =>
      isNew
        ? EMPTY
        : s
          ? { name: s.name, description: s.description, address: s.address, city: s.city, lat: s.lat, lng: s.lng,
              opening_hours: s.opening_hours, amenities: s.amenities, phone: s.phone, status: s.status }
          : null,
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [isNew, s?.updated_at],
  );

  if (!isNew && q.isLoading) return <Spinner />;
  if (!isNew && (q.isError || !s)) return <ErrorBox error={q.error} onRetry={() => q.refetch()} />;

  return (
    <>
      <div>
        <Link to="/stations" className="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-primary">
          <ArrowLeft className="size-4" aria-hidden="true" /> Stations
        </Link>
      </div>
      <PageHeader
        title={isNew ? 'New station' : s!.name}
        description={isNew ? 'New stations start disabled, so you can add chargers before drivers see them.' : `${s!.address}, ${s!.city}`}
        actions={
          !isNew ? (
            <>
              <Button asChild variant="outline">
                <Link to={`/bookings?station_id=${id}`}>Bookings</Link>
              </Button>
              <Button variant="ghost" className="text-destructive" onClick={() => setDeleting(true)}>
                <Trash2 aria-hidden="true" /> Delete
              </Button>
            </>
          ) : null
        }
      />
      {!isNew && s ? <Chargers station={s} /> : null}
      <Panel>
        <h2 className="border-b px-4 py-3 font-semibold sm:px-6">Station details</h2>
        {initial ? <StationForm initial={initial} id={id} /> : null}
      </Panel>
      <ConfirmDialog
        open={deleting}
        onOpenChange={setDeleting}
        title={`Delete ${s?.name}?`}
        description="Only stations with no booking history can be deleted. Otherwise, set the status to Disabled."
        confirmLabel="Delete station"
        destructive
        pending={del.isPending}
        onConfirm={async () => {
          try {
            await del.mutateAsync();
            qc.invalidateQueries({ queryKey: ['stations'] });
            toast.success('Station deleted');
            navigate('/stations', { replace: true });
          } catch (e) {
            toast.error(errorText(e));
            setDeleting(false);
          }
        }}
      />
    </>
  );
}
