package service

import (
	"fmt"

	"gorm.io/gorm"
)

// MigrateTypedAuditColumns runs before GORM sees the old PostgreSQL column
// types. Its enclosing migration transaction/checkpoint serializes starters.
func MigrateTypedAuditColumns(db *gorm.DB) error {
	if db.Dialector.Name() != "postgres" {
		return nil
	}
	var cols []struct {
		TableName string
		ColumnName string
		DataType string
	}
	if err := db.Raw("SELECT table_name,column_name,data_type FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='audit_conns' AND column_name='action'").Scan(&cols).Error; err != nil {
		return err
	}
	for _, c := range cols {
		switch c.TableName {
		case "audit_conns":
			if c.DataType == "smallint" { continue }
			if c.DataType != "text" && c.DataType != "character varying" { return fmt.Errorf("unexpected connection action column type") }
			if err := db.Exec("LOCK TABLE audit_conns IN ACCESS EXCLUSIVE MODE").Error; err != nil { return err }
			var stop bool
			if err := db.Raw("SELECT (SELECT count(*) FROM (SELECT 1 FROM audit_conns LIMIT 100001) t)>100000 OR EXISTS(SELECT 1 FROM audit_conns WHERE action IS NULL OR action NOT IN ('','new','close'))").Scan(&stop).Error; err != nil { return err }
			if stop { return fmt.Errorf("connection audit requires a DBA migration: more than 100000 rows or unknown historical actions") }
			if err := db.Exec("ALTER TABLE audit_conns ALTER COLUMN action DROP DEFAULT, ALTER COLUMN action TYPE smallint USING (CASE action WHEN '' THEN 0 WHEN 'new' THEN 1 WHEN 'close' THEN 2 END), ALTER COLUMN action SET DEFAULT 0").Error; err != nil { return err }
		}
	}
	return nil
}

func EnsureTypedAuditConstraints(db *gorm.DB) error {
	if db.Dialector.Name() != "postgres" { return nil }
	for _, s := range []string{
		"DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='audit_conns'::regclass AND conname='rd_audit_action_code') THEN ALTER TABLE audit_conns ADD CONSTRAINT rd_audit_action_code CHECK (action IN (0,1,2)); END IF; END $$",
		"CREATE OR REPLACE VIEW audit_conn_action_readable WITH (security_invoker=true) AS SELECT id,action AS action_code,CASE action WHEN 0 THEN '' WHEN 1 THEN 'new' WHEN 2 THEN 'close' END AS action FROM audit_conns UNION ALL SELECT NULL::bigint,NULL::smallint,NULL::text WHERE false",
		"REVOKE ALL ON audit_conn_action_readable FROM PUBLIC",
	} {
		if err := db.Exec(s).Error; err != nil { return err }
	}
	return nil
}
