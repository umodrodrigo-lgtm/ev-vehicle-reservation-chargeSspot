-- One-time local setup for a PostgreSQL 16 server installed on this PC.
-- Run as the superuser (postgres); safe to run again.
--   psql -U postgres -h localhost -f db/setup.sql
-- Creates the chargespot role and database (credentials match backend/.env) and the
-- extensions the migrations need. PostGIS must be installed first (Stack Builder).

SELECT 'CREATE ROLE chargespot LOGIN PASSWORD ''chargespot'''
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'chargespot')\gexec

SELECT 'CREATE DATABASE chargespot OWNER chargespot ENCODING ''UTF8'' TEMPLATE template0'
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = 'chargespot')\gexec

\connect chargespot

-- PostGIS is not a "trusted" extension, so the superuser creates it here; the
-- migrations' CREATE EXTENSION IF NOT EXISTS statements then do nothing.
CREATE EXTENSION IF NOT EXISTS postgis;
CREATE EXTENSION IF NOT EXISTS btree_gist;
CREATE EXTENSION IF NOT EXISTS citext;

ALTER DATABASE chargespot SET timezone TO 'UTC';
