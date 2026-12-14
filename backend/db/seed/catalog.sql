-- ChargeSpot seed: connector types, vehicle catalog, stations and chargers.
-- Idempotent: safe to run repeatedly (ON CONFLICT DO NOTHING / natural keys).
--
-- !!! SAMPLE DATA !!!
-- Vehicle specifications below are approximate public figures collected for demo purposes.
-- Battery, charging power and range vary by market, model year and trim. VERIFY against the
-- manufacturer / local distributor before relying on them. Station names are fictional;
-- coordinates are approximate locations in each town.

-- ---------------------------------------------------------------------------
-- Connector types
-- ---------------------------------------------------------------------------
INSERT INTO connector_types (code, name, current_type) VALUES
  ('TYPE2',   'Type 2 (Mennekes)', 'AC'),
  ('CCS2',    'CCS Combo 2',       'DC'),
  ('CHADEMO', 'CHAdeMO',           'DC'),
  ('GBT',     'GB/T DC',           'DC')
ON CONFLICT (code) DO NOTHING;

-- ---------------------------------------------------------------------------
-- Vehicle catalog (SAMPLE DATA — verify specs)
-- columns: brand, model, body, variant, year_from, year_to, capacity_kwh, usable_kwh,
--          max_ac_kw, max_dc_kw, range_km (WLTP where available), connectors
-- ---------------------------------------------------------------------------
CREATE TEMP TABLE seed_variants (
  brand text, model text, body text, variant text, year_from int, year_to int,
  cap double precision, usable double precision, ac double precision, dc double precision,
  range_km int, conns text[]
) ON COMMIT DROP;

INSERT INTO seed_variants VALUES
  ('BYD',     'Atto 3',           'suv',       'Standard Range 49.9 kWh',  2022, NULL, 49.92, 49.92,  7.0,  70, 345, '{TYPE2,CCS2}'),
  ('BYD',     'Atto 3',           'suv',       'Extended Range 60.5 kWh',  2022, NULL, 60.48, 60.48,  7.0,  88, 420, '{TYPE2,CCS2}'),
  ('BYD',     'Dolphin',          'hatchback', 'Standard 44.9 kWh',        2023, NULL, 44.90, 44.90,  7.0,  60, 340, '{TYPE2,CCS2}'),
  ('BYD',     'Dolphin',          'hatchback', 'Extended 60.5 kWh',        2023, NULL, 60.48, 60.48, 11.0,  88, 427, '{TYPE2,CCS2}'),
  ('BYD',     'Seal',             'sedan',     'Dynamic RWD 61.4 kWh',     2023, NULL, 61.40, 61.40, 11.0, 110, 460, '{TYPE2,CCS2}'),
  ('BYD',     'Seal',             'sedan',     'Premium RWD 82.5 kWh',     2023, NULL, 82.56, 82.56, 11.0, 150, 570, '{TYPE2,CCS2}'),
  ('BYD',     'Seal',             'sedan',     'Performance AWD 82.5 kWh', 2023, NULL, 82.56, 82.56, 11.0, 150, 520, '{TYPE2,CCS2}'),
  -- Many Leafs in Sri Lanka are Japanese imports with a Type 1 AC inlet; modelled as TYPE2 here (adapter) — verify.
  ('Nissan',  'Leaf',             'hatchback', '40 kWh',                   2018, NULL, 40.00, 39.00,  6.6,  50, 270, '{TYPE2,CHADEMO}'),
  ('Nissan',  'Leaf',             'hatchback', 'e+ 62 kWh',                2019, NULL, 62.00, 59.00,  6.6, 100, 385, '{TYPE2,CHADEMO}'),
  ('MG',      'ZS EV',            'suv',       'Standard Range 51 kWh',    2022, NULL, 51.00, 49.00,  7.0,  76, 320, '{TYPE2,CCS2}'),
  ('MG',      'ZS EV',            'suv',       'Long Range 72.6 kWh',      2022, NULL, 72.60, 68.30, 11.0,  92, 440, '{TYPE2,CCS2}'),
  ('Hyundai', 'Kona Electric',    'suv',       '39.2 kWh',                 2018, 2023, 39.20, 39.20,  7.2,  50, 305, '{TYPE2,CCS2}'),
  ('Hyundai', 'Kona Electric',    'suv',       '64 kWh',                   2018, 2023, 64.00, 64.00,  7.2,  77, 484, '{TYPE2,CCS2}'),
  ('Hyundai', 'Ioniq 5',          'crossover', 'Standard Range 58 kWh',    2021, NULL, 58.00, 58.00, 11.0, 175, 384, '{TYPE2,CCS2}'),
  ('Hyundai', 'Ioniq 5',          'crossover', 'Long Range 77.4 kWh',      2022, NULL, 77.40, 77.40, 11.0, 233, 507, '{TYPE2,CCS2}'),
  ('Kia',     'Niro EV',          'crossover', '64.8 kWh',                 2022, NULL, 64.80, 64.80, 11.0,  72, 460, '{TYPE2,CCS2}'),
  ('Tesla',   'Model 3',          'sedan',     'RWD',                      2023, NULL, 60.00, 57.50, 11.0, 170, 491, '{TYPE2,CCS2}'),
  ('Tesla',   'Model 3',          'sedan',     'Long Range AWD',           2023, NULL, 82.00, 75.00, 11.0, 250, 629, '{TYPE2,CCS2}'),
  ('Tesla',   'Model Y',          'suv',       'RWD',                      2023, NULL, 60.00, 57.50, 11.0, 170, 455, '{TYPE2,CCS2}'),
  ('Tesla',   'Model Y',          'suv',       'Long Range AWD',           2023, NULL, 78.00, 75.00, 11.0, 250, 533, '{TYPE2,CCS2}');

INSERT INTO vehicle_brands (name)
SELECT DISTINCT brand FROM seed_variants
ON CONFLICT (name) DO NOTHING;

INSERT INTO vehicle_models (brand_id, name, body_type)
SELECT DISTINCT b.id, s.model, s.body
FROM seed_variants s JOIN vehicle_brands b ON b.name = s.brand
ON CONFLICT (brand_id, name) DO NOTHING;

INSERT INTO vehicle_variants (model_id, variant_name, year_from, year_to, battery_capacity_kwh,
                              usable_battery_kwh, max_ac_power_kw, max_dc_power_kw, range_km)
SELECT m.id, s.variant, s.year_from, s.year_to, s.cap, s.usable, s.ac, s.dc, s.range_km
FROM seed_variants s
JOIN vehicle_brands b ON b.name = s.brand
JOIN vehicle_models m ON m.brand_id = b.id AND m.name = s.model
ON CONFLICT (model_id, variant_name, year_from) DO NOTHING;

INSERT INTO variant_connectors (variant_id, connector_type_id)
SELECT v.id, ct.id
FROM seed_variants s
JOIN vehicle_brands b ON b.name = s.brand
JOIN vehicle_models m ON m.brand_id = b.id AND m.name = s.model
JOIN vehicle_variants v ON v.model_id = m.id AND v.variant_name = s.variant AND v.year_from = s.year_from
JOIN connector_types ct ON ct.code = ANY (s.conns)
ON CONFLICT DO NOTHING;

-- ---------------------------------------------------------------------------
-- Stations (fictional names, approximate coordinates)
-- hours: '24h' | 'day' (06:00–22:00 daily) | 'mall' (Mon–Sat 09:00–21:00, Sun 10:00–20:00)
-- ---------------------------------------------------------------------------
CREATE TEMP TABLE seed_stations (
  name text, description text, address text, city text, lat double precision, lng double precision,
  hours text, amenities text[], phone text
) ON COMMIT DROP;

INSERT INTO seed_stations VALUES
  ('Colombo Fort Charging Hub', 'Multi-level car park charging next to the Fort business district.',
   'Lotus Road, Colombo 01', 'Colombo', 6.9344, 79.8428, '24h', '{parking,restroom,cafe,wifi}', '+94112000101'),
  ('Galle Face Seaside Chargers', 'Open-air chargers a short walk from the Galle Face promenade.',
   'Galle Road, Colombo 03', 'Colombo', 6.9228, 79.8482, 'day', '{parking,food,restroom}', '+94112000102'),
  ('Bambalapitiya Mall Charging', 'Basement-level chargers inside a shopping mall car park.',
   'Galle Road, Colombo 04', 'Colombo', 6.8893, 79.8560, 'mall', '{parking,shopping,restroom,food}', '+94112000103'),
  ('Rajagiriya Fast Charge', 'High-power DC charging on the Parliament Road corridor.',
   'Sri Jayawardenepura Mawatha, Rajagiriya', 'Colombo', 6.9088, 79.8942, '24h', '{parking,convenience_store,restroom}', '+94112000104'),
  ('Nugegoda Junction EV Point', 'Compact charging point near Nugegoda junction.',
   'High Level Road, Nugegoda', 'Colombo', 6.8724, 79.8890, 'day', '{parking,cafe}', NULL),
  ('Dehiwala Beachside Charging', 'Neighbourhood AC charging close to the coast road.',
   'Galle Road, Dehiwala', 'Colombo', 6.8517, 79.8638, 'day', '{parking}', NULL),
  ('Battaramulla Office Park Chargers', 'Workplace charging open to the public during business hours.',
   'Pannipitiya Road, Battaramulla', 'Colombo', 6.8990, 79.9185, 'mall', '{parking,wifi,restroom}', '+94112000107'),
  ('Kandy Lake View Charging', 'City-centre chargers overlooking Kandy Lake.',
   'Dalada Veediya, Kandy', 'Kandy', 7.2936, 80.6413, 'day', '{parking,restroom,food}', '+94812000108'),
  ('Peradeniya Road EV Hub', 'DC fast charging on the main road into Kandy.',
   'Peradeniya Road, Kandy', 'Kandy', 7.2800, 80.6200, '24h', '{parking,convenience_store,restroom}', '+94812000109'),
  ('Katugastota Riverside Chargers', 'Riverside AC charging on the Katugastota road.',
   'Katugastota Road, Katugastota', 'Kandy', 7.3170, 80.6215, 'day', '{parking}', NULL),
  ('Galle Fort Gate Charging', 'Charge while you explore the fort.',
   'Church Street, Galle', 'Galle', 6.0300, 80.2155, 'day', '{parking,food,wifi}', '+94912000111'),
  ('Unawatuna Beach Road Chargers', 'Beach-side charging with a cafe on site.',
   'Matara Road, Unawatuna', 'Galle', 6.0123, 80.2490, 'day', '{parking,cafe,restroom}', NULL),
  ('Galle Expressway Exit Fast Charge', 'DC fast charging just off the Southern Expressway exit.',
   'Pinnaduwa Interchange, Galle', 'Galle', 6.0660, 80.2540, '24h', '{parking,convenience_store,restroom,food}', '+94912000113'),
  ('Negombo Beach Road Charging', 'Hotel-strip charging close to the beach.',
   'Lewis Place, Negombo', 'Negombo', 7.2216, 79.8380, 'day', '{parking,food,wifi}', '+94312000114'),
  ('Negombo Town EV Point', 'Town-centre chargers near the main shopping street.',
   'Main Street, Negombo', 'Negombo', 7.2085, 79.8380, 'day', '{parking,shopping}', NULL),
  ('Katunayake Airport Road Fast Charge', 'Top up before or after your flight — 24/7 DC charging.',
   'Colombo-Negombo Road, Katunayake', 'Negombo', 7.1700, 79.8840, '24h', '{parking,restroom,cafe,convenience_store}', '+94312000116');

INSERT INTO stations (name, description, address, city, location, opening_hours, amenities, phone)
SELECT s.name, s.description, s.address, s.city,
       ST_SetSRID(ST_MakePoint(s.lng, s.lat), 4326)::geography,
       CASE s.hours
         WHEN '24h' THEN (SELECT jsonb_object_agg(d, '[{"open":"00:00","close":"24:00"}]'::jsonb)
                          FROM unnest(ARRAY['mon','tue','wed','thu','fri','sat','sun']) d)
         WHEN 'day' THEN (SELECT jsonb_object_agg(d, '[{"open":"06:00","close":"22:00"}]'::jsonb)
                          FROM unnest(ARRAY['mon','tue','wed','thu','fri','sat','sun']) d)
         ELSE (SELECT jsonb_object_agg(d, CASE WHEN d = 'sun'
                                               THEN '[{"open":"10:00","close":"20:00"}]'::jsonb
                                               ELSE '[{"open":"09:00","close":"21:00"}]'::jsonb END)
               FROM unnest(ARRAY['mon','tue','wed','thu','fri','sat','sun']) d)
       END,
       s.amenities, s.phone
FROM seed_stations s
WHERE NOT EXISTS (SELECT 1 FROM stations x WHERE x.name = s.name);

-- ---------------------------------------------------------------------------
-- Chargers (mixed AC/DC). status: available | maintenance | offline
-- ---------------------------------------------------------------------------
CREATE TEMP TABLE seed_chargers (
  station text, label text, power double precision, current text, status text, conns text[]
) ON COMMIT DROP;

INSERT INTO seed_chargers VALUES
  ('Colombo Fort Charging Hub',          'AC-1',  22,  'AC', 'available',   '{TYPE2}'),
  ('Colombo Fort Charging Hub',          'AC-2',  22,  'AC', 'available',   '{TYPE2}'),
  ('Colombo Fort Charging Hub',          'DC-1',  60,  'DC', 'available',   '{CCS2,CHADEMO}'),
  ('Colombo Fort Charging Hub',          'DC-2',  120, 'DC', 'available',   '{CCS2}'),
  ('Galle Face Seaside Chargers',        'AC-1',  7.4, 'AC', 'available',   '{TYPE2}'),
  ('Galle Face Seaside Chargers',        'DC-1',  50,  'DC', 'available',   '{CCS2,CHADEMO}'),
  ('Bambalapitiya Mall Charging',        'AC-1',  11,  'AC', 'available',   '{TYPE2}'),
  ('Bambalapitiya Mall Charging',        'AC-2',  11,  'AC', 'maintenance', '{TYPE2}'),
  ('Bambalapitiya Mall Charging',        'AC-3',  22,  'AC', 'available',   '{TYPE2}'),
  ('Rajagiriya Fast Charge',             'DC-1',  120, 'DC', 'available',   '{CCS2}'),
  ('Rajagiriya Fast Charge',             'DC-2',  60,  'DC', 'available',   '{CCS2,CHADEMO}'),
  ('Rajagiriya Fast Charge',             'DC-3',  60,  'DC', 'available',   '{GBT}'),
  ('Nugegoda Junction EV Point',         'AC-1',  7.4, 'AC', 'available',   '{TYPE2}'),
  ('Nugegoda Junction EV Point',         'DC-1',  30,  'DC', 'offline',     '{CCS2}'),
  ('Dehiwala Beachside Charging',        'AC-1',  7.4, 'AC', 'available',   '{TYPE2}'),
  ('Dehiwala Beachside Charging',        'AC-2',  7.4, 'AC', 'available',   '{TYPE2}'),
  ('Battaramulla Office Park Chargers',  'AC-1',  11,  'AC', 'available',   '{TYPE2}'),
  ('Battaramulla Office Park Chargers',  'AC-2',  11,  'AC', 'available',   '{TYPE2}'),
  ('Battaramulla Office Park Chargers',  'DC-1',  50,  'DC', 'available',   '{CCS2}'),
  ('Kandy Lake View Charging',           'AC-1',  22,  'AC', 'available',   '{TYPE2}'),
  ('Kandy Lake View Charging',           'DC-1',  50,  'DC', 'available',   '{CCS2,CHADEMO}'),
  ('Peradeniya Road EV Hub',             'DC-1',  120, 'DC', 'available',   '{CCS2}'),
  ('Peradeniya Road EV Hub',             'DC-2',  60,  'DC', 'maintenance', '{CCS2,CHADEMO}'),
  ('Peradeniya Road EV Hub',             'AC-1',  22,  'AC', 'available',   '{TYPE2}'),
  ('Katugastota Riverside Chargers',     'AC-1',  7.4, 'AC', 'available',   '{TYPE2}'),
  ('Galle Fort Gate Charging',           'AC-1',  11,  'AC', 'available',   '{TYPE2}'),
  ('Galle Fort Gate Charging',           'AC-2',  11,  'AC', 'available',   '{TYPE2}'),
  ('Unawatuna Beach Road Chargers',      'AC-1',  7.4, 'AC', 'available',   '{TYPE2}'),
  ('Unawatuna Beach Road Chargers',      'DC-1',  50,  'DC', 'available',   '{CCS2,CHADEMO}'),
  ('Galle Expressway Exit Fast Charge',  'DC-1',  150, 'DC', 'available',   '{CCS2}'),
  ('Galle Expressway Exit Fast Charge',  'DC-2',  60,  'DC', 'available',   '{CCS2,CHADEMO}'),
  ('Galle Expressway Exit Fast Charge',  'AC-1',  22,  'AC', 'available',   '{TYPE2}'),
  ('Negombo Beach Road Charging',        'AC-1',  11,  'AC', 'available',   '{TYPE2}'),
  ('Negombo Beach Road Charging',        'DC-1',  50,  'DC', 'available',   '{CCS2}'),
  ('Negombo Town EV Point',              'AC-1',  7.4, 'AC', 'available',   '{TYPE2}'),
  ('Negombo Town EV Point',              'AC-2',  7.4, 'AC', 'offline',     '{TYPE2}'),
  ('Katunayake Airport Road Fast Charge','DC-1',  120, 'DC', 'available',   '{CCS2}'),
  ('Katunayake Airport Road Fast Charge','DC-2',  60,  'DC', 'available',   '{CCS2,CHADEMO}'),
  ('Katunayake Airport Road Fast Charge','DC-3',  60,  'DC', 'available',   '{GBT}'),
  ('Katunayake Airport Road Fast Charge','AC-1',  22,  'AC', 'available',   '{TYPE2}');

INSERT INTO chargers (station_id, label, power_kw, current_type, status)
SELECT st.id, c.label, c.power, c.current, c.status
FROM seed_chargers c JOIN stations st ON st.name = c.station
ON CONFLICT (station_id, label) DO NOTHING;

INSERT INTO charger_connectors (charger_id, connector_type_id)
SELECT ch.id, ct.id
FROM seed_chargers c
JOIN stations st ON st.name = c.station
JOIN chargers ch ON ch.station_id = st.id AND ch.label = c.label
JOIN connector_types ct ON ct.code = ANY (c.conns)
ON CONFLICT DO NOTHING;
