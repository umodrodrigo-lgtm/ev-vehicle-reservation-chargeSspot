import { StationFinder } from '@/components/stations/StationFinder';
import { usePageMeta } from '@/lib/seo';

export function FindBookPage() {
  usePageMeta({ title: 'Find & Book', noindex: true });
  // Mobile: viewport minus top bar (3.5rem) and bottom tab bar (4rem + safe area). Desktop: full height.
  return <StationFinder mode="app" className="h-[calc(100dvh-7.5rem-env(safe-area-inset-bottom))] lg:h-dvh" />;
}
