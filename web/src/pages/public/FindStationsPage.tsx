import { StationFinder } from '@/components/stations/StationFinder';
import { usePageMeta } from '@/lib/seo';

export function FindStationsPage() {
  usePageMeta({
    title: 'Find EV charging stations',
    description: 'Map of EV charging stations in Sri Lanka with live charger availability, connector types and opening hours.',
  });
  return <StationFinder mode="public" className="h-[calc(100dvh-4rem-1px)]" />;
}
