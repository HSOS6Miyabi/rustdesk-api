-- Run as the database operator on the explicitly selected RustDesk API database.
-- The running API account does not need permission to install the extension.
\set ON_ERROR_STOP on
BEGIN;
SET LOCAL lock_timeout = '15s';
CREATE EXTENSION IF NOT EXISTS timescaledb;
COMMIT;
SELECT extversion AS timescaledb_version
FROM pg_catalog.pg_extension
WHERE extname = 'timescaledb';
