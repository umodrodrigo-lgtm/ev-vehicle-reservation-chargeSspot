import { Button, Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, Field, Input, NativeSelect, Textarea } from '@chargespot/ui';
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Archive, Eye, EyeOff, Loader2, Mail, MailOpen } from 'lucide-react';
import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { toast } from 'sonner';
import { FilterField, PageHeader, Pagination, Panel, Pill, Stars, Table, TableState, Td, Th, Toolbar, tone } from '@/components/common';
import { api, errorText } from '@/lib/api';
import { formatDateTime, ISSUE_LABELS, timeAgo } from '@/lib/format';
import { useDebounced, usePageTitle, useUrlFilters } from '@/lib/hooks';
import type { MessageRow, Paged, ReportRow, ReportStatus, ReviewRow } from '@/lib/types';
import { useStationOptions } from './BookingsPage';

function useInvalidate() {
  const qc = useQueryClient();
  return (key: string) => {
    qc.invalidateQueries({ queryKey: [key] });
    qc.invalidateQueries({ queryKey: ['dashboard'] });
  };
}

// ===== Reviews

export function ReviewsPage() {
  usePageTitle('Reviews');
  const f = useUrlFilters(['q', 'status', 'max_rating'] as const);
  const [search, setSearch] = useState(f.values.q);
  const debounced = useDebounced(search, 300);
  useEffect(() => {
    if (debounced !== f.values.q) f.set({ q: debounced });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [debounced]);
  const invalidate = useInvalidate();
  const q = useQuery({
    queryKey: ['reviews', f.query, f.page],
    queryFn: async () => (await api.get<Paged<ReviewRow>>('/admin/reviews', { params: { ...f.query, page: f.page, page_size: 25 } })).data,
    placeholderData: keepPreviousData,
  });
  const setStatus = useMutation({
    mutationFn: async ({ id, status }: { id: string; status: ReviewRow['status'] }) => api.patch(`/admin/reviews/${id}`, { status }),
    onSuccess: (_d, v) => {
      invalidate('reviews');
      toast.success(v.status === 'hidden' ? 'Review hidden; station rating updated' : 'Review published');
    },
    onError: (e) => toast.error(errorText(e)),
  });

  return (
    <>
      <PageHeader title="Reviews" description="Hide reviews that break the rules. Hidden reviews don’t count toward a station’s rating." />
      <Panel>
        <Toolbar>
          <FilterField label="Search" className="min-w-48 flex-1">
            <Input className="h-9" placeholder="Comment, driver or station" value={search} onChange={(e) => setSearch(e.target.value)} />
          </FilterField>
          <FilterField label="Status">
            <NativeSelect className="h-9" value={f.values.status} onChange={(e) => f.set({ status: e.target.value })}>
              <option value="">All</option>
              <option value="published">Published</option>
              <option value="hidden">Hidden</option>
            </NativeSelect>
          </FilterField>
          <FilterField label="Rating">
            <NativeSelect className="h-9" value={f.values.max_rating} onChange={(e) => f.set({ max_rating: e.target.value })}>
              <option value="">Any</option>
              <option value="1">1 star</option>
              <option value="2">2 stars or fewer</option>
              <option value="3">3 stars or fewer</option>
            </NativeSelect>
          </FilterField>
        </Toolbar>
        <Table label="Reviews">
          <thead>
            <tr>
              <Th>Review</Th>
              <Th>Station</Th>
              <Th>Driver</Th>
              <Th>Status</Th>
              <Th />
            </tr>
          </thead>
          <TableState q={q} cols={5} empty="No reviews match">
            {(rows) =>
              rows.map((r) => (
                <tr key={r.id} className={r.status === 'hidden' ? 'text-muted-foreground' : ''}>
                  <Td className="max-w-md">
                    <Stars rating={r.rating} />
                    {r.comment ? <p className="mt-1 whitespace-pre-line">{r.comment}</p> : <p className="mt-1 italic text-muted-foreground">No comment</p>}
                    <span className="text-xs text-muted-foreground">{timeAgo(r.created_at)}</span>
                  </Td>
                  <Td>
                    <Link to={`/stations/${r.station_id}`} className="hover:underline">
                      {r.station_name}
                    </Link>
                  </Td>
                  <Td>
                    <Link to={`/users/${r.user_id}`} className="hover:underline">
                      {r.user_name}
                    </Link>
                  </Td>
                  <Td>{r.status === 'hidden' ? <Pill icon={EyeOff} label="Hidden" className={tone.muted} /> : <Pill icon={Eye} label="Published" className={tone.good} />}</Td>
                  <Td className="text-right">
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={setStatus.isPending}
                      onClick={() => setStatus.mutate({ id: r.id, status: r.status === 'hidden' ? 'published' : 'hidden' })}
                    >
                      {r.status === 'hidden' ? 'Publish' : 'Hide'}
                    </Button>
                  </Td>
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

// ===== Problem reports

const REPORT_STATUS: Record<ReportStatus, { label: string; tone: string }> = {
  open: { label: 'Open', tone: tone.bad },
  in_progress: { label: 'In progress', tone: tone.warn },
  resolved: { label: 'Resolved', tone: tone.good },
  closed: { label: 'Closed', tone: tone.muted },
};

function ReportDialog({ report, onClose }: { report: ReportRow | null; onClose: () => void }) {
  const invalidate = useInvalidate();
  const [status, setStatus] = useState<ReportStatus>('in_progress');
  const [note, setNote] = useState('');
  const [notify, setNotify] = useState(true);
  useEffect(() => {
    if (!report) return;
    setStatus(report.status === 'open' ? 'in_progress' : report.status);
    setNote(report.admin_note ?? '');
    setNotify(true);
  }, [report]);
  const save = useMutation({
    mutationFn: async () => api.patch(`/admin/reports/${report!.id}`, { status, admin_note: note.trim() || null, notify }),
    onSuccess: () => invalidate('reports'),
  });
  return (
    <Dialog open={!!report} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{report ? ISSUE_LABELS[report.type] ?? report.type : ''}</DialogTitle>
          <DialogDescription>
            {report?.station_name}
            {report?.charger_label ? ` · ${report.charger_label}` : ''} · from {report?.user_name}, {report ? timeAgo(report.created_at) : ''}
          </DialogDescription>
        </DialogHeader>
        <p className="whitespace-pre-line rounded-md bg-muted p-3 text-sm">{report?.description}</p>
        {report?.reservation_code ? (
          <p className="text-sm">
            Booking{' '}
            <Link className="font-mono text-primary hover:underline" to={`/bookings?q=${report.reservation_code}`}>
              {report.reservation_code}
            </Link>
          </p>
        ) : null}
        <Field label="Status">
          <NativeSelect value={status} onChange={(e) => setStatus(e.target.value as ReportStatus)}>
            {Object.entries(REPORT_STATUS).map(([k, v]) => (
              <option key={k} value={k}>
                {v.label}
              </option>
            ))}
          </NativeSelect>
        </Field>
        <Field label="Note" hint="Shown to the driver if you notify them.">
          <Textarea rows={3} maxLength={1000} value={note} onChange={(e) => setNote(e.target.value)} />
        </Field>
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" className="size-4" checked={notify} onChange={(e) => setNotify(e.target.checked)} />
          Notify {report?.user_name ?? 'the driver'}
        </label>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button
            disabled={save.isPending}
            onClick={async () => {
              try {
                await save.mutateAsync();
                toast.success('Report updated');
                onClose();
              } catch (e) {
                toast.error(errorText(e));
              }
            }}
          >
            {save.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
            Save
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

export function ReportsPage() {
  usePageTitle('Problem reports');
  const f = useUrlFilters(['status', 'station_id'] as const);
  const stations = useStationOptions();
  const [open, setOpen] = useState<ReportRow | null>(null);
  const status = f.values.status || 'open';
  const params = { status: status === 'all' ? undefined : status, station_id: f.query.station_id };
  const q = useQuery({
    queryKey: ['reports', params, f.page],
    queryFn: async () => (await api.get<Paged<ReportRow>>('/admin/reports', { params: { ...params, page: f.page, page_size: 25 } })).data,
    placeholderData: keepPreviousData,
  });
  return (
    <>
      <PageHeader title="Problem reports" description="Issues drivers report at stations. Set a charger to maintenance from its station page if it needs work." />
      <Panel>
        <Toolbar>
          <FilterField label="Status">
            <NativeSelect className="h-9" value={status} onChange={(e) => f.set({ status: e.target.value === 'open' ? '' : e.target.value })}>
              {Object.entries(REPORT_STATUS).map(([k, v]) => (
                <option key={k} value={k}>
                  {v.label}
                </option>
              ))}
              <option value="all">All</option>
            </NativeSelect>
          </FilterField>
          <FilterField label="Station" className="min-w-48">
            <NativeSelect className="h-9" value={f.values.station_id} onChange={(e) => f.set({ station_id: e.target.value })}>
              <option value="">All stations</option>
              {stations.data?.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </NativeSelect>
          </FilterField>
        </Toolbar>
        <Table label="Problem reports">
          <thead>
            <tr>
              <Th>Problem</Th>
              <Th>Where</Th>
              <Th>From</Th>
              <Th>Status</Th>
              <Th />
            </tr>
          </thead>
          <TableState q={q} cols={5} empty="No reports here">
            {(rows) =>
              rows.map((r) => (
                <tr key={r.id}>
                  <Td className="max-w-md">
                    <span className="font-medium">{ISSUE_LABELS[r.type] ?? r.type}</span>
                    <p className="line-clamp-2 text-muted-foreground">{r.description}</p>
                  </Td>
                  <Td>
                    <Link to={`/stations/${r.station_id}`} className="hover:underline">
                      {r.station_name}
                    </Link>
                    {r.charger_label ? <span className="block text-xs text-muted-foreground">{r.charger_label}</span> : null}
                  </Td>
                  <Td>
                    {r.user_name}
                    <span className="block text-xs text-muted-foreground">{timeAgo(r.created_at)}</span>
                  </Td>
                  <Td>
                    <Pill label={REPORT_STATUS[r.status].label} className={REPORT_STATUS[r.status].tone} />
                  </Td>
                  <Td className="text-right">
                    <Button size="sm" variant="outline" onClick={() => setOpen(r)}>
                      Update
                    </Button>
                  </Td>
                </tr>
              ))
            }
          </TableState>
        </Table>
        <Pagination data={q.data} onPage={(p) => f.set({ page: p })} />
      </Panel>
      <ReportDialog report={open} onClose={() => setOpen(null)} />
    </>
  );
}

// ===== Contact messages

export function MessagesPage() {
  usePageTitle('Messages');
  const f = useUrlFilters(['status'] as const);
  const invalidate = useInvalidate();
  const [openId, setOpenId] = useState<string | null>(null);
  const q = useQuery({
    queryKey: ['messages', f.query, f.page],
    queryFn: async () => (await api.get<Paged<MessageRow>>('/admin/messages', { params: { ...f.query, page: f.page, page_size: 25 } })).data,
    placeholderData: keepPreviousData,
  });
  const setStatus = useMutation({
    mutationFn: async ({ id, status }: { id: string; status: MessageRow['status'] }) => api.patch(`/admin/messages/${id}`, { status }),
    onSuccess: () => invalidate('messages'),
    onError: (e) => toast.error(errorText(e)),
  });
  const toggle = (m: MessageRow) => {
    const opening = openId !== m.id;
    setOpenId(opening ? m.id : null);
    if (opening && m.status === 'new') setStatus.mutate({ id: m.id, status: 'read' });
  };

  return (
    <>
      <PageHeader title="Messages" description="Sent through the public contact form. Reply by email." />
      <Panel>
        <Toolbar>
          <FilterField label="Status">
            <NativeSelect className="h-9" value={f.values.status} onChange={(e) => f.set({ status: e.target.value })}>
              <option value="">All</option>
              <option value="new">New</option>
              <option value="read">Read</option>
              <option value="archived">Archived</option>
            </NativeSelect>
          </FilterField>
        </Toolbar>
        <ul className="divide-y" aria-label="Messages">
          {q.isLoading ? (
            <li className="p-6 text-center text-sm text-muted-foreground">Loading…</li>
          ) : q.isError ? (
            <li className="p-6 text-center text-sm text-destructive">{errorText(q.error)}</li>
          ) : !q.data?.data.length ? (
            <li className="p-6 text-center text-sm text-muted-foreground">No messages</li>
          ) : (
            q.data.data.map((m) => {
              const open = openId === m.id;
              return (
                <li key={m.id}>
                  <button
                    className="flex w-full items-start gap-3 p-4 text-left hover:bg-accent/50"
                    aria-expanded={open}
                    onClick={() => toggle(m)}
                  >
                    {m.status === 'new' ? (
                      <Mail className="mt-0.5 size-4 shrink-0 text-primary" aria-label="New" />
                    ) : (
                      <MailOpen className="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-label={m.status === 'archived' ? 'Archived' : 'Read'} />
                    )}
                    <span className="min-w-0 flex-1">
                      <span className={`block truncate ${m.status === 'new' ? 'font-semibold' : ''}`}>{m.subject}</span>
                      <span className="block truncate text-sm text-muted-foreground">
                        {m.name} · {m.email}
                      </span>
                    </span>
                    <span className="shrink-0 text-xs text-muted-foreground">{timeAgo(m.created_at)}</span>
                  </button>
                  {open ? (
                    <div className="grid gap-3 px-4 pb-4 pl-11">
                      <p className="whitespace-pre-line text-sm">{m.message}</p>
                      <p className="text-xs text-muted-foreground">{formatDateTime(m.created_at)}</p>
                      <div className="flex flex-wrap gap-2">
                        <Button asChild size="sm">
                          <a href={`mailto:${m.email}?subject=${encodeURIComponent(`Re: ${m.subject}`)}`}>Reply by email</a>
                        </Button>
                        {m.status !== 'archived' ? (
                          <Button size="sm" variant="outline" onClick={() => setStatus.mutate({ id: m.id, status: 'archived' })}>
                            <Archive aria-hidden="true" /> Archive
                          </Button>
                        ) : (
                          <Button size="sm" variant="outline" onClick={() => setStatus.mutate({ id: m.id, status: 'read' })}>
                            Move to inbox
                          </Button>
                        )}
                        {m.status === 'read' ? (
                          <Button size="sm" variant="ghost" onClick={() => setStatus.mutate({ id: m.id, status: 'new' })}>
                            Mark unread
                          </Button>
                        ) : null}
                      </div>
                    </div>
                  ) : null}
                </li>
              );
            })
          )}
        </ul>
        <Pagination data={q.data} onPage={(p) => f.set({ page: p })} />
      </Panel>
    </>
  );
}
