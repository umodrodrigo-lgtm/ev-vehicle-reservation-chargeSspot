import type { UseQueryResult } from '@tanstack/react-query';
import { Ban, CheckCircle2, Clock, Hourglass, Lock, PhoneCall, PhoneIncoming, PhoneMissed, PhoneOff, Repeat, ShieldAlert, ShieldCheck, type LucideIcon } from 'lucide-react';
import { Link } from 'react-router-dom';
import { Pill, Table, TableState, Td, Th, tone } from '@/components/common';
import { formatDateTime, timeAgo } from '@/lib/format';
import type { CallStatus, Paged, PhoneVerificationRow, User, VerificationResult } from '@/lib/types';

/** "+94771234567" -> "+94 77 123 4567" */
export function formatPhone(p: string | null | undefined) {
  const m = p?.match(/^\+94(\d{2})(\d{3})(\d{4})$/);
  return m ? `+94 ${m[1]} ${m[2]} ${m[3]}` : (p ?? '');
}

export const CALL_STATUS: Record<CallStatus, { label: string; icon: LucideIcon; className: string }> = {
  queued: { label: 'Queued', icon: Clock, className: tone.muted },
  ringing: { label: 'Ringing', icon: PhoneCall, className: tone.info },
  answered: { label: 'Answered', icon: PhoneIncoming, className: tone.info },
  completed: { label: 'Completed', icon: CheckCircle2, className: tone.good },
  no_answer: { label: 'No answer', icon: PhoneMissed, className: tone.warn },
  busy: { label: 'Busy', icon: PhoneOff, className: tone.warn },
  failed: { label: 'Failed', icon: Ban, className: tone.bad },
};

const RESULT: Record<VerificationResult, { label: string; icon: LucideIcon; className: string }> = {
  verified: { label: 'Verified', icon: ShieldCheck, className: tone.good },
  pending: { label: 'Waiting for code', icon: Hourglass, className: tone.info },
  expired: { label: 'Expired', icon: Clock, className: tone.muted },
  locked: { label: 'Locked (3 wrong)', icon: Lock, className: tone.bad },
  replaced: { label: 'Replaced', icon: Repeat, className: tone.muted },
};

export function CallStatusPill({ status }: { status: CallStatus }) {
  const m = CALL_STATUS[status];
  return <Pill icon={m.icon} label={m.label} className={m.className} />;
}

export function ResultPill({ result }: { result: VerificationResult }) {
  const m = RESULT[result];
  return <Pill icon={m.icon} label={m.label} className={m.className} />;
}

/** Phone verified / not verified, for client accounts (admins don't need it). */
export function PhoneVerifiedPill({ u, showVerified = false }: { u: User; showVerified?: boolean }) {
  if (u.role === 'admin') return null;
  if (!u.phone_verified_at) return <Pill icon={ShieldAlert} label="Phone not verified" className={tone.warn} />;
  return showVerified ? <Pill icon={ShieldCheck} label="Phone verified" className={tone.good} /> : null;
}

/** Verification calls table, shared by the Phone verification page and the user page. */
export function CallsTable({ q, showUser = true }: { q: UseQueryResult<Paged<PhoneVerificationRow>>; showUser?: boolean }) {
  const cols = showUser ? 6 : 5;
  return (
    <Table label="Verification calls">
      <thead>
        <tr>
          <Th>Requested</Th>
          {showUser ? <Th>User</Th> : null}
          <Th>Number</Th>
          <Th>Call</Th>
          <Th>Code</Th>
          <Th>Wrong tries</Th>
        </tr>
      </thead>
      <TableState q={q} cols={cols} empty="No verification calls">
        {(rows) =>
          rows.map((r) => (
            <tr key={r.id} className="hover:bg-accent/50">
              <Td className="whitespace-nowrap">
                <span title={formatDateTime(r.created_at)}>{timeAgo(r.created_at)}</span>
              </Td>
              {showUser ? (
                <Td>
                  <Link to={`/users/${r.user_id}`} className="font-medium text-primary hover:underline">
                    {r.user_name}
                  </Link>
                  <span className="block break-all text-xs text-muted-foreground">{r.user_email}</span>
                </Td>
              ) : null}
              <Td className="whitespace-nowrap font-mono text-xs">{formatPhone(r.phone)}</Td>
              <Td>
                <CallStatusPill status={r.call_status} />
                {r.hangup_cause ? <span className="mt-1 block font-mono text-xs text-muted-foreground">{r.hangup_cause}</span> : null}
              </Td>
              <Td>
                <ResultPill result={r.result} />
                {r.verified_at ? <span className="mt-1 block text-xs text-muted-foreground">{formatDateTime(r.verified_at)}</span> : null}
              </Td>
              <Td className="tabular-nums">
                {r.attempts} / {r.max_attempts}
              </Td>
            </tr>
          ))
        }
      </TableState>
    </Table>
  );
}
