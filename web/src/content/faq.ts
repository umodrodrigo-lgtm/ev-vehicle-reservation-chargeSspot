export interface FaqItem {
  q: string;
  a: string;
}
export interface FaqGroup {
  title: string;
  items: FaqItem[];
}

export const FAQ: FaqGroup[] = [
  {
    title: 'Getting started',
    items: [
      {
        q: 'Do I need an account to find a charger?',
        a: 'No. Anyone can browse stations and see live availability. You need a free account to add your car and reserve a time slot.',
      },
      {
        q: 'Which cars are supported?',
        a: 'Pick your brand, model and variant from our catalog — BYD, Nissan, MG, Hyundai, Kia, Tesla and more. We fill in the battery size, charging limits and plug types for you. If your car is missing, tell us with the “Can’t find my car?” form and we’ll add it.',
      },
      {
        q: 'How do you know which chargers fit my car?',
        a: 'Every charger lists its connectors (Type 2, CCS2, CHAdeMO or GB/T). We only offer chargers that share a connector with your car, and we use your car’s AC or DC limit to work out the real charging speed.',
      },
    ],
  },
  {
    title: 'Booking & charging',
    items: [
      {
        q: 'How is the booking length worked out?',
        a: 'We take your battery’s usable capacity, how much charge you want to add and the charger’s effective power, then add a 10% efficiency buffer and round up to the next time slot. You can always see the estimate before you confirm.',
      },
      {
        q: 'Can someone else take my slot?',
        a: 'No. Once confirmed, your slot is guaranteed — the system makes overlapping bookings on the same charger impossible. While you’re booking, the slot is held for you for 5 minutes.',
      },
      {
        q: 'How do I check in when I arrive?',
        a: 'Scan your booking QR code or enter your 6-digit PIN at the charger, from 10 minutes before your start time until the end of the grace period.',
      },
      {
        q: 'What happens if I miss my booking?',
        a: 'If you don’t check in before the grace period ends, the slot is released for other drivers and your account gets a no-show strike. Too many strikes pause booking for 7 days, so please cancel if your plans change.',
      },
      {
        q: 'Can I cancel or extend?',
        a: 'Yes. You can cancel up to the cut-off time before your start, and extend a booking if the next slot on that charger is free.',
      },
    ],
  },
  {
    title: 'Payments & data',
    items: [
      {
        q: 'How do I pay?',
        a: 'ChargeSpot handles reservations only. Pay the station operator directly as you do today; any cost shown in the app is an estimate.',
      },
      {
        q: 'Is the station information accurate?',
        a: 'Charger status updates live from the network. The stations and vehicle specifications in this demo are sample data and should be verified before real-world use.',
      },
    ],
  },
];

/** A short selection for the home page. */
export const HOME_FAQ: FaqItem[] = [FAQ[0].items[0], FAQ[0].items[2], FAQ[1].items[1], FAQ[1].items[3], FAQ[2].items[0]];
