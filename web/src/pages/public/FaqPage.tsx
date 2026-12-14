import { Accordion, AccordionContent, AccordionItem, AccordionTrigger, Button } from '@chargespot/ui';
import { Link } from 'react-router-dom';
import { PageHeader } from '@/components/common/PageHeader';
import { FAQ } from '@/content/faq';
import { usePageMeta } from '@/lib/seo';

export function FaqPage() {
  usePageMeta({
    title: 'Frequently asked questions',
    description: 'How ChargeSpot works: supported cars and connectors, booking length, check-in, cancellations and no-shows.',
  });
  return (
    <>
      <PageHeader eyebrow="Help" title="Frequently asked questions">
        Everything about finding, booking and using chargers with ChargeSpot.
      </PageHeader>
      <div className="container grid gap-12 py-16 lg:grid-cols-[14rem_1fr]">
        <nav aria-label="FAQ sections" className="hidden lg:block">
          <ul className="sticky top-24 grid gap-1 text-sm">
            {FAQ.map((g, i) => (
              <li key={g.title}>
                <a href={`#faq-${i}`} className="inline-flex min-h-10 items-center text-muted-foreground transition-colors duration-fast hover:text-primary">
                  {g.title}
                </a>
              </li>
            ))}
          </ul>
        </nav>
        <div className="grid gap-12">
          {FAQ.map((g, gi) => (
            <section key={g.title} id={`faq-${gi}`} aria-labelledby={`faq-${gi}-title`} className="scroll-mt-24">
              <h2 id={`faq-${gi}-title`} className="text-2xl">
                {g.title}
              </h2>
              <Accordion type="multiple" className="mt-4 border-t">
                {g.items.map((f, i) => (
                  <AccordionItem key={f.q} value={`${gi}-${i}`}>
                    <AccordionTrigger>{f.q}</AccordionTrigger>
                    <AccordionContent>{f.a}</AccordionContent>
                  </AccordionItem>
                ))}
              </Accordion>
            </section>
          ))}
          <div className="rounded-lg border bg-card p-6">
            <h2 className="text-lg font-semibold">Still have a question?</h2>
            <p className="mt-1 text-muted-foreground">We usually reply within two business days.</p>
            <Button asChild className="mt-4">
              <Link to="/contact">Contact us</Link>
            </Button>
          </div>
        </div>
      </div>
    </>
  );
}
