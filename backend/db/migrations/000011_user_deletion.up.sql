-- Admins can delete users. Accounts with booking history are anonymised instead of removed
-- (bookings, sessions and charger records keep pointing at them); deleted_at marks them and
-- hides them from the user list.
ALTER TABLE users ADD COLUMN deleted_at timestamptz;
CREATE INDEX users_active_created_idx ON users (created_at DESC) WHERE deleted_at IS NULL;
