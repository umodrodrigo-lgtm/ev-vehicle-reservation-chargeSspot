import { Button, Input, NativeSelect } from '@chargespot/ui';
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, Ban, CalendarClock, RotateCcw, ShieldCheck, Trash2, UserCheck, UserX } from 'lucide-react';
import { useEffect, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { toast } from 'sonner';
import {
  BookingBadge,
  ConfirmDialog,
  ErrorBox,
  FilterField,
  PageHeader,
  Pagination,
  Panel,
  Pill,
  Spinner,
  Table,
  TableState,
  Td,
  Th,
  Toolbar,
  tone,
} from '@/components/common';
import { api, errorText } from '@/lib/api';
import { connectorLabel, formatDateTime, formatKwh, formatSlot, timeAgo } from '@/lib/format';
import { useDebounced, usePageTitle, useUrlFilters } from '@/lib/hooks';
import type { BookingRow, Paged, PhoneVerificationRow, User, UserDetail } from '@/lib/types';
import { CallsTable, PhoneVerifiedPill, formatPhone } from '@/components/phone';
import { useAuth } from '@/auth/AuthProvider';

function UserPills({ u, showVerified = false }: { u: User; showVerified?: boolean }) {
  const blockedBooking = u.booking_blocked_until && new Date(u.booking_blocked_until) > new Date();
  return (
    <div className="flex flex-wrap gap-1">
      {u.role === 'admin' ? <Pill icon={ShieldCheck} label="Admin" className={tone.info} /> : null}
      {u.deleted_at ? <Pill icon={UserX} label="Deleted" className={tone.bad} /> : null}
      {u.status === 'blocked' && !u.deleted_at ? <Pill icon={Ban} label="Blocked" className={tone.bad} /> : null}
      {blockedBooking ? <Pill label="Booking paused" className={tone.warn} /> : null}
      {u.no_show_strikes ? <Pill label={`${u.no_show_strikes} strike${u.no_show_strikes > 1 ? 's' : ''}`} className={tone.warn} /> : null}
      <PhoneVerifiedPill u={u} showVerified={showVerified} />
    </div>
  );
}

export function UsersPage() {
  usePageTitle('Users');
  const f = useUrlFilters(['q', 'role', 'status', 'phone'] as const);
  const [search, setSearch] = useState(f.values.q);
  const debounced = useDebounced(search, 300);
  useEffect(() => {
    if (debounced !== f.values.q) f.set({ q: debounced });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [debounced]);
  const q = useQuery({
    queryKey: ['users', f.query, f.page],
    queryFn: async () => (await api.get<Paged<User>>('/admin/users', { params: { ...f.query, page: f.page, page_size: 25 } })).data,
    placeholderData: keepPreviousData,
  });

  return (
    <>
      <PageHeader title="Users" description="Drivers and staff. Open someone to see their cars and bookings, block them, or clear strikes." />
      <Panel>
        <Toolbar>
          <FilterField label="Search" className="min-w-48 flex-1">
            <Input className="h-9" placeholder="Name, email or phone" value={search} onChange={(e) => setSearch(e.target.value)} />
          </FilterField>
          <FilterField label="Role">
            <NativeSelect className="h-9" value={f.values.role} onChange={(e) => f.set({ role: e.target.value })}>
              <option value="">All</option>
              <option value="client">Drivers</option>
              <option value="admin">Admins</option>
            </NativeSelect>
          </FilterField>
          <FilterField label="Status">
            <NativeSelect className="h-9" value={f.values.status} onChange={(e) => f.set({ status: e.target.value })}>
              <option value="">All</option>
              <option value="active">Active</option>
              <option value="blocked">Blocked</option>
            </NativeSelect>
          </FilterField>
          <FilterField label="Phone">
            <NativeSelect className="h-9" value={f.values.phone} onChange={(e) => f.set({ phone: e.target.value })}>
              <option value="">All</option>
              <option value="verified">Verified</option>
              <option value="unverified">Not verified</option>
            </NativeSelect>
          </FilterField>
        </Toolbar>
        <Table label="Users">
          <thead>
            <tr>
              <Th>Name</Th>
              <Th>Contact</Th>
              <Th>Flags</Th>
              <Th>Last sign-in</Th>
              <Th>Joined</Th>
            </tr>
          </thead>
          <TableState q={q} cols={5} empty="No users match">
            {(rows) =>
              rows.map((u) => (
                <tr key={u.id} className="hover:bg-accent/50">
                  <Td>
                    <Link to={`/users/${u.id}`} className="font-medium text-primary hover:underline">
                      {u.full_name}
                    </Link>
                  </Td>
                  <Td>
                    <span className="break-all">{u.email}</span>
                    {u.phone ? <span className="block text-xs text-muted-foreground">{formatPhone(u.phone)}</span> : null}
                  </Td>
                  <Td>
                    <UserPills u={u} />
                  </Td>
                  <Td className="whitespace-nowrap text-muted-foreground">{u.last_login_at ? timeAgo(u.last_login_at) : 'Never'}</Td>
                  <Td className="whitespace-nowrap text-muted-foreground">{formatDateTime(u.created_at, { dateStyle: 'medium' })}</Td>
                </tr>
              ))
            }
          </TableState>
        </Table>
        <Pagination data={q.data} onPage={(p) => f.set({ page: p })} />
      </Panel>
    </>
  );
}

export function UserDetailPage() {
  const { id } = useParams();
  const { user: me } = useAuth();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ['user', id], queryFn: async () => (await api.get<UserDetail>(`/admin/users/${id}`)).data });
  const bookings = useQuery({
    queryKey: ['bookings', { user_id: id }, 1],
    queryFn: async () => (await api.get<Paged<BookingRow>>('/admin/reservations', { params: { user_id: id, page_size: 10 } })).data,
  });
  const calls = useQuery({
    queryKey: ['phone-verifications', 'list', { user_id: id }, 1],
    queryFn: async () => (await api.get<Paged<PhoneVerificationRow>>('/admin/phone-verifications', { params: { user_id: id, page_size: 5 } })).data,
  });
  usePageTitle(q.data?.user.full_name ?? 'User');
  const [dialog, setDialog] = useState<'block' | 'unblock' | 'strikes' | 'delete' | null>(null);
  const navigate = useNavigate();
  const remove = useMutation({
    mutationFn: async () =>
      (await api.delete<{ mode: 'deleted' | 'anonymized'; bookings: number; cancelled_bookings: number }>(`/admin/users/${id}`)).data,
    onSuccess: (r) => {
      for (const key of ['users', 'bookings', 'phone-verifications', 'dashboard']) qc.invalidateQueries({ queryKey: [key] });
      qc.removeQueries({ queryKey: ['user', id] });
      toast.success(
        r.mode === 'deleted'
          ? 'User deleted'
          : `User deleted. Personal details removed; ${r.bookings} booking${r.bookings === 1 ? '' : 's'} kept for station records` +
              (r.cancelled_bookings ? ` (${r.cancelled_bookings} upcoming cancelled)` : '') + '.',
      );
      navigate('/users');
    },
    onError: (e) => toast.error(errorText(e)),
  });
  const patch = useMutation({
    mutationFn: async (body: { status?: string; clear_strikes?: boolean; reason?: string }) => (await api.patch<UserDetail>(`/admin/users/${id}`, body)).data,
    onSuccess: (d) => {
      qc.setQueryData(['user', id], d);
      qc.invalidateQueries({ queryKey: ['users'] });
      qc.invalidateQueries({ queryKey: ['bookings'] });
    },
  });
  const run = async (body: { status?: string; clear_strikes?: boolean; reason?: string }, msg: string) => {
    try {
      await patch.mutateAsync(body);
      toast.success(msg);
      setDialog(null);
    } catch (e) {
      toast.error(errorText(e));
    }
  };

  if (q.isLoading) return <Spinner />;
  if (q.isError || !q.data) return <ErrorBox error={q.error} onRetry={() => q.refetch()} />;
  const { user: u, stats, vehicles } = q.data;
  const isMe = me?.id === u.id;
  const deleted = !!u.deleted_at;
  const paused = u.booking_blocked_until && new Date(u.booking_blocked_until) > new Date();

  return (
    <>
      <Link to="/users" className="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-primary">
        <ArrowLeft className="size-4" aria-hidden="true" /> Users
      </Link>
      <PageHeader
        title={u.full_name}
        description={
          <>
            {u.email}
            {u.phone ? ` · ${formatPhone(u.phone)}` : ''} · joined {formatDateTime(u.created_at, { dateStyle: 'medium' })}
          </>
        }
        actions={
          deleted ? null : (
          <>
            {u.no_show_strikes || paused ? (
              <Button variant="outline" onClick={() => setDialog('strikes')}>
                <RotateCcw aria-hidden="true" /> Clear strikes
              </Button>
            ) : null}
            {u.status === 'active' ? (
              <Button variant="outline" className="text-destructive" disabled={isMe} onClick={() => setDialog('block')} title={isMe ? 'You can’t block yourself' : undefined}>
                <Ban aria-hidden="true" /> Block
              </Button>
            ) : (
              <Button variant="outline" onClick={() => setDialog('unblock')}>
                <UserCheck aria-hidden="true" /> Unblock
              </Button>
            )}
            <Button variant="outline" className="text-destructive" disabled={isMe} onClick={() => setDialog('delete')} title={isMe ? 'You can’t delete yourself' : undefined}>
              <Trash2 aria-hidden="true" /> Delete
            </Button>
          </>
          )
        }
      />
      <UserPills u={u} showVerified />
      {deleted ? (
        <p className="text-sm text-muted-foreground">
          Deleted {formatDateTime(u.deleted_at!)}. Personal details were removed; the account is kept only because bookings point at it.
        </p>
      ) : null}
      {u.role !== 'admin' && u.phone_verified_at ? (
        <p className="text-sm text-muted-foreground">Mobile number verified {formatDateTime(u.phone_verified_at)}.</p>
      ) : null}
      {paused ? (
        <p className="text-sm text-status-reserved">Booking paused until {formatDateTime(u.booking_blocked_until!)} after too many missed bookings.</p>
      ) : null}

      <div className="grid grid-cols-2 gap-3 sm:grid-cols-5">
        {[
          ['Bookings', stats.bookings],
          ['Completed', stats.completed],
          ['Cancelled', stats.cancelled],
          ['No-shows', stats.no_shows],
          ['Energy', formatKwh(stats.kwh)],
        ].map(([l, v]) => (
          <div key={l as string} className="rounded-lg border bg-card p-3">
            <p className="text-xs text-muted-foreground">{l}</p>
            <p className="mt-1 text-xl font-semibold tabular-nums">{v}</p>
          </div>
        ))}
      </div>

      <div className="grid gap-6 lg:grid-cols-3">
        <Panel className="p-4">
          <h2 className="mb-3 font-semibold">Cars</h2>
          {vehicles.length ? (
            <ul className="grid gap-3 text-sm">
              {vehicles.map((v) => (
                <li key={v.id}>
                  <p className="font-medium">
                    {v.nickname || `${v.brand_name} ${v.model_name}`} {v.is_default ? <span className="text-xs text-muted-foreground">(default)</span> : null}
                  </p>
                  <p className="text-muted-foreground">
                    {v.brand_name} {v.model_name} {v.variant_name}
                    {v.plate_no ? ` · ${v.plate_no}` : ''} · {v.connectors.map(connectorLabel).join(', ')}
                  </p>
                </li>
              ))}
            </ul>
          ) : (
            <p className="text-sm text-muted-foreground">No cars added.</p>
          )}
        </Panel>
        <Panel className="lg:col-span-2">
          <div className="flex items-center justify-between p-4 pb-2">
            <h2 className="font-semibold">Recent bookings</h2>
            <Button asChild variant="ghost" size="sm">
              <Link to={`/bookings?user_id=${u.id}`}>
                <CalendarClock aria-hidden="true" /> All bookings
              </Link>
            </Button>
          </div>
          <Table label="Recent bookings">
            <thead>
              <tr>
                <Th>Code</Th>
                <Th>When</Th>
                <Th>Station</Th>
                <Th>Status</Th>
              </tr>
            </thead>
            <TableState q={bookings} cols={4} empty="No bookings yet">
              {(rows) =>
                rows.map((r) => (
                  <tr key={r.id}>
                    <Td className="font-mono">
                      <Link to={`/bookings?q=${r.code}`} className="hover:underline">
                        {r.code}
                      </Link>
                    </Td>
                    <Td className="whitespace-nowrap">{formatSlot(r.start_time, r.end_time)}</Td>
                    <Td>{r.station_name}</Td>
                    <Td>
                      <BookingBadge status={r.status} />
                    </Td>
                  </tr>
                ))
              }
            </TableState>
          </Table>
        </Panel>
      </div>

      {u.role !== 'admin' ? (
        <Panel>
          <div className="flex items-center justify-between p-4 pb-2">
            <h2 className="font-semibold">Phone verification calls</h2>
            <Button asChild variant="ghost" size="sm">
              <Link to={`/phone-verifications?q=${encodeURIComponent(u.email)}`}>All calls</Link>
            </Button>
          </div>
          <CallsTable q={calls} showUser={false} />
        </Panel>
      ) : null}

      <ConfirmDialog
        open={dialog === 'block'}
        onOpenChange={(o) => !o && setDialog(null)}
        title={`Block ${u.full_name}?`}
        description="They’re signed out everywhere and can’t sign in. Their upcoming bookings are cancelled and the chargers freed."
        reasonLabel="Reason (for the audit log)"
        confirmLabel="Block account"
        destructive
        pending={patch.isPending}
        onConfirm={(reason) => run({ status: 'blocked', reason }, 'Account blocked')}
      />
      <ConfirmDialog
        open={dialog === 'unblock'}
        onOpenChange={(o) => !o && setDialog(null)}
        title={`Unblock ${u.full_name}?`}
        description="They can sign in and book again. They’re notified."
        confirmLabel="Unblock"
        pending={patch.isPending}
        onConfirm={() => run({ status: 'active' }, 'Account unblocked')}
      />
      <ConfirmDialog
        open={dialog === 'delete'}
        onOpenChange={(o) => !o && setDialog(null)}
        title={`Delete ${u.full_name}?`}
        description={
          stats.bookings === 0
            ? 'The account is removed for good, with its cars, favourites, reviews, notifications and phone verifications. This can’t be undone.'
            : `They have ${stats.bookings} booking${stats.bookings === 1 ? '' : 's'}, which stay for station and charging records. Their name, email, phone, password and car plates are erased, they can’t sign in again, and upcoming bookings are cancelled. This can’t be undone.`
        }
        confirmLabel="Delete user"
        destructive
        pending={remove.isPending}
        onConfirm={() => remove.mutate()}
      />
      <ConfirmDialog
        open={dialog === 'strikes'}
        onOpenChange={(o) => !o && setDialog(null)}
        title="Clear missed-booking strikes?"
        description="Resets their strikes to zero and lifts any booking pause. They’re notified."
        confirmLabel="Clear strikes"
        pending={patch.isPending}
        onConfirm={() => run({ clear_strikes: true }, 'Strikes cleared')}
      />
    </>
  );
}
