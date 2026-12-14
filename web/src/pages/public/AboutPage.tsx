import { Button, Card } from '@chargespot/ui';
import { Leaf, MapPinned, ShieldCheck, Users, type LucideIcon } from 'lucide-react';
import { Link } from 'react-router-dom';
import { PageHeader } from '@/components/common/PageHeader';
import { usePageMeta } from '@/lib/seo';

const VALUES: { icon: LucideIcon; title: string; body: string }[] = [
  { icon: MapPinned, title: 'Reliable information', body: 'Live charger status and real compatibility, so a trip to the charger is never wasted.' },
  { icon: ShieldCheck, title: 'Fair access', body: 'Guaranteed slots, clear rules for cancellations and no-shows, and the same rules for everyone.' },
  { icon: Users, title: 'Built with drivers', body: 'Features come from what Sri Lankan EV owners tell us — from Leaf owners on CHAdeMO to new BYD drivers.' },
  { icon: Leaf, title: 'Cleaner journeys', body: 'Making charging predictable makes going electric easier for everyone.' },
];

export function AboutPage() {
  usePageMeta({
    title: 'About us',
    description: 'ChargeSpot helps EV drivers in Sri Lanka find compatible chargers, see live availability and reserve charging time.',
  });
  return (
    <>
      <PageHeader eyebrow="About" title="Making EV charging in Sri Lanka predictable">
        More electric cars are arriving every month, but charging still means guessing: is the charger free, does it fit
        my car, how long will it take? ChargeSpot answers all three before you leave home.
      </PageHeader>
      <section className="container grid gap-12 py-16 lg:grid-cols-2" aria-labelledby="story-title">
        <div>
          <h2 id="story-title" className="text-2xl sm:text-3xl">
            Our story
          </h2>
          <div className="mt-4 grid gap-4 text-muted-foreground">
            <p>
              ChargeSpot started with a simple frustration: arriving at a fast charger in Galle to find it occupied — and
              the only free plug didn’t fit the car. Station networks were growing, but drivers had no way to plan around
              them.
            </p>
            <p>
              We built a single place that knows every charger’s connectors and live status, understands each car’s
              battery and charging limits, and lets drivers reserve a slot sized to the charge they actually need.
            </p>
            <p>
              We work with station operators across Colombo, Kandy, Galle and Negombo, and we’re expanding with the
              network.
            </p>
          </div>
        </div>
        <ul className="grid gap-4 sm:grid-cols-2">
          {VALUES.map((v) => (
            <li key={v.title}>
              <Card className="h-full p-5">
                <v.icon className="size-6 text-primary" aria-hidden="true" />
                <h3 className="mt-3 font-semibold">{v.title}</h3>
                <p className="mt-1 text-sm text-muted-foreground">{v.body}</p>
              </Card>
            </li>
          ))}
        </ul>
      </section>
      <section className="container pb-16" aria-labelledby="operators-title">
        <Card className="flex flex-col items-start gap-4 p-6 sm:flex-row sm:items-center sm:justify-between sm:p-8">
          <div>
            <h2 id="operators-title" className="text-xl sm:text-2xl">
              Run a charging station?
            </h2>
            <p className="mt-1 text-muted-foreground">List your chargers and let drivers book ahead. We’d love to hear from you.</p>
          </div>
          <Button asChild>
            <Link to="/contact?topic=operator">Talk to us</Link>
          </Button>
        </Card>
      </section>
    </>
  );
}
