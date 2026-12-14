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
  Textarea,
} from '@chargespot/ui';
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Check, Loader2, Pencil, Plus, X } from 'lucide-react';
import { useEffect, useState } from 'react';
import { toast } from 'sonner';
import { FilterField, FormAlert, PageHeader, Pagination, Panel, Pill, Table, TableState, Td, Th, Toolbar, tone } from '@/components/common';
import { api, errorText, toApiError, type ApiError } from '@/lib/api';
import { CONNECTORS, connectorLabel, formatDateTime } from '@/lib/format';
import { useDebounced, usePageTitle, useUrlFilters } from '@/lib/hooks';
import type { BodyType, Paged, VariantInput, VariantRow, VehicleRequest } from '@/lib/types';

const BODY: BodyType[] = ['hatchback', 'sedan', 'suv', 'crossover', 'mpv', 'pickup', 'van', 'other'];
const err = (e: ApiError | null, k: string) => (e?.details?.[k] as string | undefined) ?? undefined;

const BLANK: VariantInput = {
  brand_name: '',
  model_name: '',
  body_type: 'suv',
  variant_name: '',
  year_from: new Date().getFullYear(),
  year_to: null,
  battery_capacity_kwh: 60,
  usable_battery_kwh: 57,
  max_ac_power_kw: 7,
  max_dc_power_kw: 80,
  range_km: 400,
  is_active: true,
  connectors: ['TYPE2', 'CCS2'],
};

function VariantDialog({ variant, open, onOpenChange, preset }: { variant: VariantRow | null; open: boolean; onOpenChange: (o: boolean) => void; preset?: Partial<VariantInput> }) {
  const qc = useQueryClient();
  const [v, setV] = useState<VariantInput>(BLANK);
  const [error, setError] = useState<ApiError | null>(null);
  useEffect(() => {
    if (!open) return;
    setError(null);
    setV(
      variant
        ? {
            brand_name: variant.brand_name, model_name: variant.model_name, body_type: variant.body_type, variant_name: variant.variant_name,
            year_from: variant.year_from, year_to: variant.year_to, battery_capacity_kwh: variant.battery_capacity_kwh,
            usable_battery_kwh: variant.usable_battery_kwh, max_ac_power_kw: variant.max_ac_power_kw, max_dc_power_kw: variant.max_dc_power_kw,
            range_km: variant.range_km, is_active: variant.is_active, connectors: variant.connectors,
          }
        : { ...BLANK, ...preset },
    );
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, variant]);
  const save = useMutation({
    mutationFn: async (body: VariantInput) =>
      (variant ? await api.put(`/admin/catalog/variants/${variant.id}`, body) : await api.post('/admin/catalog/variants', body)).data,
    onSuccess: () => qc.invalidateQueries({ queryKey: ['variants'] }),
  });
  const num = (k: keyof VariantInput) => (e: React.ChangeEvent<HTMLInputElement>) => setV({ ...v, [k]: e.target.value === '' ? null : Number(e.target.value) });
  const hasDC = v.connectors.some((c) => CONNECTORS.find((x) => x.code === c)?.current === 'DC');

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90dvh] max-w-2xl overflow-y-auto">
        <form
          className="grid gap-4"
          onSubmit={async (e) => {
            e.preventDefault();
            setError(null);
            try {
              await save.mutateAsync({ ...v, max_dc_power_kw: hasDC ? v.max_dc_power_kw : null });
              toast.success(variant ? 'Variant saved' : 'Variant added to the catalog');
              onOpenChange(false);
            } catch (e2) {
              setError(toApiError(e2));
            }
          }}
        >
          <DialogHeader>
            <DialogTitle>{variant ? 'Edit variant' : 'Add a car to the catalog'}</DialogTitle>
            <DialogDescription>A new brand or model name creates it. Specs drive compatibility and charge estimates, so check them carefully.</DialogDescription>
          </DialogHeader>
          {error && !error.details ? <FormAlert>{error.message}</FormAlert> : null}
          <div className="grid gap-4 sm:grid-cols-3">
            <Field label="Brand" required error={err(error, 'brand_name')}>
              <Input value={v.brand_name} onChange={(e) => setV({ ...v, brand_name: e.target.value })} />
            </Field>
            <Field label="Model" required error={err(error, 'model_name')}>
              <Input value={v.model_name} onChange={(e) => setV({ ...v, model_name: e.target.value })} />
            </Field>
            <Field label="Body">
              <NativeSelect value={v.body_type} onChange={(e) => setV({ ...v, body_type: e.target.value as BodyType })}>
                {BODY.map((b) => (
                  <option key={b} value={b}>
                    {b === 'suv' || b === 'mpv' ? b.toUpperCase() : b[0].toUpperCase() + b.slice(1)}
                  </option>
                ))}
              </NativeSelect>
            </Field>
            <Field label="Variant" required error={err(error, 'variant_name')} className="sm:col-span-3">
              <Input value={v.variant_name} onChange={(e) => setV({ ...v, variant_name: e.target.value })} placeholder="e.g. Extended Range 60.5 kWh" />
            </Field>
            <Field label="First year" error={err(error, 'year_from')}>
              <Input type="number" value={v.year_from} onChange={num('year_from')} />
            </Field>
            <Field label="Last year" hint="Empty = still sold" error={err(error, 'year_to')}>
              <Input type="number" value={v.year_to ?? ''} onChange={num('year_to')} />
            </Field>
            <Field label="Range (km)" error={err(error, 'range_km')}>
              <Input type="number" value={v.range_km} onChange={num('range_km')} />
            </Field>
            <Field label="Battery (kWh)" error={err(error, 'battery_capacity_kwh')}>
              <Input type="number" step="0.1" value={v.battery_capacity_kwh} onChange={num('battery_capacity_kwh')} />
            </Field>
            <Field label="Usable (kWh)" error={err(error, 'usable_battery_kwh')}>
              <Input type="number" step="0.1" value={v.usable_battery_kwh} onChange={num('usable_battery_kwh')} />
            </Field>
            <Field label="Max AC (kW)" error={err(error, 'max_ac_power_kw')}>
              <Input type="number" step="0.1" value={v.max_ac_power_kw} onChange={num('max_ac_power_kw')} />
            </Field>
            {hasDC ? (
              <Field label="Max DC (kW)" error={err(error, 'max_dc_power_kw')}>
                <Input type="number" step="1" value={v.max_dc_power_kw ?? ''} onChange={num('max_dc_power_kw')} />
              </Field>
            ) : null}
          </div>
          <fieldset>
            <legend className="mb-2 text-sm font-medium">Plugs</legend>
            {err(error, 'connectors') ? <p className="mb-2 text-sm text-destructive">{err(error, 'connectors')}</p> : null}
            <div className="flex flex-wrap gap-2">
              {CONNECTORS.map((c) => {
                const on = v.connectors.includes(c.code);
                return (
                  <label key={c.code} className={`flex min-h-9 cursor-pointer items-center gap-2 rounded-md border px-3 text-sm ${on ? 'border-primary bg-secondary' : ''}`}>
                    <input type="checkbox" className="size-4" checked={on} onChange={() => setV({ ...v, connectors: on ? v.connectors.filter((x) => x !== c.code) : [...v.connectors, c.code] })} />
                    {c.label} <span className="text-xs text-muted-foreground">{c.current}</span>
                  </label>
                );
              })}
            </div>
          </fieldset>
          <label className="flex items-center gap-2 text-sm">
            <input type="checkbox" className="size-4" checked={v.is_active} onChange={(e) => setV({ ...v, is_active: e.target.checked })} />
            Shown to drivers (uncheck to hide from the picker; existing cars keep working)
          </label>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={save.isPending || v.connectors.length === 0}>
              {save.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
              {variant ? 'Save' : 'Add to catalog'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function Variants() {
  const f = useUrlFilters(['q', 'active', 'tab'] as const);
  const [search, setSearch] = useState(f.values.q);
  const debounced = useDebounced(search, 300);
  useEffect(() => {
    if (debounced !== f.values.q) f.set({ q: debounced, tab: f.values.tab });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [debounced]);
  const [editing, setEditing] = useState<VariantRow | null>(null);
  const [adding, setAdding] = useState(false);
  const params = { q: f.query.q, active: f.query.active };
  const q = useQuery({
    queryKey: ['variants', params, f.page],
    queryFn: async () => (await api.get<Paged<VariantRow>>('/admin/catalog/variants', { params: { ...params, page: f.page, page_size: 25 } })).data,
    placeholderData: keepPreviousData,
  });

  return (
    <Panel>
      <Toolbar>
        <FilterField label="Search" className="min-w-48 flex-1">
          <Input className="h-9" placeholder="Brand, model or variant" value={search} onChange={(e) => setSearch(e.target.value)} />
        </FilterField>
        <FilterField label="Shown">
          <NativeSelect className="h-9" value={f.values.active} onChange={(e) => f.set({ active: e.target.value, tab: f.values.tab })}>
            <option value="">All</option>
            <option value="true">Shown</option>
            <option value="false">Hidden</option>
          </NativeSelect>
        </FilterField>
        <Button className="ml-auto" onClick={() => setAdding(true)}>
          <Plus aria-hidden="true" /> Add car
        </Button>
      </Toolbar>
      <Table label="Vehicle variants">
        <thead>
          <tr>
            <Th>Car</Th>
            <Th>Years</Th>
            <Th className="text-right">Usable</Th>
            <Th className="text-right">AC / DC</Th>
            <Th>Plugs</Th>
            <Th className="text-right">Owners</Th>
            <Th />
          </tr>
        </thead>
        <TableState q={q} cols={7} empty="No cars match">
          {(rows) =>
            rows.map((v) => (
              <tr key={v.id} className={v.is_active ? '' : 'text-muted-foreground'}>
                <Td>
                  <span className="font-medium">
                    {v.brand_name} {v.model_name}
                  </span>
                  <span className="block text-xs text-muted-foreground">{v.variant_name}</span>
                  {!v.is_active ? <Pill label="Hidden" className={tone.muted} /> : null}
                </Td>
                <Td className="whitespace-nowrap tabular-nums">
                  {v.year_from}–{v.year_to ?? 'now'}
                </Td>
                <Td className="text-right tabular-nums">{v.usable_battery_kwh} kWh</Td>
                <Td className="whitespace-nowrap text-right tabular-nums">
                  {v.max_ac_power_kw} / {v.max_dc_power_kw ?? '—'} kW
                </Td>
                <Td>{v.connectors.map(connectorLabel).join(', ')}</Td>
                <Td className="text-right tabular-nums">{v.owners}</Td>
                <Td className="text-right">
                  <Button variant="ghost" size="sm" onClick={() => setEditing(v)} aria-label={`Edit ${v.brand_name} ${v.model_name} ${v.variant_name}`}>
                    <Pencil aria-hidden="true" />
                  </Button>
                </Td>
              </tr>
            ))
          }
        </TableState>
      </Table>
      <Pagination data={q.data} onPage={(p) => f.set({ page: p, tab: f.values.tab })} />
      <VariantDialog variant={editing} open={adding || !!editing} onOpenChange={(o) => !o && (setAdding(false), setEditing(null))} />
    </Panel>
  );
}

function ResolveDialog({ req, onClose }: { req: VehicleRequest | null; onClose: () => void }) {
  const qc = useQueryClient();
  const [status, setStatus] = useState<'approved' | 'rejected'>('approved');
  const [variantId, setVariantId] = useState('');
  const [note, setNote] = useState('');
  const [adding, setAdding] = useState(false);
  useEffect(() => {
    setStatus('approved');
    setVariantId('');
    setNote('');
  }, [req]);
  const matches = useQuery({
    queryKey: ['variants', { q: req?.model_name }, 'match'],
    queryFn: async () => (await api.get<Paged<VariantRow>>('/admin/catalog/variants', { params: { q: req!.model_name, page_size: 50 } })).data.data,
    enabled: !!req,
  });
  const resolve = useMutation({
    mutationFn: async () =>
      api.post(`/admin/vehicle-requests/${req!.id}/resolve`, { status, admin_note: note.trim() || undefined, variant_id: status === 'approved' ? variantId : undefined }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['vehicle-requests'] });
      qc.invalidateQueries({ queryKey: ['dashboard'] });
    },
  });

  return (
    <Dialog open={!!req} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {req?.brand_name} {req?.model_name} {req?.variant_name ?? ''}
          </DialogTitle>
          <DialogDescription>
            Requested by {req?.user_name}
            {req?.year ? ` · ${req.year}` : ''}. The driver is notified of your decision.
          </DialogDescription>
        </DialogHeader>
        {req?.notes ? <p className="rounded-md bg-muted p-3 text-sm">“{req.notes}”</p> : null}
        <Field label="Decision">
          <NativeSelect value={status} onChange={(e) => setStatus(e.target.value as 'approved' | 'rejected')}>
            <option value="approved">Approve: the car is in the catalog</option>
            <option value="rejected">Reject</option>
          </NativeSelect>
        </Field>
        {status === 'approved' ? (
          <div className="grid gap-2">
            <Field label="Catalog variant that covers it" hint="Not there yet? Add it first.">
              <NativeSelect value={variantId} onChange={(e) => setVariantId(e.target.value)}>
                <option value="">Choose…</option>
                {matches.data?.map((v) => (
                  <option key={v.id} value={v.id}>
                    {v.brand_name} {v.model_name} {v.variant_name} ({v.year_from}–{v.year_to ?? 'now'})
                  </option>
                ))}
              </NativeSelect>
            </Field>
            <Button type="button" variant="outline" size="sm" className="justify-self-start" onClick={() => setAdding(true)}>
              <Plus aria-hidden="true" /> Add this car to the catalog
            </Button>
          </div>
        ) : null}
        <Field label="Note to the driver (optional)">
          <Textarea rows={2} maxLength={500} value={note} onChange={(e) => setNote(e.target.value)} />
        </Field>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button
            disabled={resolve.isPending || (status === 'approved' && !variantId)}
            onClick={async () => {
              try {
                await resolve.mutateAsync();
                toast.success(status === 'approved' ? 'Approved; driver notified' : 'Rejected; driver notified');
                onClose();
              } catch (e) {
                toast.error(errorText(e));
              }
            }}
          >
            {resolve.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
            Save decision
          </Button>
        </DialogFooter>
        <VariantDialog
          variant={null}
          open={adding}
          onOpenChange={(o) => {
            setAdding(o);
            if (!o) matches.refetch();
          }}
          preset={req ? { brand_name: req.brand_name, model_name: req.model_name, variant_name: req.variant_name ?? '', year_from: req.year ?? new Date().getFullYear() } : undefined}
        />
      </DialogContent>
    </Dialog>
  );
}

function Requests() {
  const [status, setStatus] = useState('pending');
  const [page, setPage] = useState(1);
  const [open, setOpen] = useState<VehicleRequest | null>(null);
  const q = useQuery({
    queryKey: ['vehicle-requests', status, page],
    queryFn: async () => (await api.get<Paged<VehicleRequest>>('/admin/vehicle-requests', { params: { status: status || undefined, page, page_size: 25 } })).data,
    placeholderData: keepPreviousData,
  });
  return (
    <Panel>
      <Toolbar>
        <FilterField label="Status">
          <NativeSelect className="h-9" value={status} onChange={(e) => (setStatus(e.target.value), setPage(1))}>
            <option value="pending">Pending</option>
            <option value="approved">Approved</option>
            <option value="rejected">Rejected</option>
            <option value="">All</option>
          </NativeSelect>
        </FilterField>
      </Toolbar>
      <Table label="Car requests">
        <thead>
          <tr>
            <Th>Car</Th>
            <Th>Driver</Th>
            <Th>Sent</Th>
            <Th>Status</Th>
            <Th />
          </tr>
        </thead>
        <TableState q={q} cols={5} empty="No requests">
          {(rows) =>
            rows.map((r) => (
              <tr key={r.id}>
                <Td>
                  <span className="font-medium">
                    {r.brand_name} {r.model_name}
                  </span>
                  <span className="block text-xs text-muted-foreground">
                    {[r.variant_name, r.year].filter(Boolean).join(' · ')}
                    {r.notes ? ` · “${r.notes}”` : ''}
                  </span>
                </Td>
                <Td>
                  {r.user_name}
                  <span className="block text-xs text-muted-foreground">{r.user_email}</span>
                </Td>
                <Td className="whitespace-nowrap text-muted-foreground">{formatDateTime(r.created_at, { dateStyle: 'medium' })}</Td>
                <Td>
                  {r.status === 'pending' ? (
                    <Pill label="Pending" className={tone.warn} />
                  ) : r.status === 'approved' ? (
                    <Pill icon={Check} label="Approved" className={tone.good} />
                  ) : (
                    <Pill icon={X} label="Rejected" className={tone.muted} />
                  )}
                  {r.admin_note ? <span className="mt-1 block text-xs text-muted-foreground">{r.admin_note}</span> : null}
                </Td>
                <Td className="text-right">
                  {r.status === 'pending' ? (
                    <Button size="sm" variant="outline" onClick={() => setOpen(r)}>
                      Review
                    </Button>
                  ) : null}
                </Td>
              </tr>
            ))
          }
        </TableState>
      </Table>
      <Pagination data={q.data} onPage={setPage} />
      <ResolveDialog req={open} onClose={() => setOpen(null)} />
    </Panel>
  );
}

export function CatalogPage() {
  usePageTitle('Vehicle catalog');
  const f = useUrlFilters(['tab'] as const);
  const tab = f.values.tab === 'requests' ? 'requests' : 'variants';
  return (
    <>
      <PageHeader title="Vehicle catalog" description="Cars drivers can pick, and their “Can’t find my car?” requests. Specs are sample data; verify before real use." />
      <div className="flex gap-1 border-b" role="tablist" aria-label="Catalog sections">
        {(
          [
            ['variants', 'Cars'],
            ['requests', 'Requests'],
          ] as const
        ).map(([k, label]) => (
          <button
            key={k}
            role="tab"
            aria-selected={tab === k}
            onClick={() => f.set({ tab: k === 'variants' ? '' : k })}
            className={`-mb-px min-h-10 border-b-2 px-4 text-sm font-medium ${tab === k ? 'border-primary text-foreground' : 'border-transparent text-muted-foreground hover:text-foreground'}`}
          >
            {label}
          </button>
        ))}
      </div>
      {tab === 'variants' ? <Variants /> : <Requests />}
    </>
  );
}
