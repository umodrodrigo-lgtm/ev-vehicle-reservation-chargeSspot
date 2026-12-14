import { Button } from '@chargespot/ui';
import { Link } from 'react-router-dom';
import { Empty } from '@/components/common';

export function NotFoundPage() {
  return (
    <Empty title="Page not found">
      <Button asChild variant="outline" className="mt-2">
        <Link to="/">Back to the dashboard</Link>
      </Button>
    </Empty>
  );
}
