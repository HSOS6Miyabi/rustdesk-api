package service

import (
	"fmt"

	"gorm.io/gorm"
)

// PrepareClientBuildDigest explicitly converts the old text column before
// GORM sees the new binary model. The runtime's migration and checkpoint share
// a transaction; failure never publishes a partial conversion.
func PrepareClientBuildDigest(db *gorm.DB) error {
	if db.Dialector.Name() != "postgres" {
		return nil // legacy offline test/export tooling retains its own dialect
	}
	readType := func(tx *gorm.DB) (string, error) {
		var typ string
		err := tx.Raw(`SELECT t.typname FROM pg_catalog.pg_attribute a
JOIN pg_catalog.pg_type t ON t.oid=a.atttypid
WHERE a.attrelid=pg_catalog.to_regclass('client_build_tasks')
  AND a.attname='sha256' AND a.attnum>0 AND NOT a.attisdropped`).Scan(&typ).Error
		return typ, err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		typ, err := readType(tx)
		if err != nil || typ == "" || typ == "bytea" {
			return err
		}
		if err := tx.Exec("LOCK TABLE client_build_tasks IN ACCESS EXCLUSIVE MODE").Error; err != nil {
			return err
		}
		typ, err = readType(tx)
		if err != nil || typ == "bytea" {
			return err
		}
		if typ != "text" && typ != "varchar" {
			return fmt.Errorf("unrecognized client package checksum column type %q", typ)
		}
		var invalid int64
		if err := tx.Raw(`SELECT count(*) FROM client_build_tasks
WHERE (status='ready' AND (sha256 IS NULL OR sha256=''))
   OR (sha256 IS NOT NULL AND sha256<>''
       AND (length(sha256)<>64 OR sha256 COLLATE "C" !~ '^[0-9A-Fa-f]{64}$'))`).Scan(&invalid).Error; err != nil {
			return err
		}
		if invalid != 0 {
			return fmt.Errorf("client package checksum migration rejected %d invalid historical row(s)", invalid)
		}
		return tx.Exec(`ALTER TABLE client_build_tasks
  ALTER COLUMN sha256 DROP DEFAULT,
  ALTER COLUMN sha256 DROP NOT NULL,
  ALTER COLUMN sha256 TYPE bytea USING decode(NULLIF(sha256,''),'hex')`).Error
	})
}
