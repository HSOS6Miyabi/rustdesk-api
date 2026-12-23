package main

import (
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/model"
	request "github.com/lejianwen/rustdesk-api/v2/http/request/api"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

// Run only with a new, named disposable TimescaleDB database, never a shared
// fixture or deployment database. The existing guard rejects a nonloopback
// database and any preexisting ordinary public table.
func TestAuditFileTextMigrationPreservesHistoricalAndLongUTF8(t *testing.T) {
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_AUDIT_FILE_TEXT_DSN", "rustdesk_audit_file_text")
	requireDisposablePublicTables(t, cfg, 0)
	oldLogger, oldDB := global.Logger, service.DB
	global.Logger = logrus.New()
	global.Logger.SetOutput(io.Discard)
	t.Cleanup(func(){ global.Logger, service.DB = oldLogger, oldDB })
	db, err := openRuntimeDatabase(cfg, global.Logger)
	if err != nil { t.Fatal(err) }
	conn, err := db.DB()
	if err != nil { t.Fatal(err) }
	defer conn.Close()
	service.DB = db
	must := func(result *gorm.DB) {
		t.Helper()
		if result.Error != nil { t.Fatal(result.Error) }
	}
	if err := db.AutoMigrate(databaseMigrationModels...); err != nil { t.Fatal(err) }
	if err := ensureAuditCleanupIndexes(db); err != nil { t.Fatal(err) }
	var alterations []string
	for _, name := range auditFileTextColumns {
		alterations = append(alterations, "ALTER COLUMN " + name + " TYPE varchar(256)")
	}
	must(db.Exec("ALTER TABLE audit_files " + strings.Join(alterations, ", ")))
	legacy := model.AuditFile{
		IdModel: model.IdModel{Id: 701}, ConnId: 11, PeerId: "fixture-target", FromPeer: "fixture-source",
		FromUserId: 503, ToUserId: 504, FromAccount: "fixture-a", ToAccount: "fixture-b",
		Path: strings.Repeat("旧", 256), Info: "historic-json",
		FromName: "旧名字", FromDeviceName: "旧设备一", ToDeviceName: "旧设备二",
	}
	must(db.Create(&legacy))
	must(db.Create(&model.Version{Version: 296}))
	type columnState struct { Name, Type, Nullable, DefaultValue string }
	columns := func() []columnState {
		var result []columnState
		must(db.Raw("SELECT column_name AS name,data_type AS type,is_nullable AS nullable,coalesce(column_default,'') AS default_value FROM information_schema.columns WHERE table_schema='public' AND table_name='audit_files' ORDER BY column_name").Scan(&result))
		return result
	}
	indexes := func() []string {
		var result []string
		must(db.Raw("SELECT indexdef FROM pg_indexes WHERE schemaname='public' AND tablename='audit_files' ORDER BY indexname").Scan(&result))
		return result
	}
	beforeColumns, beforeIndexes := columns(), indexes()
	rollback := errors.New("synthetic rollback sentinel")
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := widenAuditFileTextColumns(tx); err != nil { return err }
		return rollback
	}); !errors.Is(err, rollback) { t.Fatalf("rollback fixture failed: %v", err) }
	if !reflect.DeepEqual(columns(), beforeColumns) { t.Fatal("rolled-back widening changed schema") }
	for pass := 0; pass < 2; pass++ {
		if err := migrateRuntimeDatabase(db); err != nil { t.Fatalf("migration pass %d: %v", pass+1, err) }
		var got model.AuditFile
		var current model.Version
		var count int64
		must(db.Take(&got, legacy.Id))
		must(db.Order("version DESC").Take(&current))
		must(db.Model(&model.Version{}).Count(&count))
		if current.Version != DatabaseVersion || count != 2 { t.Fatal("unexpected migration checkpoint") }
		if got.ConnId != legacy.ConnId || got.PeerId != legacy.PeerId || got.FromPeer != legacy.FromPeer ||
			got.FromUserId != legacy.FromUserId || got.ToUserId != legacy.ToUserId ||
			got.FromAccount != legacy.FromAccount || got.ToAccount != legacy.ToAccount ||
			got.Path != legacy.Path || got.Info != legacy.Info || got.FromName != legacy.FromName ||
			got.FromDeviceName != legacy.FromDeviceName || got.ToDeviceName != legacy.ToDeviceName {
			t.Fatal("historical audit row changed")
		}
		after := columns()
		expected := append([]columnState(nil), beforeColumns...)
		for i := range expected {
			if auditFileTextColumn(expected[i].Name) {
				expected[i].Type = "text"
				// PostgreSQL may express the identical empty default with a new implicit type cast.
				if expected[i].DefaultValue == "''::character varying" { expected[i].DefaultValue = "''::text" }
			}
		}
		// A varchar empty default may retain its original implicit cast even
		// after widening. Treat only those two equivalent literals alike.
		for i := range after {
			if auditFileTextColumn(after[i].Name) && after[i].DefaultValue == "''::character varying" { after[i].DefaultValue = "''::text" }
		}
		if !reflect.DeepEqual(after, expected) { t.Fatal("unexpected file audit column change") }
		if !reflect.DeepEqual(indexes(), beforeIndexes) { t.Fatal("existing file audit index definitions changed") }
	}

	// Exercise normal request conversion and service write with synthetic display
	// fields larger than the historical 256 characters, including Unicode.
	name := strings.Repeat("资料📄", 130)
	path := "/fixture/" + strings.Repeat("目录📄/", 150) + "file.txt"
	info, err := json.Marshal(request.AuditFileInfo{Ip: "192.0.2.1", Name: name, Num: 1})
	if err != nil { t.Fatal(err) }
	form := request.AuditFileForm{Id: "fixture-target", PeerId: "fixture-source", ConnId: 12, Path: path, Info: string(info), IsFile: true}
	event := form.ToAuditFile()
	event.FromUserId, event.ToUserId = 503, 504
	event.FromAccount, event.ToAccount = "fixture-a", "fixture-b"
	event.FromDeviceName, event.ToDeviceName = strings.Repeat("源📄", 150), strings.Repeat("目标📄", 150)
	if err := (&service.AuditService{}).SaveAuditFile(event); err != nil { t.Fatal(err) }
	var got model.AuditFile
	must(db.Take(&got, event.Id))
	if got.Path != path || got.Info != string(info) || got.FromName != name ||
		got.FromDeviceName != event.FromDeviceName || got.ToDeviceName != event.ToDeviceName ||
		got.FromUserId != 503 || got.ToUserId != 504 ||
		got.FromAccount != event.FromAccount || got.ToAccount != event.ToAccount ||
		got.PeerId != form.Id || got.FromPeer != form.PeerId || got.ConnId != 12 {
		t.Fatal("long UTF-8 audit roundtrip changed data")
	}
}
