import { Button, Input, NativeSelect } from '@chargespot/ui';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { MessageSquareWarning, Plus } from 'lucide-react';
import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { FilterField, PageHeader, Pagination, Panel, Pill, Table, TableState, Td, Th, Toolbar, tone } from '@/components/common';
import { api } from '@/lib/api';
import { useDebounced, usePageTitle, useUrlFilters } from '@/lib/hooks';
import type { Paged, StationRow } from '@/lib/types';

export function StationsPage() {
  usePageTitle('Stations');
  const f = useUrlFilters(['q', 'status', 'city'] as const);
  const [search, setSearch] = useState(f.values.q);
  const debounced = useDebounced(search, 300);
  useEffect(() => {
    if (debounced !== f.values.q) f.set({ q: debounced });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [debounced]);
  const cities = useQuery({
    queryKey: ['cities'],
    queryFn: async () => (await api.get<{ data: { city: string }[] }>('/stations/cities')).data.data,
    staleTime: 5 * 60_000,
  });
  const q = useQuery({
    queryKey: ['stations', f.query, f.page],
    queryFn: async () => (await api.get<Paged<StationRow>>('/admin/stations', { params: { ...f.query, page: f.page, page_size: 25 } })).data,
    placeholderData: keepPreviousData,
  });

  return (
    <>
      <PageHeader
        title="Stations"
        description="Charging locations, their chargers and maintenance. Live counts update automatically."
        actions={
          <Button asChild>
            <Link to="/stations/new">
              <Plus aria-hidden="true" /> Add station
            </Link>
          </Button>
        }
      />
      <Panel>
        <Toolbar>
          <FilterField label="Search" className="min-w-48 flex-1">
            <Input className="h-9" placeholder="Name or address" value={search} onChange={(e) => setSearch(e.target.value)} />
          </FilterField>
          <FilterField label="City">
            <NativeSelect className="h-9" value={f.values.city} onChange={(e) => f.set({ city: e.target.value })}>
              <option value="">All cities</option>
              {cities.data?.map((c) => (
                <option key={c.city}>{c.city}</option>
              ))}
            </NativeSelect>
          </FilterField>
          <FilterField label="Status">
            <NativeSelect className="h-9" value={f.values.status} onChange={(e) => f.set({ status: e.target.value })}>
              <option value="">All</option>
              <option value="active">Active</option>
              <option value="disabled">Disabled</option>
            </NativeSelect>
          </FilterField>
        </Toolbar>
        <Table label="Stations">
          <thead>
            <tr>
              <Th>Station</Th>
              <Th>Status</Th>
              <Th className="text-right">Chargers</Th>
              <Th className="text-right">Free now</Th>
              <Th className="text-right">Charging</Th>
              <Th className="text-right">Down</Th>
              <Th className="text-right">Rating</Th>
            </tr>
          </thead>
          <TableState q={q} cols={7} empty="No stations match">
            {(rows) =>
              rows.map((s) => (
                <tr key={s.id} className="hover:bg-accent/50">
                  <Td>
                    <Link to={`/stations/${s.id}`} className="font-medium text-primary hover:underline">
                      {s.name}
                    </Link>
                    <span className="block text-xs text-muted-foreground">
                      {s.address}, {s.city}
                    </span>
                  </Td>
                  <Td>
                    <div className="flex flex-wrap gap-1">
                      {s.status === 'active' ? <Pill label="Active" className={tone.good} /> : <Pill label="Disabled" className={tone.muted} />}
                      {s.status === 'active' && !s.is_open_now ? <Pill label="Closed now" className={tone.muted} /> : null}
                      {s.open_reports ? (
                        <Pill icon={MessageSquareWarning} label={`${s.open_reports} report${s.open_reports > 1 ? 's' : ''}`} className={tone.warn} />
                      ) : null}
                    </div>
                  </Td>
                  <Td className="text-right tabular-nums">{s.charger_count}</Td>
                  <Td className="text-right tabular-nums">{s.available_count}</Td>
                  <Td className="text-right tabular-nums">{s.charging_count}</Td>
                  <Td className={`text-right tabular-nums ${s.down_count ? 'font-semibold text-status-offline' : ''}`}>{s.down_count}</Td>
                  <Td className="whitespace-nowrap text-right tabular-nums">
                    {s.review_count ? `${s.avg_rating.toFixed(1)} ★ (${s.review_count})` : '—'}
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
