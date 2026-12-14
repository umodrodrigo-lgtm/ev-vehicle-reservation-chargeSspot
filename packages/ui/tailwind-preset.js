// Shared ChargeSpot Tailwind preset (Tailwind CSS v3) used by web/ and admin/.
// Colors map to CSS variables in ./src/tokens.css — never use raw hex in components.
import animate from 'tailwindcss-animate';
import defaultTheme from 'tailwindcss/defaultTheme.js';

const hsl = (name) => `hsl(var(--${name}) / <alpha-value>)`;

/** @type {import('tailwindcss').Config} */
export default {
  darkMode: ['class'],
  theme: {
    container: {
      center: true,
      padding: { DEFAULT: '1rem', sm: '1.5rem', lg: '2rem' },
      screens: { '2xl': '1280px' },
    },
    extend: {
      screens: { xs: '375px', '2xl': '1440px' },
      colors: {
        border: hsl('border'),
        input: hsl('input'),
        ring: hsl('ring'),
        background: hsl('background'),
        foreground: hsl('foreground'),
        primary: { DEFAULT: hsl('primary'), foreground: hsl('primary-foreground') },
        secondary: { DEFAULT: hsl('secondary'), foreground: hsl('secondary-foreground') },
        muted: { DEFAULT: hsl('muted'), foreground: hsl('muted-foreground') },
        accent: { DEFAULT: hsl('accent'), foreground: hsl('accent-foreground') },
        cta: { DEFAULT: hsl('cta'), foreground: hsl('cta-foreground') },
        destructive: { DEFAULT: hsl('destructive'), foreground: hsl('destructive-foreground') },
        card: { DEFAULT: hsl('card'), foreground: hsl('card-foreground') },
        popover: { DEFAULT: hsl('popover'), foreground: hsl('popover-foreground') },
        status: {
          available: { DEFAULT: hsl('status-available'), bg: hsl('status-available-bg') },
          reserved: { DEFAULT: hsl('status-reserved'), bg: hsl('status-reserved-bg') },
          charging: { DEFAULT: hsl('status-charging'), bg: hsl('status-charging-bg') },
          maintenance: { DEFAULT: hsl('status-maintenance'), bg: hsl('status-maintenance-bg') },
          offline: { DEFAULT: hsl('status-offline'), bg: hsl('status-offline-bg') },
        },
        chart: {
          1: hsl('chart-1'),
          2: hsl('chart-2'),
          3: hsl('chart-3'),
          4: hsl('chart-4'),
          5: hsl('chart-5'),
        },
      },
      fontFamily: {
        sans: ['"Inter Variable"', 'Inter', ...defaultTheme.fontFamily.sans],
        mono: ['"JetBrains Mono Variable"', '"JetBrains Mono"', ...defaultTheme.fontFamily.mono],
      },
      borderRadius: {
        lg: 'var(--radius)',
        md: 'calc(var(--radius) - 4px)',
        sm: 'calc(var(--radius) - 6px)',
      },
      boxShadow: {
        sm: 'var(--shadow-sm)',
        md: 'var(--shadow-md)',
        lg: 'var(--shadow-lg)',
        xl: 'var(--shadow-xl)',
      },
      spacing: {
        'space-xs': 'var(--space-xs)',
        'space-sm': 'var(--space-sm)',
        'space-md': 'var(--space-md)',
        'space-lg': 'var(--space-lg)',
        'space-xl': 'var(--space-xl)',
        'space-2xl': 'var(--space-2xl)',
        'space-3xl': 'var(--space-3xl)',
        touch: '2.75rem', // 44px minimum touch target
      },
      minHeight: { touch: '2.75rem' },
      minWidth: { touch: '2.75rem' },
      zIndex: {
        sticky: '10',
        'map-controls': '20',
        header: '40',
        overlay: '50',
        modal: '60',
        toast: '100',
      },
      transitionDuration: {
        fast: '150ms',
        base: '200ms',
        slow: '300ms',
      },
      transitionTimingFunction: {
        standard: 'cubic-bezier(0.2, 0, 0, 1)',
      },
      keyframes: {
        'accordion-down': { from: { height: '0' }, to: { height: 'var(--radix-accordion-content-height)' } },
        'accordion-up': { from: { height: 'var(--radix-accordion-content-height)' }, to: { height: '0' } },
        'charge-pulse': { '0%,100%': { opacity: '1' }, '50%': { opacity: '0.55' } },
      },
      animation: {
        'accordion-down': 'accordion-down 200ms cubic-bezier(0.2,0,0,1)',
        'accordion-up': 'accordion-up 140ms cubic-bezier(0.2,0,0,1)',
        'charge-pulse': 'charge-pulse 2s ease-in-out infinite',
      },
    },
  },
  plugins: [animate],
};
