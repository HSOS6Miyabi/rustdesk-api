package service

import (
	"database/sql"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/internal/logrange"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestLogDateRangePreservesAuthorizationAndOrdering(t *testing.T) {
	conn, err := sql.Open("pgx", "postgresql://fixture@127.0.0.1:1/rustdesk_sql_shape")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: conn}), &gorm.Config{DryRun: true, DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := logrange.Parse("2026-12-20", "2026-12-20")
	if err != nil {
		t.Fatal(err)
	}
	q := ApplyLogDateRange(db.Model(&model.AuditAlarm{}).Where("(from_user_id = ? OR to_user_id = ?)", uint(7), uint(7)), bounds)
	var rows []model.AuditAlarm
	got := q.Order("id DESC").Limit(20).Find(&rows).Statement
	query := got.SQL.String()
	for _, fragment := range []string{"(from_user_id = $1 OR to_user_id = $2)", `"audit_alarms"."created_at" >= $3`, `"audit_alarms"."created_at" < $4`, "ORDER BY id DESC LIMIT $5"} {
		if !strings.Contains(query, fragment) {
			t.Fatalf("missing %q from %s", fragment, query)
		}
	}
	if !reflect.DeepEqual(got.Vars, []interface{}{uint(7), uint(7), time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), 20}) {
		t.Fatalf("bound variables changed: %v", got.Vars)
	}
	var history []model.SystemSettingHistory
	h := applyLogDateColumn(db.Model(&model.SystemSettingHistory{}), bounds, "changed_at").Find(&history).Statement.SQL.String()
	if !strings.Contains(h, `"system_setting_histories"."changed_at"`) || strings.Contains(h, "created_at") {
		t.Fatalf("settings dates use wrong column: %s", h)
	}
}
