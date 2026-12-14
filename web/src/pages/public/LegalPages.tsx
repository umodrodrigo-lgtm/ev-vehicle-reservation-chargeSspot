import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { PageHeader } from '@/components/common/PageHeader';
import { usePageMeta } from '@/lib/seo';

const UPDATED = '8 December 2026';

function LegalLayout({ title, intro, sections }: { title: string; intro: ReactNode; sections: { title: string; body: ReactNode }[] }) {
  return (
    <>
      <PageHeader eyebrow="Legal" title={title}>
        <p>{intro}</p>
        <p className="mt-2 text-sm">Last updated {UPDATED}</p>
      </PageHeader>
      <div className="container py-12">
        <div className="mb-8 max-w-3xl rounded-md border border-status-reserved/40 bg-status-reserved-bg p-4 text-sm text-status-reserved">
          This is template text for a demonstration project and is not legal advice. Have it reviewed before real use.
        </div>
        <div className="grid max-w-3xl gap-8">
          {sections.map((s, i) => (
            <section key={s.title} aria-labelledby={`legal-${i}`}>
              <h2 id={`legal-${i}`} className="text-xl">
                {i + 1}. {s.title}
              </h2>
              <div className="mt-3 grid gap-3 leading-relaxed text-muted-foreground">{s.body}</div>
            </section>
          ))}
        </div>
      </div>
    </>
  );
}

export function TermsPage() {
  usePageMeta({ title: 'Terms of use', description: 'The rules for using ChargeSpot to find and reserve EV chargers.' });
  return (
    <LegalLayout
      title="Terms of use"
      intro="These terms cover your use of the ChargeSpot website and app for finding and reserving EV charging time."
      sections={[
        {
          title: 'Your account',
          body: (
            <p>
              Keep your sign-in details private and your contact details accurate. You’re responsible for bookings made
              from your account. You must be 18 or older to make reservations.
            </p>
          ),
        },
        {
          title: 'Reservations',
          body: (
            <>
              <p>
                A confirmed reservation gives you use of the chosen charger for the booked time. Slots are held for a few
                minutes while you book and released automatically if you don’t confirm.
              </p>
              <p>
                Check in with your QR code or PIN between 10 minutes before your start time and the end of the grace
                period. Charging-time and energy figures are estimates.
              </p>
            </>
          ),
        },
        {
          title: 'Cancellations and no-shows',
          body: (
            <p>
              Cancel before the cut-off shown in the app. If you don’t check in within the grace period, the booking is
              marked as a no-show and the slot is released. Repeated no-shows temporarily suspend booking for 7 days.
            </p>
          ),
        },
        {
          title: 'Payments',
          body: (
            <p>
              ChargeSpot does not take payments. Charging is paid to the station operator under their own terms. Any
              prices shown are estimates.
            </p>
          ),
        },
        {
          title: 'Station information',
          body: (
            <p>
              We show charger status and station details as provided by operators and our systems. We can’t guarantee a
              charger will work as expected; report problems in the app so we can follow up with the operator.
            </p>
          ),
        },
        {
          title: 'Acceptable use',
          body: <p>Don’t misuse the service — for example by booking slots you don’t intend to use, scraping data, or interfering with other users.</p>,
        },
        {
          title: 'Contact',
          body: (
            <p>
              Questions about these terms? <Link to="/contact" className="text-primary underline underline-offset-2">Contact us</Link>.
            </p>
          ),
        },
      ]}
    />
  );
}

export function PrivacyPage() {
  usePageMeta({ title: 'Privacy policy', description: 'What personal data ChargeSpot collects, why, and your choices.' });
  return (
    <LegalLayout
      title="Privacy policy"
      intro="How ChargeSpot collects, uses and protects your personal information."
      sections={[
        {
          title: 'What we collect',
          body: (
            <ul className="list-disc space-y-1 pl-5">
              <li>Account details: name, email address and (optionally) phone number.</li>
              <li>Your vehicles: model, nickname and number plate, used to match compatible chargers.</li>
              <li>Bookings and charging sessions, reviews and issue reports you submit.</li>
              <li>Messages you send through the contact form.</li>
              <li>Technical data such as IP address and device type, used for security and rate limiting.</li>
            </ul>
          ),
        },
        {
          title: 'Location',
          body: (
            <p>
              If you use “Near me”, your browser shares your approximate location to sort nearby stations. It’s used for
              that search only and is not stored on our servers. Place searches are sent to OpenStreetMap’s Nominatim
              service without any account information.
            </p>
          ),
        },
        {
          title: 'How we use it',
          body: <p>To run reservations, send booking notifications you’ve enabled, keep the service secure, and answer your questions. We don’t sell personal data.</p>,
        },
        {
          title: 'Sharing',
          body: <p>Station operators may see booking details needed to serve you at the charger (booking code, time and vehicle). We use service providers for hosting and email under confidentiality terms.</p>,
        },
        {
          title: 'Retention and security',
          body: <p>Passwords are stored as one-way hashes. Sign-in sessions use short-lived tokens. We keep data only as long as needed for the purposes above or as required by law.</p>,
        },
        {
          title: 'Your choices',
          body: (
            <p>
              Update your profile and notification preferences in the app, or{' '}
              <Link to="/contact" className="text-primary underline underline-offset-2">
                contact us
              </Link>{' '}
              to access, correct or delete your data.
            </p>
          ),
        },
      ]}
    />
  );
}
