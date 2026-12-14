-- Helpers used by station search and charger status.

-- Is a station open at `at`? opening_hours are local times in `tz` (default Asia/Colombo).
-- Shape: {"mon":[{"open":"06:00","close":"22:00"}], ...}; "24:00" closes at midnight.
CREATE OR REPLACE FUNCTION station_is_open(hours jsonb, at timestamptz, tz text DEFAULT 'Asia/Colombo')
RETURNS boolean
LANGUAGE sql STABLE PARALLEL SAFE AS $$
  SELECT EXISTS (
    SELECT 1
    FROM jsonb_array_elements(
           COALESCE(hours -> lower(to_char(at AT TIME ZONE tz, 'Dy')), '[]'::jsonb)) AS w
    WHERE w ->> 'open'  <= to_char(at AT TIME ZONE tz, 'HH24:MI')
      AND w ->> 'close' >  to_char(at AT TIME ZONE tz, 'HH24:MI')
  );
$$;

-- Live status of a charger at `at`:
--   maintenance / offline  (admin-set state, or a maintenance block covering `at`)
--   charging               (a checked-in reservation covering `at`)
--   reserved               (a pending/confirmed reservation covering `at`)
--   available              otherwise
CREATE OR REPLACE FUNCTION charger_live_status(p_charger uuid, p_status text, at timestamptz)
RETURNS text
LANGUAGE sql STABLE PARALLEL SAFE AS $$
  SELECT CASE
    WHEN p_status <> 'available' THEN p_status
    WHEN EXISTS (SELECT 1 FROM maintenance_blocks m
                 WHERE m.charger_id = p_charger AND m.start_time <= at AND at < m.end_time) THEN 'maintenance'
    WHEN EXISTS (SELECT 1 FROM reservations r
                 WHERE r.charger_id = p_charger AND r.status = 'checked_in'
                   AND r.start_time - interval '15 minutes' <= at AND at < r.end_time) THEN 'charging'
    WHEN EXISTS (SELECT 1 FROM reservations r
                 WHERE r.charger_id = p_charger AND r.status IN ('pending', 'confirmed')
                   AND r.start_time <= at AND at < r.end_time) THEN 'reserved'
    ELSE 'available'
  END;
$$;
