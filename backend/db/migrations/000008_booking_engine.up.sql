-- Phase 5: an expired hold (pending past hold_expires_at) no longer counts as "reserved".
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
                 WHERE r.charger_id = p_charger
                   AND (r.status = 'confirmed' OR (r.status = 'pending' AND r.hold_expires_at > at))
                   AND r.start_time <= at AND at < r.end_time) THEN 'reserved'
    ELSE 'available'
  END;
$$;

-- Reminder sweep: confirmed bookings that have not been reminded yet.
CREATE INDEX reservations_reminder_idx ON reservations (start_time)
  WHERE status = 'confirmed' AND reminder_sent_at IS NULL;
