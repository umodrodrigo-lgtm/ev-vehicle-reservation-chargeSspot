import { Button, Input, NativeSelect } from '@chargespot/ui';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { ShieldAlert } from 'lucide-react';
import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { FilterField, PageHeader, Pagination, Panel, Toolbar } from '@/components/common';
import { CALL_STATUS, CallsTable } from '@/components/phone';
import { api } from '@/lib/api';
import { formatNumber } from '@/lib/format';
import { useDebounced, usePageTitle, useUrlFilters } from '@/lib/hooks';
import type { CallStatus, Paged, PhoneVerificationRow, PhoneVerificationSummary } from '@/lib/types';

function pct(part: number, whole: number) {
  return whole ? `${Math.round((part / whole) * 100)}%` : '—';
}

export function PhoneVerificationsPage() {
  usePageTitle('Phone verification');
  const f = useUrlFilters(['q', 'call_status'] as const);
  const [search, setSearch] = useState(f.values.q);
  const debounced = useDebounced(search, 300);
  useEffect(() => {
    if (debounced !== f.values.q) f.set({ q: debounced });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [debounced]);

  // Live updates come over the WebSocket (phone.call); the interval is a fallback.
  const summary = useQuery({
    queryKey: ['phone-verifications', 'summary'],
    queryFn: async () => (await api.get<PhoneVerificationSummary>('/admin/phone-verifications/summary')).data,
    refetchInterval: 30_000,
  });
  const calls = useQuery({
    queryKey: ['phone-verifications', 'list', f.query, f.page],
    queryFn: async () =>
      (await api.get<Paged<PhoneVerificationRow>>('/admin/phone-verifications', { params: { ...f.query, page: f.page, page_size: 25 } })).data,
    placeholderData: keepPreviousData,
    refetchInterval: 15_000,
  });

  const s = summary.data;
  const tiles: [string, string, string?][] = s
    ? [
        ['Verified drivers', formatNumber(s.verified_clients)],
        ['Not verified yet', formatNumber(s.unverified_clients)],
        [`Calls · last ${s.period_days} days`, formatNumber(s.calls)],
        ['Answered', pct(s.answered, s.calls), `${formatNumber(s.answered)} of ${formatNumber(s.calls)}`],
        ['Not reached', formatNumber(s.unreached), 'no answer, busy or failed'],
        [`Verified · last ${s.period_days} days`, formatNumber(s.verified)],
      ]
    : [];

  return (
    <>
      <PageHeader
        title="Phone verification"
        description="New drivers verify their mobile number with a voice call that reads a 4-digit code. The code itself is never stored, so it can’t be shown here."
        actions={
          s?.unverified_clients ? (
            <Button asChild variant="outline">
              <Link to="/users?role=client&phone=unverified">
                <ShieldAlert aria-hidden="true" /> {formatNumber(s.unverified_clients)} not verified
              </Link>
            </Button>
          ) : null
        }
      />

      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-6" aria-busy={summary.isLoading}>
        {(s ? tiles : Array.from({ length: 6 }, () => ['…', '—'] as [string, string])).map(([label, value, hint], i) => (
          <div key={i} className="rounded-lg border bg-card p-3">
            <p className="text-xs text-muted-foreground">{label}</p>
            <p className="mt-1 text-xl font-semibold tabular-nums">{value}</p>
            {hint ? <p className="text-xs text-muted-foreground">{hint}</p> : null}
          </div>
        ))}
      </div>

      <Panel>
        <Toolbar>
          <FilterField label="Search" className="min-w-48 flex-1">
            <Input className="h-9" placeholder="Name, email or phone" value={search} onChange={(e) => setSearch(e.target.value)} />
          </FilterField>
          <FilterField label="Call">
            <NativeSelect className="h-9" value={f.values.call_status} onChange={(e) => f.set({ call_status: e.target.value })}>
              <option value="">All</option>
              {(Object.keys(CALL_STATUS) as CallStatus[]).map((k) => (
                <option key={k} value={k}>
                  {CALL_STATUS[k].label}
                </option>
              ))}
            </NativeSelect>
          </FilterField>
        </Toolbar>
        <CallsTable q={calls} />
        <Pagination data={calls.data} onPage={(p) => f.set({ page: p })} />
      </Panel>
    </>
  );
}
