package service

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Validate the already-existing operator-facing name field only. All fixture
// addresses are inert examples; no server, worker or network feed is started.
func TestNativeRelayDisplayNamePersistence(t *testing.T) {
	dsn := os.Getenv("RUSTDESK_TEST_RELAY_DISPLAY_DSN")
	if dsn == "" {
		t.Skip("isolated native fixture only")
	}
	u, e := url.Parse(dsn)
	if e != nil || u.Scheme != "postgres" || u.Hostname() != "127.0.0.1" || u.Path != "/rustdesk_gate_relay_display" || u.User == nil || u.User.Username() != "rustdesk" || u.RawQuery != "sslmode=disable" {
		t.Fatal("fixture database guard")
	}
	p, e := strconv.Atoi(u.Port())
	if e != nil || p < 1 || p > 65535 {
		t.Fatal("fixture loopback port guard")
	}
	open := func() *gorm.DB {
		t.Helper()
		db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		if e != nil {
			t.Fatal("fixture unavailable")
		}
		var n string
		if e := db.Raw("SELECT current_database()").Scan(&n).Error; e != nil || n != "rustdesk_gate_relay_display" {
			t.Fatal("incorrect fixture database")
		}
		return db
	}
	closeDB := func(db *gorm.DB) {
		t.Helper()
		c, e := db.DB()
		if e != nil {
			t.Fatal(e)
		}
		if e = c.Close(); e != nil {
			t.Fatal(e)
		}
	}
	old := DB
	defer func() { DB = old }()
	one := open()
	defer func() {
		if DB == one {
			closeDB(one)
		}
	}()
	DB = one
	var n int64
	if e := DB.Raw("SELECT count(*) FROM pg_extension WHERE extname='timescaledb'").Scan(&n).Error; e != nil || n != 1 {
		t.Fatal("native TimescaleDB required")
	}
	if e := DB.Raw("SELECT count(*) FROM information_schema.tables WHERE table_schema='public' AND table_name='relay_nodes'").Scan(&n).Error; e != nil || n != 0 {
		t.Fatal("fresh fixture required")
	}
	if e := DB.AutoMigrate(&model.RelayNode{}); e != nil {
		t.Fatal(e)
	}
	// Seed one inert synthetic record. Only Name is ever changed below.
	initial := model.RelayNode{Name: "旧显示名", Address: "synthetic-display.example.test", Priority: 100, Enabled: true}
	if e := DB.Create(&initial).Error; e != nil {
		t.Fatal(e)
	}
	feed := func() string {
		t.Helper()
		rows, e := EnabledRelayNodes()
		if e != nil || len(rows) != 1 {
			t.Fatal("synthetic configuration projection unavailable")
		}
		b, e := json.Marshal(rows)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	originalFeed := feed()
	assertStored := func(expected string) {
		t.Helper()
		rows, total, e := ListRelayNodes(1, 20)
		if e != nil || total != 1 || len(rows) != 1 {
			t.Fatal("synthetic row count changed")
		}
		r := rows[0]
		if r.Id != initial.Id || r.Name != expected || r.Address != initial.Address || r.Priority != initial.Priority || r.Enabled != initial.Enabled || r.Countries != initial.Countries || r.Subnets != initial.Subnets {
			t.Fatal("unexpected non-display change or display name not persisted")
		}
		if feed() != originalFeed {
			t.Fatal("non-display projection changed")
		}
	}
	assertStored("旧显示名")
	renamed := initial
	renamed.Name = "  普通新显示名  "
	if e := SaveRelayNode(&renamed); e != nil {
		t.Fatal(e)
	}
	assertStored("普通新显示名")
	if e := SaveRelayNode(&renamed); e != nil {
		t.Fatal(e)
	}
	assertStored("普通新显示名")
	bad := renamed
	bad.Name = strings.Repeat("名", 101)
	if e := SaveRelayNode(&bad); e == nil {
		t.Fatal("oversized display name unexpectedly accepted")
	}
	assertStored("普通新显示名")
	// Model a normal canceled database operation, not a change in authority.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	DB = one.WithContext(ctx)
	failed := renamed
	failed.Name = "未提交的新名称"
	failure := SaveRelayNode(&failed)
	DB = one
	if failure == nil {
		t.Fatal("canceled save unexpectedly succeeded")
	}
	assertStored("普通新显示名")
	closeDB(one)
	DB = nil
	two := open()
	DB = two
	defer closeDB(two)
	assertStored("普通新显示名")
	t.Log("Existing ordinary display name: normalized and persisted after reopened database connection; repeat save retains one row; validation and canceled DB save retained old name; non-display configuration projection byte-identical. No server or external connection started.")
}
