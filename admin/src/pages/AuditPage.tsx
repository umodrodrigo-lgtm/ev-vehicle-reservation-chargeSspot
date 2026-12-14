import { NativeSelect } from '@chargespot/ui';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Link } from 'react-router-dom';
import { FilterField, PageHeader, Pagination, Panel, Table, TableState, Td, Th, Toolbar } from '@/components/common';
import { api } from '@/lib/api';
import { formatDateTime } from '@/lib/format';
import { usePageTitle, useUrlFilters } from '@/lib/hooks';
import type { AuditList, AuditRow } from '@/lib/types';

const ENTITIES = ['station', 'charger', 'reservation', 'user', 'vehicle_variant', 'vehicle_request', 'review', 'issue_report', 'booking_rules'];

function entityLink(r: AuditRow) {
  if (!r.entity_id) return null;
  switch (r.entity) {
    case 'station':
      return `/stations/${r.entity_id}`;
    case 'user':
      return `/users/${r.entity_id}`;
    default:
      return null;
  }
}

function Details({ meta }: { meta: Record<string, unknown> }) {
  const [open, setOpen] = useState(false);
  const entries = Object.entries(meta ?? {});
  if (!entries.length) return <span className="text-muted-foreground">—</span>;
  const preview = entries
    .slice(0, 2)
    .map(([k, v]) => `${k}: ${typeof v === 'object' ? JSON.stringify(v) : String(v)}`)
    .join(' · ');
  return (
    <div className="max-w-md">
      <button className="text-left text-xs text-muted-foreground hover:text-foreground" aria-expanded={open} onClick={() => setOpen(!open)}>
        <span className={open ? '' : 'line-clamp-1'}>{open ? 'Hide details' : preview}</span>
      </button>
      {open ? <pre className="mt-1 overflow-x-auto rounded bg-muted p-2 text-xs">{JSON.stringify(meta, null, 2)}</pre> : null}
    </div>
  );
}

export function AuditPage() {
  usePageTitle('Audit log');
  const f = useUrlFilters(['entity', 'action', 'actor_id'] as const);
  const q = useQuery({
    queryKey: ['audit', f.query, f.page],
    queryFn: async () => (await api.get<AuditList>('/admin/audit', { params: { ...f.query, page: f.page, page_size: 50 } })).data,
    placeholderData: keepPreviousData,
  });

  return (
    <>
      <PageHeader title="Audit log" description="Every change made by staff and important account events. Kept for review; it can’t be edited." />
      <Panel>
        <Toolbar>
          <FilterField label="Area">
            <NativeSelect className="h-9" value={f.values.entity} onChange={(e) => f.set({ entity: e.target.value })}>
              <option value="">All</option>
              {ENTITIES.map((e) => (
                <option key={e} value={e}>
                  {e.replace(/_/g, ' ')}
                </option>
              ))}
            </NativeSelect>
          </FilterField>
          <FilterField label="Action" className="min-w-48">
            <NativeSelect className="h-9" value={f.values.action} onChange={(e) => f.set({ action: e.target.value })}>
              <option value="">All</option>
              {q.data?.actions.map((a) => (
                <option key={a} value={a}>
                  {a}
                </option>
              ))}
            </NativeSelect>
          </FilterField>
          {f.values.actor_id ? (
            <button className="self-end text-sm text-primary hover:underline" onClick={() => f.set({ actor_id: '' })}>
              Clear person filter
            </button>
          ) : null}
        </Toolbar>
        <Table label="Audit log">
          <thead>
            <tr>
              <Th>When</Th>
              <Th>Who</Th>
              <Th>Action</Th>
              <Th>On</Th>
              <Th>Details</Th>
            </tr>
          </thead>
          <TableState q={q} cols={5} empty="Nothing logged">
            {(rows) =>
              rows.map((r) => {
                const link = entityLink(r);
                return (
                  <tr key={r.id}>
                    <Td className="whitespace-nowrap text-muted-foreground">{formatDateTime(r.created_at)}</Td>
                    <Td>
                      {r.actor_id ? (
                        <button className="text-left hover:underline" onClick={() => f.set({ actor_id: r.actor_id! })} title="Show only this person">
                          {r.actor_name ?? r.actor_email}
                        </button>
                      ) : (
                        <span className="text-muted-foreground">System</span>
                      )}
                      {r.ip ? <span className="block text-xs text-muted-foreground">{r.ip}</span> : null}
                    </Td>
                    <Td className="font-mono text-xs">{r.action}</Td>
                    <Td>
                      {r.entity.replace(/_/g, ' ')}
                      {r.entity_id ? (
                        link ? (
                          <Link to={link} className="block font-mono text-xs text-primary hover:underline">
                            {r.entity_id.slice(0, 8)}
                          </Link>
                        ) : (
                          <span className="block font-mono text-xs text-muted-foreground">{r.entity_id.slice(0, 8)}</span>
                        )
                      ) : null}
                    </Td>
                    <Td>
                      <Details meta={r.metadata} />
                    </Td>
                  </tr>
                );
              })
            }
          </TableState>
        </Table>
        <Pagination data={q.data} onPage={(p) => f.set({ page: p })} />
      </Panel>
    </>
  );
}
