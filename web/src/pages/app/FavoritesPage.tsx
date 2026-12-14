import { Button, Skeleton } from '@chargespot/ui';
import { Heart, MapPin } from 'lucide-react';
import { Link } from 'react-router-dom';
import { EmptyState, ErrorState } from '@/components/common/States';
import { AppPage } from '@/components/layout/AppLayout';
import { StationCard } from '@/components/stations/StationCard';
import { useStations } from '@/lib/queries';
import { usePageMeta } from '@/lib/seo';

export function FavoritesPage() {
  usePageMeta({ title: 'Favorite stations', noindex: true });
  const { data, isLoading, isError, refetch } = useStations({}, { favorites: true });
  const stations = data?.data ?? [];

  return (
    <AppPage
      title="Favorite stations"
      description="Stations you’ve saved for quick booking, with current availability."
      actions={
        <Button asChild variant="outline">
          <Link to="/app/find">
            <MapPin aria-hidden="true" /> Find stations
          </Link>
        </Button>
      }
    >
      {isError ? (
        <ErrorState onRetry={() => refetch()} />
      ) : isLoading ? (
        <div className="grid gap-3 md:grid-cols-2" aria-hidden="true">
          {[0, 1, 2, 3].map((i) => (
            <Skeleton key={i} className="h-32" />
          ))}
        </div>
      ) : stations.length === 0 ? (
        <EmptyState
          icon={Heart}
          title="No favorites yet"
          action={
            <Button asChild>
              <Link to="/app/find">Browse stations</Link>
            </Button>
          }
        >
          Tap the heart on any station page to keep it here.
        </EmptyState>
      ) : (
        <ul className="grid gap-3 md:grid-cols-2" aria-label={`${stations.length} favorite station${stations.length === 1 ? '' : 's'}`}>
          {stations.map((s) => (
            <StationCard key={s.id} station={s} href={`/app/stations/${s.id}`} />
          ))}
        </ul>
      )}
    </AppPage>
  );
}
