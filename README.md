# ChargeSpot — EV Charging Reservation System

Find compatible EV chargers on a map, check live availability and reserve a charging slot.
Monorepo: Go + PostgreSQL/PostGIS API, a React website + client app, and a React admin panel
sharing one design system.

> Status: **Phase 7 complete**: public website, the client app (car-aware map search, My Vehicles, favorites, reviews, booking with hold → confirm), **check-in** (app, PIN at the charger, QR), **simulated live charging** over WebSockets, background jobs (no-shows, reminders, expired holds), and the **admin panel** (dashboard, live sessions, bookings, stations & chargers, maintenance, users, vehicle catalog, moderation, booking rules, audit log). Phase 8 (tests and final review) is next. See [Build phases](#build-phases).

## Repository layout

```
.
├── backend/              Go API (Gin, pgx, sqlc, golang-migrate)
│   ├── cmd/api/          API entrypoint
│   ├── cmd/seed/         demo data loader
│   ├── internal/         auth, user, vehicle, station, charger, reservation (booking,
│   │                     check-in, simulated charging), notification, review, report,
│   │                     admin, middleware, config, jobs, ws (WebSocket hub)
│   ├── db/{migrations,queries,seed}/
│   ├── api/openapi.yaml  OpenAPI 3 spec (grows each phase)
│   └── Makefile, sqlc.yaml, .env.example
├── web/                  Public website (/) + client app (/app) — Vite, React 18, TS
├── admin/                Admin panel — Vite, React 18, TS
├── packages/ui/          Shared tokens.css, Tailwind preset, shared components
├── voice-service/        Go voice service for the Asterisk server: phone-verification calls over AMI or ARI
│                         (+ Asterisk dialplan, systemd unit) — see voice-service/README.md
├── tools/jmeter/         JMeter plan to bulk-import stations, chargers and clients from CSV
├── deploy/               Release build + Rocky Linux (AWS EC2) installer — see deploy/README.md
└── design-system/chargespot/  MASTER.md + page overrides (ui-ux-pro-max)
```

## Prerequisites

Everything runs directly on your PC; no Docker.

| Tool | Version | Used for | Install (Windows) |
|---|---|---|---|
| Node.js | 20+ (tested 24) | web, admin | `winget install OpenJS.NodeJS.LTS` |
| Go | 1.25+ | API | `winget install GoLang.Go` |
| PostgreSQL | 16 | database | [EDB installer](https://www.postgresql.org/download/windows/) — remember the `postgres` password, keep port 5432 |
| PostGIS | 3.4+ for PG 16 | geo search | At the end of the PostgreSQL installer, launch **Stack Builder** → *Spatial Extensions* → **PostGIS 3.x Bundle for PostgreSQL 16** |
| golang-migrate | v4 | migrations | `go install -tags "postgres" github.com/golang-migrate/migrate/v4/cmd/migrate@latest` |
| sqlc | 1.27+ | only if you change SQL queries | `go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest` |

After installing, open a **new** PowerShell window so the new tools are on `PATH`.

## How to run

### First time only

```powershell
# 1. From the repo root: install frontend dependencies
npm install

# 2. Create the database, apply migrations and load demo data
cd backend
Copy-Item .env.example .env      # skip if backend\.env already exists; set the two JWT_* secrets to long random strings
.\scripts\setup-db.ps1           # asks for the postgres password you chose when installing PostgreSQL
```

If PowerShell refuses to run the script, allow local scripts once for your user:
`Set-ExecutionPolicy -Scope CurrentUser RemoteSigned`.

`setup-db.ps1` is safe to re-run. It creates the `chargespot` user and database (password `chargespot`, matching
`DATABASE_URL` in `.env`), enables PostGIS, `btree_gist` and `citext`, applies the migrations and loads the demo data.

### Every time (three terminals, from the repo root)

```powershell
npm run dev:api     # API   → http://localhost:4000/healthz
npm run dev:web     # site + client app → http://localhost:5173
npm run dev:admin   # admin → http://localhost:5174
```

PostgreSQL runs as a Windows service and starts with the PC. The API reads `backend\.env` itself; values already
set in your environment take priority. Both Vite dev servers proxy `/api` and `/ws` to `localhost:4000`.

Sign in at http://localhost:5173/login with a [demo account](#demo-accounts).

### Tests and other tasks (from `backend/`)

```powershell
go test ./...                                                   # unit + integration tests (use DATABASE_URL from .env; they take turns on the database)
go vet ./...
migrate -path db/migrations -database "postgres://chargespot:chargespot@localhost:5432/chargespot?sslmode=disable" up
go run ./cmd/seed                                               # re-load demo data (idempotent)
sqlc generate                                                   # after editing db/queries/*.sql (needs DATABASE_URL set)
```

With GNU make (Git Bash), the same tasks are `make db-setup migrate-up seed run-api test`.

### Troubleshooting

- **`password authentication failed for user "postgres"`**: use the password from the PostgreSQL installer.
- **`extension "postgis" is not available`**: PostGIS isn't installed. Run Stack Builder from the Start menu and add it.
- **`psql not found`**: the script also looks in `C:\Program Files\PostgreSQL\*in`; otherwise add that folder to `PATH`.
- **Port 5432 or 4000 in use**: stop the other program, or change `DATABASE_URL` / `PORT` in `backend\.env`.
- **Start from scratch**: `psql -U postgres -h localhost -c "DROP DATABASE chargespot"`, then run `setup-db.ps1` again.

## Design system

Generated with the **ui-ux-pro-max** skill and saved in
[`design-system/chargespot/MASTER.md`](design-system/chargespot/MASTER.md). Page overrides are in `design-system/chargespot/pages/`
(`admin-dashboard`, `find-and-book`, `booking-flow`).

- Style: Minimalism & Swiss Style; hero-centric landing pattern
- Brand: electric teal `#0E7490` · CTA eco green `#15803D` · neutral slate base · full dark palette
- Charger status: Available / Reserved / Charging / Maintenance / Offline, always icon + label + color
- Type: Inter Variable (UI), JetBrains Mono (PINs, codes), tabular numbers for data
- Every text/background pair checked against WCAG AA in both themes

Code source of truth: `packages/ui/src/tokens.css` + `packages/ui/tailwind-preset.js`. Both apps use the preset
via `presets: [preset]`. The page at `/design-system` in either app is a live style guide.

## Environment variables (backend/.env)

| Variable | Default | Notes |
|---|---|---|
| `APP_ENV` | development | |
| `PORT` | 4000 | |
| `DATABASE_URL` | — | local PostgreSQL; the role and database are created by `scripts/setup-db.ps1` |
| `JWT_ACCESS_SECRET` / `JWT_REFRESH_SECRET` | — | ≥32 random chars |
| `ACCESS_TOKEN_TTL` / `REFRESH_TOKEN_TTL` | 15m / 720h | |
| `CORS_ORIGINS` | localhost:5173,5174 | |
| `DISPLAY_TIMEZONE` | Asia/Colombo | storage is always UTC |
| `WEB_BASE_URL` / `ADMIN_BASE_URL` | localhost:5173 / 5174 | links in emails |
| `AUTH_RATE_PER_MINUTE` / `AUTH_RATE_BURST` | 10 / 5 | per IP, per auth endpoint |
| `SMTP_HOST` / `SMTP_PORT` / `SMTP_FROM` | localhost / 1025 | dev mail catcher (e.g. Mailpit); if none is running, emails are logged as not sent |
| `HOST` | (all interfaces) | listen address; `127.0.0.1` behind nginx |
| `TRUSTED_PROXIES` | (none) | proxies whose `X-Forwarded-For` gives the client IP, e.g. `127.0.0.1,::1` behind nginx. Without it, rate limits see the proxy's IP |
| `COOKIE_SECURE` | true outside `development` | HTTPS-only refresh cookie; `false` only for plain-HTTP testing |
| `SMTP_USERNAME` / `SMTP_PASSWORD` | (none) | SMTP login, e.g. Amazon SES on port 587 (STARTTLS) |
| `VOICE_CALLER` | fake | who places phone-verification calls. `fake` makes no call: it logs it (with the code in development) and simulates ringing → answered → completed. `http` sends it to the voice service (Asterisk) |
| `VOICE_SERVICE_URL` | (none) | voice service base URL, e.g. `http://203.0.113.10:8080`. Required with `VOICE_CALLER=http` |
| `VOICE_SERVICE_SECRET` | (none) | ≥32 chars. Sent to the voice service in `X-Voice-Secret`. Required with `VOICE_CALLER=http`; must differ from `VOICE_EVENTS_SECRET` |
| `VOICE_EVENTS_SECRET` | (none) | ≥32 chars. Shared secret the voice service sends in `X-Voice-Secret` to `POST /internal/voice/events`. Required with `VOICE_CALLER=http`; empty = endpoint off |
| `CHARGING_SIM_SPEED` | 1 | 1–600. Speeds up simulated charging for demos (10 = ten times real time). Sessions still end by the booking end time |

## Demo accounts

Created by `make seed` — **local demo only**.

| Role | Email | Phone | Password | Notes |
|---|---|---|---|---|
| Admin | admin@chargespot.local | 0770000001 | `Admin@12345` | sign in to the admin app (`scope=admin`) |
| Client | nimal@example.com | 0770000002 | `Demo@12345` | default car: BYD Atto 3 Extended Range |
| Client | ayesha@example.com | 0770000003 | `Demo@12345` | default car: Nissan Leaf 40 kWh |

Users can sign in with email or phone (local `077…` or `+94…` formats). Demo accounts are already phone-verified.

## Auth model

- Access token: HS256 JWT, 15 min, sent as `Authorization: Bearer`. Claims carry `role` and `scope` (`web`/`admin`).
- Refresh token: opaque 256-bit random value, stored only as an HMAC-SHA256 hash, 30 days, delivered as an
  HttpOnly `SameSite=Strict` cookie scoped to `/api/v1/auth` (`cs_rt` web, `cs_admin_rt` admin).
- Rotation on every refresh; presenting an already-used token revokes the whole token family.
- `/admin/*` requires `role=admin` **and** a session started from the admin app.
- Password reset and password change revoke all sessions. Login/register/reset are rate-limited per IP.
- Every login, failed login, reset and admin settings change is written to `audit_logs`.

## Phone verification (voice call OTP)

New client accounts must verify their mobile number before using the app.

1. Sign-up requires a Sri Lankan mobile (`07X XXX XXXX`, stored as `+947…`). The user lands on `/app/verify-phone`.
2. **Call me now** (`POST /auth/phone/call`) creates a 4-digit code and asks the caller to deliver it. The IVR reads
   the code (press 1 to repeat). Call progress (`queued → ringing → answered → completed`, or `no_answer` / `busy` /
   `failed`) reaches the page over the WebSocket (`phone.call`), with polling as a fallback.
3. The user types the code (`POST /auth/phone/verify`); `users.phone_verified_at` is set and the app opens.

Rules: the code is stored only as an HMAC bound to the account and number; it expires after 5 minutes and locks after
3 wrong attempts; a new call replaces the previous code; one call per 60 s and at most 3 calls an hour per account and
per number. Until verified, client requests to app endpoints get `403 phone_not_verified` (admins are exempt);
`/me` and `/auth/phone/*` stay open. Changing the number in the profile clears the verification. Accounts that existed
before migration 000010 were marked verified.

Who places the call (`VOICE_CALLER`):

- `fake` (development): no call is made; the code is printed in the API log (`fake voice call`) and the call
  progress is simulated.
- `http`: the API sends `{verification_id, phone, code}` to the **voice service**
  ([voice-service/](voice-service/README.md)), a Go program on the Asterisk server. It queues the call (2 at once, the
  Telnyx channel limit) and runs it through Asterisk 22 in one of two modes (`CALL_CONTROL`):
  - `ami`: AMI `Originate` (the code as the `OTP` channel variable, `ChannelId` = verification id); the dialplan
    reads the code from recorded prompts, and AMI events (`Newstate`, `Hangup` with its Q.850 cause,
    `OriginateResponse`) become the statuses above.
  - `ari`: ARI originates the call into a Stasis app and the service runs the IVR itself over REST + WebSocket.
    It plays the prompts, reads key presses ("press any key", "press 1 to repeat") and maps `ChannelStateChange` /
    `ChannelDestroyed` to the statuses. The code never reaches Asterisk as a variable.

  The statuses are posted to `POST /internal/voice/events`. Asterisk dials out over a Telnyx SIP trunk (PJSIP,
  G.711 A-law).

```
browser ─▶ ChargeSpot API ──POST /calls──▶ voice service ──AMI/ARI──▶ Asterisk ──SIP/RTP──▶ Telnyx ──▶ mobile
   ▲            │  ▲                              │
   └─WebSocket──┘  └──POST /internal/voice/events─┘
```

## Database

Migrations in `backend/db/migrations` (golang-migrate, each with a down file). Key guarantees:

- `reservations_no_overlap`: `EXCLUDE USING gist (charger_id WITH =, tstzrange(start_time, end_time, '[)') WITH &&)
  WHERE status IN ('pending','confirmed','checked_in')` — back-to-back slots are allowed, overlaps are impossible.
- `stations.location geography(Point,4326)` with a GiST index for `ST_DWithin` / `ST_Distance` searches.
- All timestamps are `timestamptz` and the API connection runs in UTC.
- Vehicle specs in `db/seed/catalog.sql` are **SAMPLE DATA** — verify before real use.
- SQL helpers (migration 000007): `station_is_open(opening_hours, at, 'Asia/Colombo')` and
  `charger_live_status(charger_id, admin_status, at)` → available / reserved / charging / maintenance / offline.

## API overview

Base `http://localhost:4000/api/v1`; full contract in `backend/api/openapi.yaml`.

| Area | Endpoints |
| --- | --- |
| Auth | `POST /auth/{register,login,refresh,logout,forgot-password,reset-password}` |
| Profile | `GET/PATCH /me`, `PUT /me/password` |
| Vehicle catalog (public) | `GET /vehicles/catalog/brands`, `…/brands/:id/models`, `…/models/:id/variants`, `…/variants/:id` |
| My vehicles | `GET/POST /me/vehicles`, `GET/PATCH/DELETE /me/vehicles/:id`, `POST /me/vehicles/:id/default`, `GET/POST /me/vehicle-requests` |
| Stations (public, token optional) | `GET /stations`, `/stations/cities`, `/stations/:id`, `/stations/:id/chargers`, `/chargers/:id`, `/connector-types` |
| Favorites | `GET /me/favorites`, `PUT/DELETE /me/favorites/:station_id` |
| Reviews | `GET /stations/:id/reviews` (public, token optional), `GET/PUT/DELETE /me/reviews/:station_id` (one review per user per station) |
| Public site | `POST /contact` (rate-limited, honeypot), `GET /stats` |
| Bookings | `GET /booking-rules`, `GET /chargers/:id/availability?date=&duration_minutes=` (public); `POST /me/reservations/quote`, `POST /me/reservations` (hold), `POST /me/reservations/:id/confirm`, `POST /me/reservations/:id/cancel`, `DELETE /me/reservations/:id` (release hold), `GET /me/reservations?scope=upcoming|past`, `GET /me/reservations/:id` |
| Notifications | `GET /me/notifications`, `GET /me/notifications/unread-count`, `POST /me/notifications/:id/read`, `POST /me/notifications/read-all` |
| Check-in & charging | `POST /me/reservations/:id/check-in`, `POST /me/reservations/:id/stop`; booking detail includes the live `session` |
| Charger screen (kiosk, rate-limited, no sign-in) | `POST /kiosk/chargers/:id/check-in` `{pin}`, `POST /kiosk/check-in` `{token, charger_id?}` (QR) |
| Problem reports | `GET/POST /me/reports` (10 per day) |
| Live updates | `GET /ws` WebSocket; first message `{"type":"auth","token":"<access token>"}` (optional for public status). Events: `charger.status`, `reservation.updated`, `session.progress`, `notification.new`, `admin.activity` |
| Admin (`role=admin`, admin session) | `GET /admin/me`, `GET /admin/dashboard`; stations `GET/POST /admin/stations`, `GET/PUT/DELETE /admin/stations/:id`, `POST /admin/stations/:id/chargers`, `PUT/DELETE /admin/chargers/:id`, `GET/POST /admin/chargers/:id/maintenance`, `DELETE /admin/maintenance/:id`; bookings `GET /admin/reservations` (+ `/export.csv`), `GET /admin/reservations/:id`, `POST …/:id/{cancel,check-in,stop}`, `GET /admin/sessions/active`; users `GET /admin/users`, `GET/PATCH/DELETE /admin/users/:id`; catalog `GET/POST /admin/catalog/variants`, `PUT /admin/catalog/variants/:id`, `GET /admin/vehicle-requests`, `POST /admin/vehicle-requests/:id/resolve`; moderation `GET /admin/{reviews,reports,messages}`, `PATCH /admin/{reviews,reports,messages}/:id`; `GET /admin/audit`; `GET/PUT /admin/settings/booking-rules`. Every change is written to the audit log |

Station search: `lat`, `lng`, `radius_km` (default 25), `q`, `city`, `connector`, `current`, `min_power_kw`,
`open_now`, `available`, plus `vehicle_id` (signed in) or `variant_id` to show only compatible stations.
Charger-level filters must all be met by the **same** charger. Compatibility = a shared connector;
effective power = min(charger kW, the car's AC or DC limit).

## Web app (web/)

Open http://localhost:5173 with the API running (`make run-api`). Vite proxies `/api` and `/ws` to `:4000`,
so the HttpOnly refresh cookie stays same-origin.

| Route | Page |
| --- | --- |
| `/` | Home: hero, live map preview, network stats, how it works, features, connectors, FAQ |
| `/stations` | Find stations: map + list, place search, “Near me”, filters (city, connector, AC/DC, power, open now, free now, distance); filters live in the URL |
| `/stations/:id` | Station page: live charger status (refreshes every 30 s), hours in Sri Lanka time, amenities, OSM directions, “Sign in to book” |
| `/about`, `/faq`, `/contact`, `/terms`, `/privacy` | Content pages; the contact form is stored in `contact_messages` |
| `/login`, `/register`, `/forgot-password`, `/reset-password` | Auth (email or phone sign-in); `?next=` returns you where you were heading |
| `/app` | Dashboard: greeting, next booking with its PIN, your car's specs, nearby stations that are free and fit your car |
| `/app/find` | Find & Book: the station map with your car selected; results show only chargers that fit it (switch off to see all), connector choices limited to your car's plugs |
| `/app/stations/:id` | Station detail: per-charger “Fits your car · N kW” or the reason it doesn't, favorite toggle, write/edit/delete your review |
| `/app/vehicles`, `/app/vehicles/new` | My vehicles: Brand → Model → Variant picker with auto-filled specs, nickname/plate, set default, edit, remove; “Can't find my car?” requests with their status |
| `/app/favorites` | Saved stations |
| `/app/book/:chargerId` | Book: pick car, plug and battery now → target; see energy, power and time needed; choose length (suggested from the estimate) and a start time on a day picker; Continue holds the slot |
| `/app/bookings` | My bookings: Upcoming / Past tabs, missed-booking strike notice |
| `/app/bookings/:id` | Booking: confirm a hold (countdown), check-in (button, PIN, QR code), live charging progress and Stop, summary, report a problem, directions, add to calendar (.ics), cancel (warns when it would count as a strike) |
| `/app/notifications` | Booking confirmations, reminders and cancellations; bell with unread count in the app header |
| `/app/profile` | Name, phone, notification preferences, theme, password change (signs you out everywhere), sign out |
| `/charger/:chargerId` | Charger screen (kiosk): enter the booking PIN or paste a QR link to start charging; no sign-in |
| `/check-in?t=` | Where the booking QR code points: checks in from a phone |
| `/design-system` | Token and component preview |

Notes:

- **Maps**: Leaflet + OpenStreetMap tiles with marker clustering. Pins show the number of free chargers, so
  status never relies on color alone. Dark mode inverts only the tile layer.
- **Place search** uses OpenStreetMap Nominatim, following its usage policy: 600 ms debounce, at most
  1 request per second (queued), results cached in memory and `sessionStorage`, Sri Lanka only, at least
  3 characters. Browsers can't set `User-Agent`, so the page's `Referer` identifies the app. Don't point a
  production deployment at the public Nominatim server without reviewing the policy.
- **Sessions**: the access token is kept in memory only. On load the app refreshes from the cookie.
  Refreshes are single-flight and serialized across tabs (Web Locks), because reusing a rotated refresh
  token revokes the whole session.
- Every route except Home is code-split; the map loads only on pages that show one.
- **Active car**: the app remembers which of your cars you're browsing with (`localStorage`), falling back to
  your default car. Station results, compatibility and charging power all follow it.
- **Reviews** show the author as first name and last initial. Editing a review keeps its moderation status.

## How booking works

All limits come from the `booking_rules` row (admins edit it at `PUT /admin/settings/booking-rules`); defaults in brackets.

- **Two steps**: *Continue* creates a `pending` hold that blocks the slot for `hold_minutes` [5]. *Confirm* makes it
  `confirmed` and reveals the 6-digit check-in PIN. Expired holds are deleted by the next booking on that charger
  and by a background sweep every 30 s.
- **Times**: starts sit on `slot_minutes` [15] marks in Sri Lanka time. Length is a whole number of slots between
  `min_booking_minutes` and `max_booking_minutes` [15–240], up to `max_advance_days` [14] ahead. The whole booking
  must fit inside opening hours (a 24-hour station allows bookings across midnight).
- **No double booking**: bookings on one charger are serialized with a row lock and must keep `buffer_minutes` [5]
  clear of other bookings and maintenance blocks. The `reservations_no_overlap` exclusion constraint is the backstop.
- **Per driver**: no two of your own bookings may overlap (one car, one place), and at most 3 upcoming bookings.
- **Estimate**: energy = usable battery × (target − start) %; time at min(charger kW, car's AC/DC limit) with 90% AC /
  92% DC efficiency, DC at half speed above 80%. The suggested length rounds that up to whole slots.
- **Cancelling** is free until `cancel_cutoff_minutes` [30] before the start. Later, it counts as a missed-booking
  strike. At `max_strikes` [3] booking pauses for `block_days` [7] and the count resets. A confirmed booking nobody
  checks in to becomes a `no_show` (also a strike) once its check-in window closes.
- **Notifications**: booking confirmed, cancelled, and a reminder 60 minutes before the start, stored in-app and/or
  emailed according to each user's notification settings. Without a mail catcher running, emails are logged as not sent.

## How check-in & charging work

- **Check-in window**: from 10 minutes before the start until `grace_minutes` [15] after it (never past the end).
  Ways in: the app's *Start charging* button, the 6-digit PIN on the charger screen (`/charger/:id`), or scanning
  the booking's QR code. Admins can also check a driver in. A warning goes out 5 minutes before the window closes.
- **Charging is simulated**: a session starts at the booking's battery level and rises at the effective power
  (same model as the estimate). It ends at the target level, at the booking end, or when the driver or an admin
  stops it; the booking becomes `completed` and the driver is notified. `CHARGING_SIM_SPEED` makes it faster for demos.
- **Live updates**: the web and admin apps hold one WebSocket each (`/ws`, proxied by Vite). Charger status,
  booking changes, session progress and notifications arrive instantly; the apps reconnect with backoff and fall
  back to normal refetching.
- **Background jobs** (in the API process): session ticks every 5 s; every 30 s expired holds, reminders, check-in
  warnings and no-shows; hourly cleanup of expired refresh tokens.

## Admin panel (admin/)

Open http://localhost:5174 and sign in with the admin demo account. Driver accounts are refused here.

| Route | Page |
| --- | --- |
| `/` | Dashboard: chargers by status, today's bookings, energy, 14-day bookings and busiest hours charts, top stations, items needing attention |
| `/sessions` | Live charging sessions with progress; stop a session |
| `/bookings` | All bookings with filters in the URL, CSV export, detail sheet: cancel (reason required, driver notified), check in, stop |
| `/stations`, `/stations/new`, `/stations/:id` | Stations: details, map position, opening hours, amenities; chargers and plugs; maintenance blocks (warns about bookings they would cancel) |
| `/users`, `/users/:id` | Drivers and staff: cars, stats, recent bookings; block / unblock (signs them out and cancels upcoming bookings), clear strikes, delete (removed for good, or anonymised when they have bookings); "Phone not verified" flag and filter, and the user's verification calls |
| `/phone-verifications` | Phone verification: verified / not-verified drivers, 7-day call results (answered, not reached, verified), every verification call with its call status, hangup cause, result and wrong tries; updates live |
| `/catalog` | Vehicle catalog: add/edit variants and plugs, hide from the picker; “Can't find my car?” requests (approve with a variant, or reject) |
| `/reviews`, `/reports`, `/messages` | Moderation: hide reviews, work through problem reports (optionally notifying the driver), contact-form inbox |
| `/settings` | Booking rules |
| `/audit` | Audit log, filterable by area, action and person |

## Build phases

- [x] 0 — Design system, monorepo scaffold, shared Tailwind preset
- [x] 1 — Migrations, seed, sqlc, auth
- [x] 2 — Vehicle catalog, My Vehicles, stations/chargers + PostGIS search
- [x] 3 — Public website
- [x] 4 — Client app: map, station detail, vehicles
- [x] 5 — Reservation engine, booking flow, My Bookings, notifications
- [x] 6 — Check-in, simulated charging, WebSockets, cron jobs
- [x] 7 — Admin panel
- [ ] 8 — Tests, accessibility/responsive review, final README

## Deployment

`deploy/` builds a release on Windows (`deploy\build-release.ps1`) and installs it on a Rocky Linux 8/9 server
(`install.sh`), with nginx, PostgreSQL 16 + PostGIS, Let's Encrypt HTTPS, systemd and daily backups. The admin
panel is served at `/admin/` on the same host. Step-by-step AWS guide: [deploy/README.md](deploy/README.md).

Seed tool options: `seed` (local demo), `seed -catalog-only [-sample-stations]` (production: plug types and
vehicle catalog, no demo users), `ADMIN_PASSWORD=... seed -admin-email you@example.com -admin-name "Name"`
(create an admin or reset one's password).

## Out of scope

Payments/billing, deployment/CI, real charger hardware (OCPP). Charging sessions are simulated.
