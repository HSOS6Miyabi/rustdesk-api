package model

import (
	"context"
	"fmt"
	"strconv"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"
)

// AuditAction keeps the wire labels while PostgreSQL stores stable numeric codes.
type AuditAction string

func AuditActionCode(s string) (int16, bool) {
	switch s {
	case "":
		return 0, true
	case AuditActionNew:
		return 1, true
	case AuditActionClose:
		return 2, true
	}
	return 0, false
}

func (AuditAction) GormDataType() string { return "string" }

func (AuditAction) GormDBDataType(db *gorm.DB, _ *schema.Field) string {
	if db.Dialector.Name() == "postgres" {
		return "smallint"
	}
	if db.Dialector.Name() == "mysql" { return "varchar(255)" }
	return "text"
}

func (a AuditAction) GormValue(_ context.Context, db *gorm.DB) clause.Expr {
	if a == "0" { a = "" }
	if db.Dialector.Name() != "postgres" {
		return clause.Expr{SQL: "?", Vars: []interface{}{string(a)}}
	}
	code, ok := AuditActionCode(string(a))
	if !ok {
		db.AddError(fmt.Errorf("invalid audit action"))
	}
	return clause.Expr{SQL: "?", Vars: []interface{}{code}}
}

func (a *AuditAction) Scan(data interface{}) error {
	if data == nil {
		*a = ""
		return nil
	}
	var raw string
	switch v := data.(type) {
	case string:
		raw = v
	case []byte:
		raw = string(v)
	case int64:
		raw = strconv.FormatInt(v, 10)
	case int16:
		raw = strconv.FormatInt(int64(v), 10)
	default:
		return fmt.Errorf("unsupported stored audit action type")
	}
	switch raw {
	case "0":
		raw = ""
	case "1":
		raw = AuditActionNew
	case "2":
		raw = AuditActionClose
	}
	if _, ok := AuditActionCode(raw); !ok {
		return fmt.Errorf("invalid stored audit action")
	}
	*a = AuditAction(raw)
	return nil
}

const AuditActionLabelSQL = "CASE audit_conns.action WHEN 0 THEN '' WHEN 1 THEN 'new' WHEN 2 THEN 'close' END"
