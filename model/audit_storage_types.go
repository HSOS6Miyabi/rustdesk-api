package model

import (
	"context"
	"fmt"
	"net/netip"
	"reflect"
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

// Other drivers are used only by the existing offline import/rehearsal fixtures.
type LoginHostIP string

func (LoginHostIP) GormDataType() string { return "string" }
func (LoginHostIP) GormDBDataType(db *gorm.DB, _ *schema.Field) string {
	if db.Dialector.Name() == "postgres" { return "inet" }
	return "text"
}

type loginIPSerializer struct{}

func init() { schema.RegisterSerializer("login_ip_host", loginIPSerializer{}) }

func (loginIPSerializer) Scan(ctx context.Context, field *schema.Field, dst reflect.Value, data interface{}) error {
	var raw string
	switch v := data.(type) {
	case nil:
	case string:
		raw = v
	case []byte:
		raw = string(v)
	case netip.Addr:
		raw = v.String()
	case netip.Prefix:
		raw = v.Addr().String()
	default:
		return fmt.Errorf("unsupported stored login address type")
	}
	if p, err := netip.ParsePrefix(raw); err == nil && p.Bits() == p.Addr().BitLen() {
		raw = p.Addr().String()
	}
	field.ReflectValueOf(ctx, dst).SetString(raw)
	return nil
}

func (loginIPSerializer) Value(_ context.Context, _ *schema.Field, _ reflect.Value, value interface{}) (interface{}, error) {
	var s string
	switch v := value.(type) { case LoginHostIP: s = string(v); case string: s=v }
	a, err := netip.ParseAddr(s)
	if err != nil || a.Zone() != "" {
		return nil, nil
	}
	return a.String(), nil
}

func (l *LoginLog) BeforeCreate(_ *gorm.DB) error {
	if a, err := netip.ParseAddr(string(l.Ip)); err != nil || a.Zone() != "" || a.String() != string(l.Ip) {
		raw := string(l.Ip)
		l.IPDisplayOverride = &raw
	}
	return nil
}

func (l *LoginLog) AfterFind(_ *gorm.DB) error {
	if l.IPDisplayOverride != nil {
		l.Ip = LoginHostIP(*l.IPDisplayOverride)
	}
	return nil
}
