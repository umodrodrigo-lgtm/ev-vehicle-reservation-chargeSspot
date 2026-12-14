-- opening_hours JSON shape (times are local Asia/Colombo):
--   {"mon":[{"open":"06:00","close":"22:00"}], "tue":[...], ..., "sun":[]}
--   24 hours = [{"open":"00:00","close":"24:00"}]; empty array = closed that day.
CREATE TABLE stations (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name           text NOT NULL,
  description    text,
  address        text NOT NULL,
  city           text NOT NULL,
  location       geography(Point, 4326) NOT NULL,
  opening_hours  jsonb NOT NULL DEFAULT '{}'::jsonb,
  amenities      text[] NOT NULL DEFAULT '{}',
  images         text[] NOT NULL DEFAULT '{}',
  phone          text,
  status         text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
  avg_rating     double precision NOT NULL DEFAULT 0,
  review_count   integer NOT NULL DEFAULT 0,
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now(),
  CHECK (jsonb_typeof(opening_hours) = 'object')
);
CREATE INDEX stations_location_gix ON stations USING gist (location);
CREATE INDEX stations_city_idx ON stations (lower(city));
CREATE INDEX stations_status_idx ON stations (status);
CREATE TRIGGER stations_updated_at BEFORE UPDATE ON stations FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Charger `status` is the operational state set by admins. "reserved" / "charging" are derived
-- live from reservations and sessions, not stored here.
CREATE TABLE chargers (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  station_id    uuid NOT NULL REFERENCES stations (id) ON DELETE CASCADE,
  label         text NOT NULL,
  power_kw      double precision NOT NULL CHECK (power_kw > 0 AND power_kw <= 400),
  current_type  text NOT NULL CHECK (current_type IN ('AC', 'DC')),
  status        text NOT NULL DEFAULT 'available' CHECK (status IN ('available', 'maintenance', 'offline')),
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  UNIQUE (station_id, label)
);
CREATE INDEX chargers_station_idx ON chargers (station_id);
CREATE TRIGGER chargers_updated_at BEFORE UPDATE ON chargers FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE charger_connectors (
  charger_id         uuid NOT NULL REFERENCES chargers (id) ON DELETE CASCADE,
  connector_type_id  uuid NOT NULL REFERENCES connector_types (id) ON DELETE RESTRICT,
  PRIMARY KEY (charger_id, connector_type_id)
);
CREATE INDEX charger_connectors_type_idx ON charger_connectors (connector_type_id);
