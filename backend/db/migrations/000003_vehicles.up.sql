CREATE TABLE connector_types (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  code          text NOT NULL UNIQUE CHECK (code ~ '^[A-Z0-9_]{2,20}$'),  -- e.g. TYPE2, CCS2, CHADEMO, GBT
  name          text NOT NULL,
  current_type  text NOT NULL CHECK (current_type IN ('AC', 'DC')),
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER connector_types_updated_at BEFORE UPDATE ON connector_types FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE vehicle_brands (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name        text NOT NULL UNIQUE,
  logo_url    text,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER vehicle_brands_updated_at BEFORE UPDATE ON vehicle_brands FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE vehicle_models (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  brand_id    uuid NOT NULL REFERENCES vehicle_brands (id) ON DELETE RESTRICT,
  name        text NOT NULL,
  body_type   text NOT NULL DEFAULT 'suv' CHECK (body_type IN ('hatchback', 'sedan', 'suv', 'crossover', 'mpv', 'pickup', 'van', 'other')),
  image_url   text,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  UNIQUE (brand_id, name)
);
CREATE TRIGGER vehicle_models_updated_at BEFORE UPDATE ON vehicle_models FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE vehicle_variants (
  id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  model_id              uuid NOT NULL REFERENCES vehicle_models (id) ON DELETE RESTRICT,
  variant_name          text NOT NULL,
  year_from             integer NOT NULL CHECK (year_from BETWEEN 2000 AND 2100),
  year_to               integer CHECK (year_to IS NULL OR year_to >= year_from),
  battery_capacity_kwh  double precision NOT NULL CHECK (battery_capacity_kwh > 0),
  usable_battery_kwh    double precision NOT NULL CHECK (usable_battery_kwh > 0),
  max_ac_power_kw       double precision NOT NULL CHECK (max_ac_power_kw > 0),
  max_dc_power_kw       double precision CHECK (max_dc_power_kw IS NULL OR max_dc_power_kw > 0),  -- NULL = no DC fast charging
  range_km              integer NOT NULL CHECK (range_km > 0),
  is_active             boolean NOT NULL DEFAULT true,
  created_at            timestamptz NOT NULL DEFAULT now(),
  updated_at            timestamptz NOT NULL DEFAULT now(),
  UNIQUE (model_id, variant_name, year_from),
  CHECK (usable_battery_kwh <= battery_capacity_kwh)
);
CREATE TRIGGER vehicle_variants_updated_at BEFORE UPDATE ON vehicle_variants FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE variant_connectors (
  variant_id         uuid NOT NULL REFERENCES vehicle_variants (id) ON DELETE CASCADE,
  connector_type_id  uuid NOT NULL REFERENCES connector_types (id) ON DELETE RESTRICT,
  PRIMARY KEY (variant_id, connector_type_id)
);

CREATE TABLE user_vehicles (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  variant_id  uuid NOT NULL REFERENCES vehicle_variants (id) ON DELETE RESTRICT,
  nickname    text CHECK (char_length(nickname) <= 40),
  plate_no    text CHECK (char_length(plate_no) <= 15),
  is_default  boolean NOT NULL DEFAULT false,
  deleted_at  timestamptz,  -- soft delete: past reservations keep referencing the vehicle
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX user_vehicles_user_idx ON user_vehicles (user_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX user_vehicles_one_default ON user_vehicles (user_id) WHERE is_default AND deleted_at IS NULL;
CREATE UNIQUE INDEX user_vehicles_plate_uniq ON user_vehicles (user_id, upper(plate_no)) WHERE plate_no IS NOT NULL AND deleted_at IS NULL;
CREATE TRIGGER user_vehicles_updated_at BEFORE UPDATE ON user_vehicles FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- "Can't find my car?" requests, reviewed by admins.
CREATE TABLE vehicle_requests (
  id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id              uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  brand_name           text NOT NULL,
  model_name           text NOT NULL,
  variant_name         text,
  year                 integer CHECK (year IS NULL OR year BETWEEN 2000 AND 2100),
  notes                text CHECK (char_length(notes) <= 1000),
  status               text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
  admin_note           text,
  resolved_variant_id  uuid REFERENCES vehicle_variants (id) ON DELETE SET NULL,
  reviewed_by          uuid REFERENCES users (id) ON DELETE SET NULL,
  reviewed_at          timestamptz,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX vehicle_requests_status_idx ON vehicle_requests (status, created_at DESC);
CREATE TRIGGER vehicle_requests_updated_at BEFORE UPDATE ON vehicle_requests FOR EACH ROW EXECUTE FUNCTION set_updated_at();
