\set ON_ERROR_STOP on
-- Run with psql autocommit; CREATE INDEX CONCURRENTLY cannot run in a transaction.
-- This is an opt-in post-294 optimization, not a change to query or access rules.
SET lock_timeout = '5s';
SET statement_timeout = '15min';

DO $guard$
DECLARE
    token_table regclass := pg_catalog.to_regclass('user_tokens');
    version_table regclass := pg_catalog.to_regclass('versions');
BEGIN
    IF NOT EXISTS (
        SELECT FROM pg_catalog.pg_extension WHERE extname = 'timescaledb'
    ) THEN
        RAISE EXCEPTION 'TimescaleDB must already be enabled in the RustDesk API database';
    END IF;
    IF token_table IS NULL OR version_table IS NULL OR NOT EXISTS (
        SELECT
        FROM pg_catalog.pg_class t, pg_catalog.pg_class v
        WHERE t.oid = token_table AND v.oid = version_table
          AND t.relnamespace = v.relnamespace AND t.relkind = 'r'
    ) THEN
        RAISE EXCEPTION 'expected ordinary user_tokens and versions tables in the same RustDesk API schema';
    END IF;
    IF NOT EXISTS (SELECT FROM versions WHERE version >= 294) THEN
        RAISE EXCEPTION 'complete RustDesk API schema version 294 before building this index';
    END IF;
    IF NOT pg_catalog.pg_try_advisory_lock(1919510372, 2) THEN
        RAISE EXCEPTION 'another RustDesk API device session index build is already running';
    END IF;
END
$guard$;

CREATE FUNCTION pg_temp.rustdesk_check_device_login_index(expect_present boolean)
RETURNS void LANGUAGE plpgsql AS $validate$
DECLARE
    token_table regclass := pg_catalog.to_regclass('user_tokens');
    index_oid oid;
BEGIN
    SELECT ix.oid INTO index_oid
    FROM pg_catalog.pg_class ix
    JOIN pg_catalog.pg_class tab ON ix.relnamespace = tab.relnamespace
    WHERE tab.oid = token_table AND ix.relname = 'idx_user_tokens_device_login';

    IF index_oid IS NULL AND NOT expect_present THEN
        RETURN;
    END IF;
    IF index_oid IS NULL OR NOT EXISTS (
        SELECT
        FROM pg_catalog.pg_index i
        WHERE i.indexrelid = index_oid AND i.indrelid = token_table
          AND i.indisvalid AND i.indisready AND i.indislive
          AND NOT i.indisunique AND i.indpred IS NULL AND i.indexprs IS NULL
          AND i.indnkeyatts = 3 AND i.indnatts = 5
          AND pg_catalog.strpos(pg_catalog.pg_get_indexdef(index_oid),
              'USING btree (device_id, device_uuid, id DESC) INCLUDE (expired_at, user_id)') > 0
    ) THEN
        RAISE EXCEPTION 'idx_user_tokens_device_login already exists with an invalid or unexpected definition'
          USING HINT = 'Inspect the exact index and its validity before explicitly removing an invalid attempt; this script never drops an index.';
    END IF;
END
$validate$;

SELECT pg_temp.rustdesk_check_device_login_index(false);
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_user_tokens_device_login
    ON user_tokens (device_id, device_uuid, id DESC) INCLUDE (expired_at, user_id);
SELECT pg_temp.rustdesk_check_device_login_index(true);
DROP FUNCTION pg_temp.rustdesk_check_device_login_index(boolean);
SELECT pg_catalog.pg_advisory_unlock(1919510372, 2);
RESET lock_timeout;
RESET statement_timeout;
