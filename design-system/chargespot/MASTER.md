# Design System Master File

> **LOGIC:** When building a specific page, first check `design-system/pages/[page-name].md`.
> If that file exists, its rules **override** this Master file.
> If not, strictly follow the rules below.

---

**Project:** ChargeSpot
**Generated:** 2026-12-08 11:29:28
**Category:** EV/Charging Ecosystem
**Design Dials:** Variance 4/10 (Balanced / Modern) | Motion 3/10 (Subtle) | Density 5/10 (Standard)

---

## Global Rules

### Color Palette

| Role | Hex | CSS Variable |
|------|-----|--------------|
| Primary | `#0891B2` | `--color-primary` |
| On Primary | `#000000` | `--color-on-primary` |
| Secondary | `#22D3EE` | `--color-secondary` |
| On Secondary | `#0F172A` | `--color-on-secondary` |
| Accent/CTA | `#16A34A` | `--color-accent` |
| On Accent/CTA | `#000000` | `--color-on-accent` |
| Background | `#ECFEFF` | `--color-background` |
| Foreground | `#164E63` | `--color-foreground` |
| Card | `#FFFFFF` | `--color-card` |
| Card Foreground | `#164E63` | `--color-card-foreground` |
| Muted | `#E8F1F6` | `--color-muted` |
| Muted Foreground | `#475569` | `--color-muted-foreground` |
| Border | `#A5F3FC` | `--color-border` |
| Destructive | `#DC2626` | `--color-destructive` |
| On Destructive | `#FFFFFF` | `--color-on-destructive` |
| Ring | `#0891B2` | `--color-ring` |

**Color Notes:** Electric cyan + eco green [Accent adjusted from #22C55E]

### Typography

- **Heading Font:** Inter
- **Body Font:** Inter
- **Mood:** spatial, legible, glass, system, clean, neutral
- **Google Fonts:** [Inter + Inter](https://fonts.googleapis.com/css2?family=Inter:wght@300;400;500;600&display=swap)

**CSS Import:**
```css
@import url('https://fonts.googleapis.com/css2?family=Inter:wght@300;400;500;600&display=swap');
```

### Spacing Variables

*Density: 5/10 — Standard*

| Token | Value | Usage |
|-------|-------|-------|
| `--space-xs` | `4px` / `0.25rem` | Tight gaps |
| `--space-sm` | `8px` / `0.5rem` | Icon gaps, inline spacing |
| `--space-md` | `16px` / `1rem` | Standard padding |
| `--space-lg` | `24px` / `1.5rem` | Section padding |
| `--space-xl` | `32px` / `2rem` | Large gaps |
| `--space-2xl` | `48px` / `3rem` | Section margins |
| `--space-3xl` | `64px` / `4rem` | Hero padding |

### Shadow Depths

| Level | Value | Usage |
|-------|-------|-------|
| `--shadow-sm` | `0 1px 2px rgba(0,0,0,0.05)` | Subtle lift |
| `--shadow-md` | `0 4px 6px rgba(0,0,0,0.1)` | Cards, buttons |
| `--shadow-lg` | `0 10px 15px rgba(0,0,0,0.1)` | Modals, dropdowns |
| `--shadow-xl` | `0 20px 25px rgba(0,0,0,0.15)` | Hero images, featured cards |

---

## Component Specs

### Buttons

```css
/* Primary Button */
.btn-primary {
  background: #16A34A;
  color: white;
  padding: 12px 24px;
  border-radius: 8px;
  font-weight: 600;
  transition: all 200ms ease;
  cursor: pointer;
}

.btn-primary:hover {
  opacity: 0.9;
  transform: translateY(-1px);
}

/* Secondary Button */
.btn-secondary {
  background: transparent;
  color: #0891B2;
  border: 2px solid #0891B2;
  padding: 12px 24px;
  border-radius: 8px;
  font-weight: 600;
  transition: all 200ms ease;
  cursor: pointer;
}
```

### Cards

```css
.card {
  background: #ECFEFF;
  border-radius: 12px;
  padding: 24px;
  box-shadow: var(--shadow-md);
  transition: all 200ms ease;
  cursor: pointer;
}

.card:hover {
  box-shadow: var(--shadow-lg);
  transform: translateY(-2px);
}
```

### Inputs

```css
.input {
  padding: 12px 16px;
  border: 1px solid #E2E8F0;
  border-radius: 8px;
  font-size: 16px;
  transition: border-color 200ms ease;
}

.input:focus {
  border-color: #0891B2;
  outline: none;
  box-shadow: 0 0 0 3px #0891B220;
}
```

### Modals

```css
.modal-overlay {
  background: rgba(0, 0, 0, 0.5);
  backdrop-filter: blur(4px);
}

.modal {
  background: white;
  border-radius: 16px;
  padding: 32px;
  box-shadow: var(--shadow-xl);
  max-width: 500px;
  width: 90%;
}
```

---

## Style Guidelines

**Style:** Minimalism & Swiss Style

**Keywords:** Clean, simple, spacious, functional, white space, high contrast, geometric, sans-serif, grid-based, essential

**Best For:** Enterprise apps, dashboards, documentation sites, SaaS platforms, professional tools

**Key Effects:** Subtle hover (200-250ms), smooth transitions, sharp shadows if any, clear type hierarchy, fast loading

### Page Pattern

**Pattern Name:** Hero-Centric Design

- **Conversion Strategy:** One primary CTA. Let the hero dominate the initial viewport without hiding the next content cue. Use a static hero and non-pulsing CTA when reduced motion is requested; provide video controls. Pause hero media offscreen/hidden and keep the final hero message and CTA static under reduced motion.
- **CTA Placement:** Hero dominant (center/bottom) + Sticky nav CTA
- **Section Order:** Full-bleed Hero (headline + visual) > Single value prop strip > Key benefit or proof > Primary CTA

---

## Motion

**Scroll Reveal** (Subtle) — Trigger: scroll (viewport enter) | Duration: 300-400ms | Easing: `power1.out`

```js
gsap.from(el, { opacity: 0, y: 12, duration: 0.35, ease: 'power1.out', scrollTrigger: { trigger: el, start: 'top 90%', toggleActions: 'play none none reverse' } });
```

**Framework notes:** Requires the ScrollTrigger plugin registered once via gsap.registerPlugin(ScrollTrigger); Use matchMedia('(prefers-reduced-motion: reduce)') to skip non-essential motion and render the final state immediately

- ✅ Keep the y offset small (8-16px) so it reads as a fade, not a slide
- ❌ Don't reveal below-the-fold content needed for SEO/crawlers as invisible-by-default without a no-JS fallback
- ⚡ toggleActions 'play none none reverse' avoids re-triggering on every scroll direction change

---

## Anti-Patterns (Do NOT Use)

- ❌ Poor map UX
- ❌ Hidden costs

### Additional Forbidden Patterns

- ❌ **Emojis as icons** — Use SVG icons (Heroicons, Lucide, Simple Icons)
- ❌ **Missing cursor:pointer** — All clickable elements must have cursor:pointer
- ❌ **Layout-shifting hovers** — Avoid scale transforms that shift layout
- ❌ **Low contrast text** — Maintain 4.5:1 minimum contrast ratio
- ❌ **Instant state changes** — Always use transitions (150-300ms)
- ❌ **Invisible focus states** — Focus states must be visible for a11y

---

## Pre-Delivery Checklist

Before delivering any UI code, verify:

- [ ] No emojis used as icons (use SVG instead)
- [ ] All icons from consistent icon set (Heroicons/Lucide)
- [ ] `cursor-pointer` on all clickable elements
- [ ] Hover states with smooth transitions (150-300ms)
- [ ] Light mode: text contrast 4.5:1 minimum
- [ ] Focus states visible for keyboard navigation
- [ ] `prefers-reduced-motion` respected
- [ ] Responsive: 375px, 768px, 1024px, 1440px
- [ ] No content hidden behind fixed navbars
- [ ] No horizontal scroll on mobile

---

## ChargeSpot Adjustments (verified — these OVERRIDE the generated values above)

The generated palette was kept as the creative direction (electric cyan + eco green,
Minimalism & Swiss Style, Inter) but adjusted where it failed WCAG AA or the brief:

| Issue in generated output | Fix |
|---|---|
| CTA `#16A34A` with white text = 3.3:1 (fails AA) | CTA `#15803D` with white = 5.02:1 |
| Primary `#0891B2` paired with black text (off-brand, weak hierarchy) | Primary `#0E7490` + white = 5.36:1; `#0891B2` kept as focus **ring** (3.5:1 non-text) |
| Cyan-tinted background `#ECFEFF` / border `#A5F3FC` (brief asks neutral base) | Neutral slate base `#F8FAFC`, border `#E2E8F0`; cyan kept for `secondary` surfaces |
| Card spec used background `#ECFEFF` + `cursor:pointer` on every card | Cards are `--card` white; pointer/hover lift only on interactive cards |
| `translateY` hover on buttons | Removed — color/shadow transitions only (no layout-shift hovers) |
| No dark mode values | Dark palette designed alongside light, verified separately |
| No status colors | Status scale below, each with icon + text (never color alone) |

**Source of truth for code:** `packages/ui/src/tokens.css` (HSL channels, shadcn/ui-compatible) and
`packages/ui/tailwind-preset.js`. Components must use semantic tokens (`bg-primary`, `text-muted-foreground`,
`bg-status-available-bg`…) — never raw hex.

### Final palette

| Token | Light | Dark | Contrast (verified) |
|---|---|---|---|
| background / foreground | `#F8FAFC` / `#0F172A` | `#0B1220` / `#E2E8F0` | 17.1 / 15.2 |
| card / card-foreground | `#FFFFFF` / `#0F172A` | `#111A2B` / `#E2E8F0` | 17.9 / 14.1 |
| muted / muted-foreground | `#F1F5F9` / `#475569` | `#1E293B` / `#94A3B8` | 6.9 / 5.7 |
| primary / on-primary (brand, links, active nav) | `#0E7490` / `#FFFFFF` | `#22D3EE` / `#042F3A` | 5.4 / 7.9 |
| cta / on-cta (one primary CTA per screen) | `#15803D` / `#FFFFFF` | `#4ADE80` / `#052E16` | 5.0 / 8.6 |
| secondary (tinted surfaces) | `#ECFEFF` / `#164E63` | `#123040` / `#CFFAFE` | — |
| destructive | `#B91C1C` / `#FFFFFF` | `#F87171` / `#1F0505` | 6.5 / 7.0 |
| border / input outline / ring | `#E2E8F0` / `#64748B` / `#0891B2` | `#1F2A3D` / `#64748B` / `#22D3EE` | input ≥3:1, ring ≥3:1 |

### Charger status scale (icon + label + color, never color alone)

| Status | Lucide icon | Light fg / bg | Dark fg / bg |
|---|---|---|---|
| Available | `CircleCheck` | `#15803D` / `#DCFCE7` (4.6) | `#4ADE80` / `#0F2A1C` (8.8) |
| Reserved | `CalendarClock` | `#B45309` / `#FEF3C7` (4.5) | `#FBBF24` / `#2D2107` (9.4) |
| Charging | `BatteryCharging` | `#1D4ED8` / `#DBEAFE` (5.5) | `#60A5FA` / `#0F1F3D` (6.4) |
| Maintenance | `Wrench` | `#475569` / `#E2E8F0` (6.2) | `#CBD5E1` / `#1E293B` (9.9) |
| Offline | `PlugZap`/`Unplug` | `#B91C1C` / `#FEE2E2` (5.3) | `#F87171` / `#2D0F12` (6.4) |

Map markers use the same hues as filled pins with a white 2px outline and a glyph inside, so status is
readable without color.

### Typography

- **Inter Variable** (self-hosted via `@fontsource-variable/inter`, `font-display: swap`) for headings and body.
- **JetBrains Mono** for PINs, booking codes, plate numbers.
- `tabular-nums` on all numeric data (kWh, %, countdowns, KPIs).
- Scale (rem): 0.75 / 0.875 / **1 (body, min on mobile)** / 1.125 / 1.25 / 1.5 / 1.875 / 2.25 / 3.
- Line-height 1.5 body, 1.2 headings; weights 400 body, 500 labels, 600–700 headings; heading tracking −0.02em.

### Radius, elevation, motion, layers

- Radius: `--radius: 0.75rem` (cards/dialogs), `calc(var(--radius) - 4px)` inputs/buttons, full for pills/badges.
- Shadows: use the `--shadow-sm/md/lg/xl` scale above only; dark mode relies on borders + surface steps, not shadows.
- Motion tokens: `--duration-fast: 150ms` (hover/press), `--duration-base: 200ms` (state), `--duration-slow: 300ms`
  (enter); exits ~70% of enter; easing `cubic-bezier(0.2, 0, 0, 1)`. All motion disabled under `prefers-reduced-motion`.
- z-index: base 0 · sticky 10 · map-controls 20 · header 40 · overlay 50 · modal 60 · toast 100.
- Breakpoints: 375 (design base) · `sm` 640 · `md` 768 · `lg` 1024 · `xl` 1280 · `2xl` 1440. Container max `max-w-7xl`.

### Product-specific UX rules (from skill anti-patterns: "Poor map UX", "Hidden costs")

- Map: visible zoom/locate controls ≥44px, list view toggle as an equal alternative to the map (keyboard/screen
  reader users), clustering, never hijack page scroll, legend for marker colors.
- Never hide estimates: show estimated kWh and duration before confirm; label cost info as "estimate".
- Booking stepper: step indicator, back on every step, hold countdown visible while a slot is pending.
