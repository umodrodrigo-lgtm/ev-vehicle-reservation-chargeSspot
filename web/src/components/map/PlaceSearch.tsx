import { Input, cn } from '@chargespot/ui';
import { Loader2, MapPin, Search, X } from 'lucide-react';
import { useEffect, useId, useRef, useState } from 'react';
import { searchPlaces, type Place } from '@/lib/geocode';
import { useDebouncedValue } from '@/lib/hooks';

interface Props {
  onPick: (p: Place) => void;
  onClear?: () => void;
  className?: string;
  placeholder?: string;
}

/**
 * Address / place search backed by Nominatim, as an accessible combobox
 * (WAI-ARIA 1.2 pattern: arrow keys, Enter, Escape). Input is debounced 600 ms and
 * requests are rate-limited + cached in lib/geocode.ts.
 */
export function PlaceSearch({ onPick, onClear, className, placeholder = 'Search a town or address' }: Props) {
  const [text, setText] = useState('');
  const [results, setResults] = useState<Place[]>([]);
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(-1);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const picked = useRef<string | null>(null);
  const debounced = useDebouncedValue(text, 600);
  const listId = useId();
  const statusId = useId();

  useEffect(() => {
    const q = debounced.trim();
    if (q.length < 3 || q === picked.current) {
      setResults([]);
      setLoading(false);
      return;
    }
    const ctrl = new AbortController();
    setLoading(true);
    setError(null);
    searchPlaces(q, ctrl.signal)
      .then((r) => {
        setResults(r);
        setOpen(true);
        setActive(-1);
      })
      .catch((e: Error) => {
        if (e.name !== 'AbortError') setError('Place search is unavailable right now.');
      })
      .finally(() => !ctrl.signal.aborted && setLoading(false));
    return () => ctrl.abort();
  }, [debounced]);

  const pick = (p: Place) => {
    picked.current = p.label;
    setText(p.label);
    setOpen(false);
    setResults([]);
    onPick(p);
  };

  const showList = open && (results.length > 0 || (!loading && debounced.trim().length >= 3 && debounced !== picked.current));

  return (
    <div className={cn('relative', className)}>
      <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden="true" />
      <Input
        role="combobox"
        aria-label="Search for a place"
        aria-autocomplete="list"
        aria-expanded={showList}
        aria-controls={listId}
        aria-activedescendant={active >= 0 ? `${listId}-${active}` : undefined}
        aria-describedby={statusId}
        autoComplete="off"
        placeholder={placeholder}
        value={text}
        className="pl-9 pr-10"
        onChange={(e) => {
          setText(e.target.value);
          picked.current = null;
          setOpen(true);
        }}
        onFocus={() => results.length && setOpen(true)}
        onBlur={() => setTimeout(() => setOpen(false), 150)}
        onKeyDown={(e) => {
          if (e.key === 'ArrowDown') {
            e.preventDefault();
            setOpen(true);
            setActive((i) => Math.min(i + 1, results.length - 1));
          } else if (e.key === 'ArrowUp') {
            e.preventDefault();
            setActive((i) => Math.max(i - 1, 0));
          } else if (e.key === 'Enter' && open && results.length) {
            e.preventDefault();
            pick(results[Math.max(active, 0)]);
          } else if (e.key === 'Escape') {
            setOpen(false);
          }
        }}
      />
      <span className="absolute right-1 top-1/2 -translate-y-1/2">
        {loading ? (
          <Loader2 className="mr-2.5 size-4 animate-spin text-muted-foreground" aria-hidden="true" />
        ) : text ? (
          <button
            type="button"
            aria-label="Clear place search"
            className="grid size-9 cursor-pointer place-items-center rounded-md text-muted-foreground transition-colors duration-fast hover:bg-accent hover:text-foreground"
            onClick={() => {
              setText('');
              setResults([]);
              picked.current = null;
              onClear?.();
            }}
          >
            <X className="size-4" aria-hidden="true" />
          </button>
        ) : null}
      </span>
      <p id={statusId} className="sr-only" aria-live="polite">
        {loading ? 'Searching places' : error ? error : showList ? `${results.length} places found` : ''}
      </p>
      {error ? <p className="mt-1 text-xs text-destructive">{error}</p> : null}
      {showList ? (
        <ul
          id={listId}
          role="listbox"
          aria-label="Places"
          className="absolute inset-x-0 top-full z-modal mt-1 max-h-72 overflow-auto rounded-md border bg-popover p-1 shadow-lg"
        >
          {results.length === 0 ? (
            <li className="px-3 py-2.5 text-sm text-muted-foreground">No places found in Sri Lanka. Try a town name.</li>
          ) : (
            results.map((p, i) => (
              <li
                key={p.id}
                id={`${listId}-${i}`}
                role="option"
                aria-selected={i === active}
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => pick(p)}
                className={cn(
                  'flex min-h-touch cursor-pointer items-start gap-2 rounded-sm px-3 py-2 text-sm transition-colors duration-fast',
                  i === active ? 'bg-accent text-accent-foreground' : 'hover:bg-accent',
                )}
              >
                <MapPin className="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
                <span className="line-clamp-2">{p.label}</span>
              </li>
            ))
          )}
          <li className="px-3 pb-1 pt-2 text-[11px] text-muted-foreground" aria-hidden="true">
            Search by OpenStreetMap Nominatim
          </li>
        </ul>
      ) : null}
    </div>
  );
}
