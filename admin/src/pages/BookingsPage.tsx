import { Button, Input, NativeSelect, Sheet, SheetContent, SheetDescription, SheetTitle } from '@chargespot/ui';
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { BatteryCharging, Ban, CircleStop, Download, Loader2, LogIn } from 'lucide-react';
import { useEffect, useState, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { toast } from 'sonner';
import {
  BOOKING_STATUS_LABELS,
  BookingBadge,
  ConfirmDialog,
  ErrorBox,
  FilterField,
  PageHeader,
  Pagination,
  Panel,
  Spinner,
  Table,
  TableState,
  Td,
  Th,
  Toolbar,
} from '@/components/common';
import { api, download, errorText } from '@/lib/api';
import { CHECKIN_METHOD, END_REASON, formatClock, formatDateTime, formatKw, formatSlot } from '@/lib/format';
import { useDebounced, usePageTitle, useUrlFilters } from '@/lib/hooks';
import type { BookingDetail, BookingRow, BookingStatus, Paged, StationRow } from '@/lib/types';

export function useStationOptions() {
  return useQuery({
    queryKey: ['stations', 'options'],
    queryFn: async () => (await api.get<Paged<StationRow>>('/admin/stations', { params: { page_size: 100 } })).data.data,
    staleTime: 5 * 60_000,
  });
}

function Detail({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-[7rem_1fr] gap-2 py-1.5 text-sm">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="min-w-0">{children}</dd>
    </div>
  );
}

function BookingSheet({ id, onClose }: { id: string | null; onClose: () => void }) {
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ['booking', id],
    queryFn: async () => (await api.get<BookingDetail>(`/admin/reservations/${id}`)).data,
    enabled: !!id,
  });
  const [confirm, setConfirm] = useState<'cancel' | 'checkin' | 'stop' | null>(null);
  const act = useMutation({
    mutationFn: async ({ action, reason }: { action: 'cancel' | 'check-in' | 'stop'; reason?: string }) =>
      (await api.post<BookingDetail>(`/admin/reservations/${id}/${action}`, action === 'cancel' ? { reason } : undefined)).data,
    onSuccess: (b) => {
      qc.setQueryData(['booking', id], b);
      qc.invalidateQueries({ queryKey: ['bookings'] });
      qc.invalidateQueries({ queryKey: ['sessions'] });
      qc.invalidateQueries({ queryKey: ['dashboard'] });
    },
  });
  const run = async (action: 'cancel' | 'check-in' | 'stop', done: string, reason?: string) => {
    try {
      await act.mutateAsync({ action, reason });
      toast.success(done);
      setConfirm(null);
    } catch (e) {
      toast.error(errorText(e));
    }
  };
  const b = q.data;
  const now = Date.now();
  const canCheckIn =
    b?.status === 'confirmed' && b.checkin_opens_at && b.checkin_closes_at && now >= +new Date(b.checkin_opens_at) && now < +new Date(b.checkin_closes_at);
  const canCancel = (b?.status === 'confirmed' || b?.status === 'pending') && b && now < +new Date(b.end_time);

  return (
    <Sheet open={!!id} onOpenChange={(o) => !o && onClose()}>
      <SheetContent className="w-full max-w-md sm:max-w-md">
        {q.isLoading || !b ? (
          q.isError ? <ErrorBox error={q.error} /> : <Spinner />
        ) : (
          <>
            <div>
              <SheetTitle className="flex items-center gap-2 font-mono text-lg">
                {b.code} <BookingBadge status={b.status} />
              </SheetTitle>
              <SheetDescription>{formatSlot(b.start_time, b.end_time)}</SheetDescription>
            </div>
            <dl className="divide-y">
              <Detail label="Driver">
                <Link to={`/users/${b.user.id}`} className="font-medium hover:text-primary hover:underline">
                  {b.user.full_name}
                </Link>
                <span className="block break-all text-muted-foreground">{b.user.email}</span>
                {b.user.phone ? <span className="block text-muted-foreground">{b.user.phone}</span> : null}
                {b.user.no_show_strikes ? <span className="block text-status-offline">{b.user.no_show_strikes} strike(s)</span> : null}
              </Detail>
              <Detail label="Station">
                <Link to={`/stations/${b.station.id}`} className="hover:text-primary hover:underline">
                  {b.station.name}
                </Link>
                <span className="block text-muted-foreground">
                  Charger {b.charger.label} · {b.connector.name} · {formatKw(b.effective_power_kw)}
                </span>
              </Detail>
              <Detail label="Car">
                {b.vehicle.model} {b.vehicle.variant_name}
                {b.vehicle.plate_no ? <span className="block text-muted-foreground">{b.vehicle.plate_no}</span> : null}
              </Detail>
              <Detail label="Plan">
                {b.start_soc}% → {b.target_soc}% · ≈ {b.estimated_kwh} kWh
              </Detail>
              {b.checkin_opens_at && b.status === 'confirmed' ? (
                <Detail label="Check-in">
                  {formatClock(b.checkin_opens_at)} – {formatClock(b.checkin_closes_at!)}
                </Detail>
              ) : null}
              {b.checked_in_at ? (
                <Detail label="Checked in">
                  {formatDateTime(b.checked_in_at)} · {CHECKIN_METHOD[b.checkin_method ?? ''] ?? b.checkin_method}
                </Detail>
              ) : null}
              {b.session ? (
                <Detail label="Charging">
                  <span className="tabular-nums">
                    {Math.round(b.session.current_soc)}% · {b.session.kwh_delivered.toFixed(1)} kWh
                  </span>
                  <span className="block text-muted-foreground">
                    {b.session.status === 'active'
                      ? `Charging at ${formatKw(b.session.charging_kw)}`
                      : `${END_REASON[b.session.end_reason ?? ''] ?? 'Ended'}${b.session.ended_at ? ` at ${formatClock(b.session.ended_at)}` : ''}`}
                  </span>
                </Detail>
              ) : null}
              {b.cancelled_at ? (
                <Detail label="Cancelled">
                  {formatDateTime(b.cancelled_at)}
                  {b.cancel_reason ? <span className="block text-muted-foreground">“{b.cancel_reason}”</span> : null}
                </Detail>
              ) : null}
              <Detail label="Booked">{formatDateTime(b.created_at)}</Detail>
            </dl>
            <div className="mt-auto grid gap-2">
              {canCheckIn ? (
                <Button onClick={() => setConfirm('checkin')}>
                  <LogIn aria-hidden="true" /> Check in for the driver
                </Button>
              ) : null}
              {b.session?.status === 'active' ? (
                <Button variant="outline" onClick={() => setConfirm('stop')}>
                  <CircleStop aria-hidden="true" /> Stop charging
                </Button>
              ) : null}
              {canCancel ? (
                <Button variant="outline" className="text-destructive hover:text-destructive" onClick={() => setConfirm('cancel')}>
                  <Ban aria-hidden="true" /> Cancel booking
                </Button>
              ) : null}
            </div>
            <ConfirmDialog
              open={confirm === 'cancel'}
              onOpenChange={(o) => !o && setConfirm(null)}
              title={`Cancel ${b.code}?`}
              description="The driver is notified with your reason. It doesn’t count as a strike against them."
              reasonLabel="Reason (sent to the driver)"
              confirmLabel="Cancel booking"
              destructive
              pending={act.isPending}
              onConfirm={(reason) => run('cancel', 'Booking cancelled', reason)}
            />
            <ConfirmDialog
              open={confirm === 'checkin'}
              onOpenChange={(o) => !o && setConfirm(null)}
              title={`Check in ${b.code}?`}
              description="Use this when the driver is at the charger but can’t check in themselves. Charging starts right away."
              confirmLabel="Check in"
              pending={act.isPending}
              onConfirm={() => run('check-in', 'Checked in. Charging started.')}
            />
            <ConfirmDialog
              open={confirm === 'stop'}
              onOpenChange={(o) => !o && setConfirm(null)}
              title={`Stop charging for ${b.code}?`}
              description="The session ends now and the driver is notified."
              confirmLabel="Stop charging"
              destructive
              pending={act.isPending}
              onConfirm={() => run('stop', 'Charging stopped')}
            />
          </>
        )}
      </SheetContent>
    </Sheet>
  );
}

const KEYS = ['q', 'status', 'station_id', 'from', 'to', 'user_id'] as const;

export function BookingsPage() {
  usePageTitle('Bookings');
  const f = useUrlFilters(KEYS);
  const [search, setSearch] = useState(f.values.q);
  const debounced = useDebounced(search, 350);
  useEffect(() => {
    if (debounced !== f.values.q) f.set({ q: debounced });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [debounced]);
  const stations = useStationOptions();
  const [open, setOpen] = useState<string | null>(null);
  const [exporting, setExporting] = useState(false);

  const q = useQuery({
    queryKey: ['bookings', f.query, f.page],
    queryFn: async () => (await api.get<Paged<BookingRow>>('/admin/reservations', { params: { ...f.query, page: f.page, page_size: 25 } })).data,
    placeholderData: keepPreviousData,
  });

  return (
    <>
      <PageHeader
        title="Bookings"
        description="Every booking across the network, newest start first. Times are Sri Lanka time."
        actions={
          <Button
            variant="outline"
            disabled={exporting}
            onClick={async () => {
              setExporting(true);
              try {
                await download('/admin/reservations/export.csv', f.query, 'bookings.csv');
              } catch (e) {
                toast.error(errorText(e));
              } finally {
                setExporting(false);
              }
            }}
          >
            {exporting ? <Loader2 className="animate-spin" aria-hidden="true" /> : <Download aria-hidden="true" />} Export CSV
          </Button>
        }
      />
      <Panel>
        <Toolbar>
          <FilterField label="Search" className="min-w-48 flex-1">
            <Input className="h-9" placeholder="Code, name or email" value={search} onChange={(e) => setSearch(e.target.value)} />
          </FilterField>
          <FilterField label="Status">
            <NativeSelect className="h-9" value={f.values.status} onChange={(e) => f.set({ status: e.target.value })}>
              <option value="">All</option>
              {(Object.keys(BOOKING_STATUS_LABELS) as BookingStatus[]).map((s) => (
                <option key={s} value={s}>
                  {BOOKING_STATUS_LABELS[s]}
                </option>
              ))}
            </NativeSelect>
          </FilterField>
          <FilterField label="Station">
            <NativeSelect className="h-9 max-w-56" value={f.values.station_id} onChange={(e) => f.set({ station_id: e.target.value })}>
              <option value="">All stations</option>
              {stations.data?.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </NativeSelect>
          </FilterField>
          <FilterField label="From">
            <Input className="h-9" type="date" value={f.values.from} onChange={(e) => f.set({ from: e.target.value })} />
          </FilterField>
          <FilterField label="To">
            <Input className="h-9" type="date" value={f.values.to} onChange={(e) => f.set({ to: e.target.value })} />
          </FilterField>
          {Object.keys(f.query).length ? (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                setSearch('');
                f.set({ q: '', status: '', station_id: '', from: '', to: '', user_id: '' });
              }}
            >
              Clear
            </Button>
          ) : null}
        </Toolbar>
        <Table label="Bookings">
          <thead>
            <tr>
              <Th>Booking</Th>
              <Th>When</Th>
              <Th>Station</Th>
              <Th>Driver</Th>
              <Th>Status</Th>
              <Th className="text-right">Energy</Th>
            </tr>
          </thead>
          <TableState q={q} cols={6} empty="No bookings match these filters">
            {(rows) =>
              rows.map((r) => (
                <tr key={r.id} className="hover:bg-accent/50">
                  <Td>
                    <button className="font-mono font-medium text-primary hover:underline" onClick={() => setOpen(r.id)}>
                      {r.code}
                    </button>
                  </Td>
                  <Td className="whitespace-nowrap tabular-nums">{formatSlot(r.start_time, r.end_time)}</Td>
                  <Td>
                    {r.station_name}
                    <span className="block text-xs text-muted-foreground">
                      {r.charger_label} · {r.current_type}
                    </span>
                  </Td>
                  <Td>
                    <Link to={`/users/${r.user_id}`} className="hover:underline">
                      {r.user_name}
                    </Link>
                    <span className="block text-xs text-muted-foreground">{r.user_email}</span>
                  </Td>
                  <Td>
                    <BookingBadge status={r.status} />
                  </Td>
                  <Td className="whitespace-nowrap text-right tabular-nums">
                    {r.kwh_delivered != null ? (
                      <span className="inline-flex items-center gap-1">
                        {r.session_status === 'active' ? <BatteryCharging className="size-3.5 text-status-charging" aria-label="charging" /> : null}
                        {r.kwh_delivered.toFixed(1)} kWh
                      </span>
                    ) : (
                      <span className="text-muted-foreground">≈ {r.estimated_kwh} kWh</span>
                    )}
                  </Td>
                </tr>
              ))
            }
          </TableState>
        </Table>
        <Pagination data={q.data} onPage={(p) => f.set({ page: p })} />
      </Panel>
      <BookingSheet id={open} onClose={() => setOpen(null)} />
    </>
  );
}
