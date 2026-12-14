-- Global booking rules: exactly one row (id = 1).
CREATE TABLE booking_rules (
  id                     smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  slot_minutes           integer NOT NULL DEFAULT 15 CHECK (slot_minutes IN (5, 10, 15, 20, 30, 60)),
  buffer_minutes         integer NOT NULL DEFAULT 5 CHECK (buffer_minutes BETWEEN 0 AND 60),
  grace_minutes          integer NOT NULL DEFAULT 15 CHECK (grace_minutes BETWEEN 0 AND 60),
  max_advance_days       integer NOT NULL DEFAULT 14 CHECK (max_advance_days BETWEEN 1 AND 90),
  cancel_cutoff_minutes  integer NOT NULL DEFAULT 30 CHECK (cancel_cutoff_minutes BETWEEN 0 AND 1440),
  max_strikes            integer NOT NULL DEFAULT 3 CHECK (max_strikes BETWEEN 1 AND 10),
  hold_minutes           integer NOT NULL DEFAULT 5 CHECK (hold_minutes BETWEEN 1 AND 30),
  block_days             integer NOT NULL DEFAULT 7 CHECK (block_days BETWEEN 1 AND 90),
  min_booking_minutes    integer NOT NULL DEFAULT 15 CHECK (min_booking_minutes >= 5),
  max_booking_minutes    integer NOT NULL DEFAULT 240 CHECK (max_booking_minutes <= 720),
  updated_by             uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at             timestamptz NOT NULL DEFAULT now(),
  updated_at             timestamptz NOT NULL DEFAULT now(),
  CHECK (min_booking_minutes <= max_booking_minutes)
);
INSERT INTO booking_rules (id) VALUES (1);
CREATE TRIGGER booking_rules_updated_at BEFORE UPDATE ON booking_rules FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE maintenance_blocks (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  charger_id  uuid NOT NULL REFERENCES chargers (id) ON DELETE CASCADE,
  start_time  timestamptz NOT NULL,
  end_time    timestamptz NOT NULL,
  reason      text NOT NULL,
  created_by  uuid REFERENCES users (id) ON DELETE SET NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  CHECK (end_time > start_time)
);
CREATE INDEX maintenance_blocks_range_gix ON maintenance_blocks USING gist (charger_id, tstzrange(start_time, end_time, '[)'));
CREATE TRIGGER maintenance_blocks_updated_at BEFORE UPDATE ON maintenance_blocks FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE reservations (
  id                     uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  code                   text NOT NULL UNIQUE,              -- human booking reference, e.g. CS-7K2P9Q
  user_id                uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
  user_vehicle_id        uuid NOT NULL REFERENCES user_vehicles (id) ON DELETE RESTRICT,
  charger_id             uuid NOT NULL REFERENCES chargers (id) ON DELETE RESTRICT,
  connector_type_id      uuid NOT NULL REFERENCES connector_types (id) ON DELETE RESTRICT,
  start_time             timestamptz NOT NULL,
  end_time               timestamptz NOT NULL,
  start_soc              integer NOT NULL CHECK (start_soc BETWEEN 0 AND 99),
  target_soc             integer NOT NULL CHECK (target_soc BETWEEN 1 AND 100),
  estimated_kwh          double precision NOT NULL CHECK (estimated_kwh >= 0),
  effective_power_kw     double precision NOT NULL CHECK (effective_power_kw > 0),
  status                 text NOT NULL DEFAULT 'pending'
                         CHECK (status IN ('pending', 'confirmed', 'checked_in', 'completed', 'cancelled', 'no_show')),
  hold_expires_at        timestamptz,
  qr_token               text NOT NULL UNIQUE,
  pin                    text NOT NULL CHECK (pin ~ '^[0-9]{6}$'),
  confirmed_at           timestamptz,
  checked_in_at          timestamptz,
  completed_at           timestamptz,
  cancelled_at           timestamptz,
  cancelled_by           uuid REFERENCES users (id) ON DELETE SET NULL,
  cancel_reason          text,
  reminder_sent_at       timestamptz,
  window_warning_sent_at timestamptz,
  created_at             timestamptz NOT NULL DEFAULT now(),
  updated_at             timestamptz NOT NULL DEFAULT now(),
  CHECK (end_time > start_time),
  CHECK (target_soc > start_soc),
  -- Double-booking guard: active reservations on one charger may never overlap.
  CONSTRAINT reservations_no_overlap EXCLUDE USING gist (
    charger_id WITH =,
    tstzrange(start_time, end_time, '[)') WITH &&
  ) WHERE (status IN ('pending', 'confirmed', 'checked_in'))
);
CREATE INDEX reservations_user_start_idx ON reservations (user_id, start_time DESC);
CREATE INDEX reservations_charger_start_idx ON reservations (charger_id, start_time);
CREATE INDEX reservations_status_start_idx ON reservations (status, start_time);
CREATE INDEX reservations_hold_idx ON reservations (hold_expires_at) WHERE status = 'pending';
CREATE TRIGGER reservations_updated_at BEFORE UPDATE ON reservations FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE charging_sessions (
  id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  reservation_id       uuid NOT NULL UNIQUE REFERENCES reservations (id) ON DELETE RESTRICT,
  status               text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'completed', 'stopped')),
  started_at           timestamptz NOT NULL DEFAULT now(),
  ended_at             timestamptz,
  power_kw             double precision NOT NULL CHECK (power_kw > 0),
  kwh_delivered        double precision NOT NULL DEFAULT 0 CHECK (kwh_delivered >= 0),
  start_soc            integer NOT NULL CHECK (start_soc BETWEEN 0 AND 100),
  current_soc          double precision NOT NULL CHECK (current_soc BETWEEN 0 AND 100),
  end_soc              integer CHECK (end_soc BETWEEN 0 AND 100),
  end_reason           text CHECK (end_reason IN ('target_reached', 'time_up', 'user_stopped', 'admin_stopped')),
  estimated_cost_info  text,  -- informational only; payments are out of scope
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX charging_sessions_active_idx ON charging_sessions (status) WHERE status = 'active';
CREATE TRIGGER charging_sessions_updated_at BEFORE UPDATE ON charging_sessions FOR EACH ROW EXECUTE FUNCTION set_updated_at();
