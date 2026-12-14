DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS contact_messages;
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS issue_reports;
DROP TABLE IF EXISTS favorites;
DROP TRIGGER IF EXISTS reviews_rating_sync ON reviews;
DROP FUNCTION IF EXISTS refresh_station_rating();
DROP TABLE IF EXISTS reviews;
