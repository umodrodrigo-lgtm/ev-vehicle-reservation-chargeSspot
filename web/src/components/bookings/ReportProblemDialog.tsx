import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Field,
  NativeSelect,
  Textarea,
} from '@chargespot/ui';
import { Loader2 } from 'lucide-react';
import { useState } from 'react';
import { toast } from 'sonner';
import { FormAlert } from '@/components/common/FormAlert';
import { toApiError, type ApiError } from '@/lib/api';
import { useReportProblem } from '@/lib/queries';
import type { IssueType } from '@/lib/types';

export const ISSUE_LABELS: Record<IssueType, string> = {
  charger_fault: 'Charger not working',
  connector_damaged: 'Damaged plug or cable',
  bay_blocked: 'Charging bay blocked',
  safety: 'Safety concern',
  wrong_info: 'Wrong station information',
  other: 'Something else',
};

interface Props {
  open: boolean;
  onOpenChange: (o: boolean) => void;
  stationId: string;
  stationName: string;
  chargerId?: string;
  chargerLabel?: string;
  reservationId?: string;
}

/** "Report a problem" at a station, optionally tied to a charger and booking. */
export function ReportProblemDialog({ open, onOpenChange, stationId, stationName, chargerId, chargerLabel, reservationId }: Props) {
  const report = useReportProblem();
  const [type, setType] = useState<IssueType>('charger_fault');
  const [description, setDescription] = useState('');
  const [error, setError] = useState<ApiError | null>(null);
  const tooShort = description.trim().length < 10;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    try {
      await report.mutateAsync({ station_id: stationId, charger_id: chargerId, reservation_id: reservationId, type, description: description.trim() });
      toast.success('Thanks. Our team will look into it.');
      setDescription('');
      onOpenChange(false);
    } catch (err) {
      setError(toApiError(err));
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form onSubmit={submit} className="grid gap-4">
          <DialogHeader>
            <DialogTitle>Report a problem</DialogTitle>
            <DialogDescription>
              {stationName}
              {chargerLabel ? ` · charger ${chargerLabel}` : ''}
            </DialogDescription>
          </DialogHeader>
          {error ? <FormAlert>{error.details?.description ?? error.message}</FormAlert> : null}
          <Field label="What’s wrong?">
            <NativeSelect value={type} onChange={(e) => setType(e.target.value as IssueType)}>
              {Object.entries(ISSUE_LABELS).map(([v, l]) => (
                <option key={v} value={v}>
                  {l}
                </option>
              ))}
            </NativeSelect>
          </Field>
          <Field label="Details" hint="At least 10 characters. What happened, and where exactly?">
            <Textarea rows={4} maxLength={2000} value={description} onChange={(e) => setDescription(e.target.value)} required />
          </Field>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={report.isPending || tooShort}>
              {report.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
              Send report
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
