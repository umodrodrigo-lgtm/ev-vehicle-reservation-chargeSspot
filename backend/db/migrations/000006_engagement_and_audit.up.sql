CREATE TABLE reviews (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  station_id  uuid NOT NULL REFERENCES stations (id) ON DELETE CASCADE,
  rating      smallint NOT NULL CHECK (rating BETWEEN 1 AND 5),
  comment     text CHECK (char_length(comment) <= 2000),
  status      text NOT NULL DEFAULT 'published' CHECK (status IN ('published', 'hidden')),
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  UNIQUE (user_id, station_id)
);
CREATE INDEX reviews_station_idx ON reviews (station_id, created_at DESC);
CREATE TRIGGER reviews_updated_at BEFORE UPDATE ON reviews FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Keep stations.avg_rating / review_count in sync with published reviews.
CREATE OR REPLACE FUNCTION refresh_station_rating() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE sid uuid := COALESCE(NEW.station_id, OLD.station_id);
BEGIN
  UPDATE stations s SET
    avg_rating   = COALESCE((SELECT round(avg(rating)::numeric, 2) FROM reviews WHERE station_id = sid AND status = 'published'), 0),
    review_count = (SELECT count(*) FROM reviews WHERE station_id = sid AND status = 'published')
  WHERE s.id = sid;
  IF TG_OP = 'UPDATE' AND NEW.station_id <> OLD.station_id THEN
    UPDATE stations s SET
      avg_rating   = COALESCE((SELECT round(avg(rating)::numeric, 2) FROM reviews WHERE station_id = OLD.station_id AND status = 'published'), 0),
      review_count = (SELECT count(*) FROM reviews WHERE station_id = OLD.station_id AND status = 'published')
    WHERE s.id = OLD.station_id;
  END IF;
  RETURN NULL;
END;
$$;
CREATE TRIGGER reviews_rating_sync AFTER INSERT OR UPDATE OR DELETE ON reviews
  FOR EACH ROW EXECUTE FUNCTION refresh_station_rating();

CREATE TABLE favorites (
  user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  station_id  uuid NOT NULL REFERENCES stations (id) ON DELETE CASCADE,
  created_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, station_id)
);

CREATE TABLE issue_reports (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id         uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  station_id      uuid NOT NULL REFERENCES stations (id) ON DELETE CASCADE,
  charger_id      uuid REFERENCES chargers (id) ON DELETE SET NULL,
  reservation_id  uuid REFERENCES reservations (id) ON DELETE SET NULL,
  type            text NOT NULL CHECK (type IN ('charger_fault', 'connector_damaged', 'bay_blocked', 'safety', 'wrong_info', 'other')),
  description     text NOT NULL CHECK (char_length(description) BETWEEN 10 AND 2000),
  status          text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'in_progress', 'resolved', 'closed')),
  admin_note      text,
  resolved_at     timestamptz,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX issue_reports_status_idx ON issue_reports (status, created_at DESC);
CREATE TRIGGER issue_reports_updated_at BEFORE UPDATE ON issue_reports FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE notifications (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  type        text NOT NULL,   -- booking_confirmed, reminder, checkin_closing, charging_complete, booking_cancelled, no_show, ...
  title       text NOT NULL,
  body        text NOT NULL,
  data        jsonb NOT NULL DEFAULT '{}'::jsonb,
  read_at     timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notifications_user_idx ON notifications (user_id, created_at DESC);
CREATE INDEX notifications_unread_idx ON notifications (user_id) WHERE read_at IS NULL;
CREATE TRIGGER notifications_updated_at BEFORE UPDATE ON notifications FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE contact_messages (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name        text NOT NULL CHECK (char_length(name) BETWEEN 2 AND 120),
  email       citext NOT NULL,
  subject     text NOT NULL CHECK (char_length(subject) BETWEEN 2 AND 200),
  message     text NOT NULL CHECK (char_length(message) BETWEEN 10 AND 5000),
  status      text NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'read', 'archived')),
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX contact_messages_status_idx ON contact_messages (status, created_at DESC);
CREATE TRIGGER contact_messages_updated_at BEFORE UPDATE ON contact_messages FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Append-only audit trail (no updated_at by design).
CREATE TABLE audit_logs (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  actor_id    uuid REFERENCES users (id) ON DELETE SET NULL,
  action      text NOT NULL,     -- e.g. auth.login, station.update, user.block
  entity      text NOT NULL,     -- e.g. user, station, reservation
  entity_id   text,
  metadata    jsonb NOT NULL DEFAULT '{}'::jsonb,
  ip          text,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_logs_created_idx ON audit_logs (created_at DESC);
CREATE INDEX audit_logs_entity_idx ON audit_logs (entity, entity_id);
CREATE INDEX audit_logs_actor_idx ON audit_logs (actor_id, created_at DESC);
