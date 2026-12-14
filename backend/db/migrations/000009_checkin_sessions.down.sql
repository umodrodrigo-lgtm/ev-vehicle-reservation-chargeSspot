DROP INDEX IF EXISTS issue_reports_user_idx;
DROP INDEX IF EXISTS reservations_confirmed_start_idx;
ALTER TABLE charging_sessions DROP COLUMN IF EXISTS target_soc, DROP COLUMN IF EXISTS current_type, DROP COLUMN IF EXISTS usable_battery_kwh;
ALTER TABLE reservations DROP COLUMN IF EXISTS checkin_method;
