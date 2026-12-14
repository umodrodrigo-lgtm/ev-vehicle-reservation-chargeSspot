import { useEffect } from 'react';

const SITE = 'ChargeSpot';
const DEFAULT_DESC =
  'Find compatible EV charging stations in Sri Lanka, check live availability and reserve a charging slot in seconds.';

function setMeta(attr: 'name' | 'property', key: string, content: string) {
  let el = document.head.querySelector<HTMLMetaElement>(`meta[${attr}="${key}"]`);
  if (!el) {
    el = document.createElement('meta');
    el.setAttribute(attr, key);
    document.head.appendChild(el);
  }
  el.content = content;
}

/** Per-page <title>, description, Open Graph tags and canonical URL. */
export function usePageMeta({ title, description = DEFAULT_DESC, noindex = false }: { title?: string; description?: string; noindex?: boolean }) {
  useEffect(() => {
    const full = title ? `${title} · ${SITE}` : `${SITE} — Find & reserve EV chargers in Sri Lanka`;
    document.title = full;
    setMeta('name', 'description', description);
    setMeta('property', 'og:title', full);
    setMeta('property', 'og:description', description);
    setMeta('property', 'og:url', window.location.origin + window.location.pathname);
    setMeta('name', 'robots', noindex ? 'noindex' : 'index,follow');
    let link = document.head.querySelector<HTMLLinkElement>('link[rel="canonical"]');
    if (!link) {
      link = document.createElement('link');
      link.rel = 'canonical';
      document.head.appendChild(link);
    }
    link.href = window.location.origin + window.location.pathname;
  }, [title, description, noindex]);
}
