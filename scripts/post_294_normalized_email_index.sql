-- PostgreSQL/TimescaleDB only. Run with ON_ERROR_STOP and autocommit,
-- as the application schema owner against the service database.
-- Do not run in a transaction or with a second migration process.
-- Keep the existing raw email index and all duplicate handling.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_users_email_normalized
    ON users ((LOWER(TRIM(email))));

-- An interrupted concurrent build can leave an invalid index with this
-- name. Do not treat the IF NOT EXISTS notice as successful installation.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_index
        WHERE indexrelid = to_regclass('idx_users_email_normalized')
          AND indrelid = 'users'::regclass
          AND indisvalid AND indisready AND NOT indisunique
          AND indpred IS NULL
          AND pg_get_indexdef(indexrelid, 1, false) = 'lower(TRIM(BOTH FROM email))'
    ) THEN
        RAISE EXCEPTION 'normalized email index is absent, invalid, or has an unexpected definition';
    END IF;
END
$$;
