import { Button, Card, CardContent, CardHeader, CardTitle, Field, Skeleton, Textarea, cn } from '@chargespot/ui';
import { Loader2, MessageSquareText, Star } from 'lucide-react';
import { useEffect, useId, useState } from 'react';
import { Link } from 'react-router-dom';
import { toast } from 'sonner';
import { ErrorState } from '@/components/common/States';
import { toApiError } from '@/lib/api';
import { formatDateTime } from '@/lib/format';
import { useMyReview, useReviewMutations, useStationReviews } from '@/lib/queries';
import type { MyReview } from '@/lib/types';

export function Stars({ value, className }: { value: number; className?: string }) {
  return (
    <span className={cn('inline-flex', className)} role="img" aria-label={`${value} out of 5 stars`}>
      {[1, 2, 3, 4, 5].map((i) => (
        <Star
          key={i}
          aria-hidden="true"
          className={cn('size-4', i <= Math.round(value) ? 'fill-status-reserved text-status-reserved' : 'text-muted-foreground/50')}
        />
      ))}
    </span>
  );
}

/** Accessible 1–5 star picker: a radio group (arrow keys move between stars). */
function StarInput({ value, onChange, error }: { value: number; onChange: (v: number) => void; error?: string }) {
  const name = useId();
  const [hover, setHover] = useState(0);
  const labels = ['Poor', 'Fair', 'Good', 'Very good', 'Excellent'];
  return (
    <fieldset>
      <legend className="mb-2 text-sm font-medium">
        Your rating <span className="text-destructive" aria-hidden="true">*</span>
      </legend>
      <div className="flex items-center gap-1" onMouseLeave={() => setHover(0)}>
        {[1, 2, 3, 4, 5].map((i) => (
          <label key={i} className="cursor-pointer rounded-md p-1 has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring" onMouseEnter={() => setHover(i)}>
            <input type="radio" name={name} value={i} checked={value === i} onChange={() => onChange(i)} className="sr-only" />
            <Star
              aria-hidden="true"
              className={cn(
                'size-8 transition-colors duration-fast',
                i <= (hover || value) ? 'fill-status-reserved text-status-reserved' : 'text-muted-foreground/50',
              )}
            />
            <span className="sr-only">
              {i} star{i > 1 ? 's' : ''} — {labels[i - 1]}
            </span>
          </label>
        ))}
        <span className="ml-2 text-sm text-muted-foreground" aria-hidden="true">
          {hover || value ? labels[(hover || value) - 1] : ''}
        </span>
      </div>
      {error ? (
        <p role="alert" className="mt-1 text-sm font-medium text-destructive">
          {error}
        </p>
      ) : null}
    </fieldset>
  );
}

function ReviewForm({ stationId, existing, onDone }: { stationId: string; existing: MyReview | null; onDone: () => void }) {
  const { save, remove } = useReviewMutations(stationId);
  const [rating, setRating] = useState(existing?.rating ?? 0);
  const [comment, setComment] = useState(existing?.comment ?? '');
  const [error, setError] = useState<string | undefined>();

  useEffect(() => {
    setRating(existing?.rating ?? 0);
    setComment(existing?.comment ?? '');
  }, [existing]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!rating) {
      setError('Choose a star rating');
      return;
    }
    setError(undefined);
    try {
      await save.mutateAsync({ rating, comment });
      toast.success(existing ? 'Review updated' : 'Thanks for your review!');
      onDone();
    } catch (err) {
      toast.error(toApiError(err).message);
    }
  };

  return (
    <form onSubmit={submit} className="grid gap-4 rounded-lg border bg-muted/40 p-4" noValidate>
      <StarInput value={rating} onChange={setRating} error={error} />
      <Field label="Comment" hint={`Optional · ${comment.length}/2000`}>
        <Textarea
          rows={3}
          maxLength={2000}
          value={comment}
          onChange={(e) => setComment(e.target.value)}
          placeholder="How was charging here? Parking, waiting time, charger condition…"
        />
      </Field>
      {existing?.status === 'hidden' ? (
        <p className="text-sm text-muted-foreground">Your review is hidden by a moderator, so only you can see it.</p>
      ) : null}
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={save.isPending}>
          {save.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
          {existing ? 'Update review' : 'Post review'}
        </Button>
        <Button type="button" variant="ghost" onClick={onDone}>
          Cancel
        </Button>
        {existing ? (
          <Button
            type="button"
            variant="ghost"
            className="text-destructive hover:text-destructive sm:ml-auto"
            disabled={remove.isPending}
            onClick={async () => {
              try {
                await remove.mutateAsync();
                toast.success('Review deleted');
                onDone();
              } catch (err) {
                toast.error(toApiError(err).message);
              }
            }}
          >
            Delete review
          </Button>
        ) : null}
      </div>
    </form>
  );
}

interface Props {
  stationId: string;
  avg: number;
  count: number;
  /** Signed-in app view: allow writing / editing your review. */
  canWrite: boolean;
}

export function StationReviews({ stationId, avg, count, canWrite }: Props) {
  const [page, setPage] = useState(1);
  const [editing, setEditing] = useState(false);
  const { data, isLoading, isError, refetch, isFetching } = useStationReviews(stationId, page);
  const mine = useMyReview(stationId, canWrite);

  return (
    <Card>
      <CardHeader className="flex-row flex-wrap items-center justify-between gap-3 space-y-0">
        <CardTitle className="flex items-center gap-2">
          <MessageSquareText className="size-5 text-primary" aria-hidden="true" /> Reviews
        </CardTitle>
        {canWrite && !editing ? (
          <Button variant="outline" size="sm" onClick={() => setEditing(true)} disabled={mine.isLoading}>
            {mine.data ? 'Edit your review' : 'Write a review'}
          </Button>
        ) : !canWrite ? (
          <Link to="/login" className="text-sm font-medium text-primary underline-offset-2 hover:underline">
            Sign in to review
          </Link>
        ) : null}
      </CardHeader>
      <CardContent className="grid gap-6">
        {editing ? <ReviewForm stationId={stationId} existing={mine.data ?? null} onDone={() => setEditing(false)} /> : null}

        {count > 0 && data ? (
          <div className="grid items-center gap-4 sm:grid-cols-[auto_1fr]">
            <div className="text-center sm:pr-6">
              <p className="text-4xl font-bold tabular-nums">{avg.toFixed(1)}</p>
              <Stars value={avg} />
              <p className="mt-1 text-sm text-muted-foreground">
                {count} review{count === 1 ? '' : 's'}
              </p>
            </div>
            <ul className="grid gap-1.5" aria-label="Rating breakdown">
              {(['5', '4', '3', '2', '1'] as const).map((k) => {
                const n = data.breakdown[k] ?? 0;
                const pct = count ? Math.round((n / count) * 100) : 0;
                return (
                  <li key={k} className="grid grid-cols-[2.5rem_1fr_2rem] items-center gap-2 text-sm">
                    <span className="tabular-nums text-muted-foreground">{k} ★</span>
                    <span className="h-2 overflow-hidden rounded-full bg-muted" aria-hidden="true">
                      <span className="block h-full rounded-full bg-status-reserved" style={{ width: `${pct}%` }} />
                    </span>
                    <span className="text-right tabular-nums text-muted-foreground">
                      {n}
                      <span className="sr-only"> with {k} star{k === '1' ? '' : 's'}</span>
                    </span>
                  </li>
                );
              })}
            </ul>
          </div>
        ) : null}

        {isError ? (
          <ErrorState message="Reviews couldn’t be loaded." onRetry={() => refetch()} />
        ) : isLoading ? (
          <div className="grid gap-3" aria-hidden="true">
            <Skeleton className="h-16" />
            <Skeleton className="h-16" />
          </div>
        ) : !data || data.data.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            No reviews yet.{canWrite ? ' Be the first to share how charging went here.' : ''}
          </p>
        ) : (
          <>
            <ul className="divide-y border-t">
              {data.data.map((r) => (
                <li key={r.id} className="py-4">
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                    <Stars value={r.rating} />
                    <span className="text-sm font-medium">
                      {r.author}
                      {r.is_mine ? <span className="ml-1.5 text-xs font-normal text-primary">(you)</span> : null}
                    </span>
                    <span className="text-xs text-muted-foreground">
                      {formatDateTime(r.created_at, { dateStyle: 'medium' })}
                      {r.edited ? ' · edited' : ''}
                    </span>
                  </div>
                  {r.comment ? <p className="mt-2 whitespace-pre-line text-sm">{r.comment}</p> : null}
                </li>
              ))}
            </ul>
            {data.total_pages > 1 ? (
              <nav className="flex items-center justify-between gap-2" aria-label="Review pages">
                <Button variant="outline" size="sm" disabled={page <= 1 || isFetching} onClick={() => setPage((p) => p - 1)}>
                  Newer
                </Button>
                <span className="text-sm text-muted-foreground">
                  Page {data.page} of {data.total_pages}
                </span>
                <Button variant="outline" size="sm" disabled={page >= data.total_pages || isFetching} onClick={() => setPage((p) => p + 1)}>
                  Older
                </Button>
              </nav>
            ) : null}
          </>
        )}
      </CardContent>
    </Card>
  );
}
