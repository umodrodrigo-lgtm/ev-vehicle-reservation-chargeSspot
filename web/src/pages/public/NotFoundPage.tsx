import { Button } from '@chargespot/ui';
import { Unplug } from 'lucide-react';
import { Link } from 'react-router-dom';
import { usePageMeta } from '@/lib/seo';

export function NotFoundPage() {
  usePageMeta({ title: 'Page not found', noindex: true });
  return (
    <div className="container grid min-h-[60vh] place-items-center py-16 text-center">
      <div className="max-w-md">
        <span className="mx-auto grid size-14 place-items-center rounded-full bg-muted">
          <Unplug className="size-7 text-muted-foreground" aria-hidden="true" />
        </span>
        <h1 className="mt-6 text-3xl">This page is unplugged</h1>
        <p className="mt-2 text-muted-foreground">We couldn’t find what you were looking for. It may have moved, or the link may be wrong.</p>
        <div className="mt-6 flex flex-wrap justify-center gap-3">
          <Button asChild>
            <Link to="/">Go home</Link>
          </Button>
          <Button asChild variant="outline">
            <Link to="/stations">Find stations</Link>
          </Button>
        </div>
      </div>
    </div>
  );
}
