/**
 * Nominatim (OpenStreetMap) place search, following the usage policy
 * (https://operations.osmfoundation.org/policies/nominatim/):
 *  - at most 1 request per second from this client (queued, globally serialised),
 *  - results cached in memory + sessionStorage so repeated searches never hit the server,
 *  - callers debounce input (see useDebouncedValue) and need ≥3 characters,
 *  - browsers forbid setting User-Agent; the page's Referer identifies the app instead,
 *    and no personal data is ever sent.
 */
export interface Place {
  id: string;
  label: string;
  lat: number;
  lng: number;
}

const ENDPOINT = 'https://nominatim.openstreetmap.org/search';
const MIN_INTERVAL_MS = 1100;
const CACHE_KEY = 'cs-geocode-v1';

const memory = new Map<string, Place[]>(
  (() => {
    try {
      return JSON.parse(sessionStorage.getItem(CACHE_KEY) ?? '[]') as [string, Place[]][];
    } catch {
      return [];
    }
  })(),
);

function persist() {
  try {
    sessionStorage.setItem(CACHE_KEY, JSON.stringify([...memory].slice(-100)));
  } catch {
    /* storage full or disabled */
  }
}

let queue: Promise<unknown> = Promise.resolve();
let lastRequest = 0;
const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

export async function searchPlaces(query: string, signal?: AbortSignal): Promise<Place[]> {
  const q = query.trim().replace(/\s+/g, ' ').toLowerCase();
  if (q.length < 3) return [];
  const hit = memory.get(q);
  if (hit) return hit;

  const task = queue.then(async () => {
    if (signal?.aborted) throw new DOMException('Aborted', 'AbortError');
    const wait = lastRequest + MIN_INTERVAL_MS - Date.now();
    if (wait > 0) await sleep(wait);
    if (signal?.aborted) throw new DOMException('Aborted', 'AbortError');
    lastRequest = Date.now();
    const params = new URLSearchParams({
      q,
      format: 'jsonv2',
      countrycodes: 'lk',
      limit: '6',
      'accept-language': 'en',
    });
    const res = await fetch(`${ENDPOINT}?${params}`, {
      signal,
      referrerPolicy: 'strict-origin-when-cross-origin',
      headers: { Accept: 'application/json' },
    });
    if (!res.ok) throw new Error(`Place search failed (${res.status})`);
    const rows = (await res.json()) as { place_id: number; display_name: string; lat: string; lon: string }[];
    const places = rows.map((r) => ({
      id: String(r.place_id),
      label: r.display_name.replace(/, Sri Lanka$/, ''),
      lat: Number(r.lat),
      lng: Number(r.lon),
    }));
    memory.set(q, places);
    persist();
    return places;
  });
  queue = task.catch(() => undefined);
  return task;
}
