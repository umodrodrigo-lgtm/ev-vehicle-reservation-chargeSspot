DROP INDEX IF EXISTS users_active_created_idx;
ALTER TABLE users DROP COLUMN IF EXISTS deleted_at;
