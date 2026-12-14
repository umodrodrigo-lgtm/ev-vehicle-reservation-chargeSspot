import { useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';

export function useIsDark() {
  const [dark, setDark] = useState(() => document.documentElement.classList.contains('dark'));
  useEffect(() => {
    const el = document.documentElement;
    const obs = new MutationObserver(() => setDark(el.classList.contains('dark')));
    obs.observe(el, { attributes: true, attributeFilter: ['class'] });
    return () => obs.disconnect();
  }, []);
  return dark;
}

export function useDebounced<T>(value: T, ms = 300) {
  const [v, setV] = useState(value);
  useEffect(() => {
    const t = setTimeout(() => setV(value), ms);
    return () => clearTimeout(t);
  }, [value, ms]);
  return v;
}

export function usePageTitle(title: string) {
  useEffect(() => {
    document.title = `${title} · ChargeSpot Admin`;
  }, [title]);
}

/**
 * List filters kept in the URL (shareable, survive reload). Changing any filter resets the
 * page to 1.
 */
export function useUrlFilters<K extends string>(keys: readonly K[]) {
  const [params, setParams] = useSearchParams();
  const values = Object.fromEntries(keys.map((k) => [k, params.get(k) ?? ''])) as Record<K, string>;
  const page = Math.max(1, Number(params.get('page')) || 1);
  const set = (patch: Partial<Record<K | 'page', string | number>>) => {
    const next = new URLSearchParams(params);
    for (const [k, v] of Object.entries(patch)) {
      if (v === '' || v === undefined || v === null) next.delete(k);
      else next.set(k, String(v));
    }
    if (!('page' in patch)) next.delete('page');
    setParams(next, { replace: true });
  };
  /** Non-empty filters as API query params. */
  const query = Object.fromEntries(Object.entries(values).filter(([, v]) => v !== '')) as Partial<Record<K, string>>;
  return { values, page, set, query };
}
