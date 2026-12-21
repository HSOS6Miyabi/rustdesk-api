package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/http/controller/admin"
	"github.com/lejianwen/rustdesk-api/v2/internal/logrange"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/model/custom_types"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

func TestRuntimeTimescaleLogDateRangeHTTPAndQueryCost(t *testing.T) {
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_TIMESCALE_LOG_DATE_DSN", "rustdesk_gate_log_dates")
	requireDisposablePublicTables(t, cfg, 0)
	cfg.Postgresql.TimeZone = "Pacific/Auckland"
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	db, err := openRuntimeDatabase(cfg, logger)
	if err != nil {
		t.Fatal("isolated native PostgreSQL fixture could not be opened")
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.AutoMigrate(&model.AuditOperation{}))
	must(db.Exec("CREATE INDEX idx_audit_operations_created_at ON audit_operations (created_at)").Error)
	must(db.Exec(`INSERT INTO audit_operations (user_id, account, method, path, client_ip, user_agent,http_status,success,created_at,updated_at)
 SELECT 1+(g%16),'fixture','POST','/test','192.0.2.1','synthetic',200,true,
 TIMESTAMP '2024-01-01'+(g%730)*INTERVAL '1 day', TIMESTAMP '2024-01-01'
 FROM generate_series(1,50000) g`).Error)
	address := time.FixedZone("fixture-east", 8*3600)
	// First and second rows can represent different UTC days, but historical
	// audit time is a wall-clock timestamp. Preserve the chosen stored dates.
	dates := []struct {
		at    time.Time
		owner uint
	}{
		{time.Date(2026, 12, 15, 0, 1, 0, 0, address), 971},
		{time.Date(2026, 12, 15, 23, 59, 0, 0, time.UTC), 971},
		{time.Date(2026, 12, 16, 0, 0, 0, 0, address), 971},
		{time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC), 972},
	}
	ids := []uint{}
	for _, x := range dates {
		row := model.AuditOperation{UserId: x.owner, Method: "POST", Path: "/synthetic"}
		must(db.Create(&row).Error)
		must(db.Model(&row).Update("created_at", x.at).Error)
		ids = append(ids, row.Id)
	}
	must(db.Exec("ANALYZE audit_operations").Error)
	beforeDB, beforeSvc := service.DB, service.AllService
	service.DB, service.AllService = db, &service.Service{AuditService: &service.AuditService{}}
	t.Cleanup(func() { service.DB, service.AllService = beforeDB, beforeSvc })
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/log-ranges", (&admin.AuditManagement{}).Operations)
	test := httptest.NewServer(router)
	defer test.Close()
	client := test.Client()
	client.Timeout = 2 * time.Second
	elapsed := func(sub string) (time.Duration, []uint, int) {
		t.Helper()
		before := time.Now()
		r, err := client.Get(test.URL + "/log-ranges?" + sub)
		must(err)
		defer r.Body.Close()
		if r.StatusCode != 200 {
			t.Fatal(r.Status)
		}
		var envelope struct {
			Code int
			Data struct {
				List  []model.AuditOperation
				Total int
			}
		}
		must(json.NewDecoder(r.Body).Decode(&envelope))
		if envelope.Code != 0 {
			t.Fatal("request failed")
		}
		keys := make([]uint, 0, len(envelope.Data.List))
		for _, item := range envelope.Data.List {
			keys = append(keys, item.Id)
		}
		return time.Since(before), keys, envelope.Data.Total
	}
	query := "page=1&page_size=20&sort_by=id&sort_dir=desc&user_id=971&method=POST&from_date=2026-12-15&to_date=2026-12-15"
	first, got, total := elapsed(query)
	if total != 2 || len(got) != 2 || got[0] != ids[1] || got[1] != ids[0] {
		t.Fatalf("stored-calendar date or combined owner/method/sort changed: %d %v", total, got)
	}
	statsBefore := nativeAuditLogStats(t, db)
	warm := make([]time.Duration, 80)
	for i := range warm {
		warm[i], _, _ = elapsed("page=1&page_size=20&sort_by=id&sort_dir=desc&user_id=7&method=POST&from_date=2025-10-01&to_date=2025-11-01")
	}
	sort.Slice(warm, func(i, j int) bool { return warm[i] < warm[j] })
	statsAfter := nativeAuditLogStats(t, db)
	if statsAfter.Calls-statsBefore.Calls < 160 {
		t.Fatalf("expected count and page SQL per request, %d observed", statsAfter.Calls-statsBefore.Calls)
	}
	r, _ := logrange.Parse("2025-11-01", "2025-11-01")
	var plan []byte
	must(db.Raw(`EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)
 SELECT * FROM audit_operations WHERE created_at >= ? AND created_at < ? AND user_id = ? AND method = ? ORDER BY id DESC LIMIT 20`, r.From, r.To, 7, "POST").Row().Scan(&plan))
	var shape []struct {
		Plan struct {
			NodeType   string `json:"Node Type"`
			SharedHit  int    `json:"Shared Hit Blocks"`
			SharedRead int    `json:"Shared Read Blocks"`
		}
	}
	must(json.Unmarshal(plan, &shape))
	if len(shape) != 1 {
		t.Fatal("native query plan missing")
	}
	t.Logf("native Timescale 50k synthetic logs; first-use %.3fms (not cold OS cache), warm HTTP p50 %.3fms p95 %.3fms; isolated pg_stat calls=%d exec_ms=%.3f hits=%d reads=%d; plan %s hit=%d read=%d",
		float64(first.Microseconds())/1000, float64(warm[39].Microseconds())/1000, float64(warm[75].Microseconds())/1000,
		statsAfter.Calls-statsBefore.Calls, statsAfter.Exec-statsBefore.Exec, statsAfter.Hit-statsBefore.Hit, statsAfter.Read-statsBefore.Read,
		shape[0].Plan.NodeType, shape[0].Plan.SharedHit, shape[0].Plan.SharedRead)
	t.Run("settings_cursor_same_day", func(st *testing.T) { testSettingsLogCursorNative(st, db) })
}

type auditLogQueryStats struct {
	Calls, Hit, Read int64
	Exec             float64
}

func nativeAuditLogStats(t *testing.T, db *gorm.DB) (result auditLogQueryStats) {
	t.Helper()
	err := db.Raw(`SELECT COALESCE(SUM(calls),0),COALESCE(SUM(shared_blks_hit),0),COALESCE(SUM(shared_blks_read),0),COALESCE(SUM(total_exec_time),0)
 FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database())
 AND query LIKE 'SELECT%' AND query LIKE '%"audit_operations"%' AND query LIKE '%"audit_operations"."created_at"%'`).Row().Scan(&result.Calls, &result.Hit, &result.Read, &result.Exec)
	if err != nil {
		t.Fatal("isolated pg_stat_statements query failed")
	}
	return
}

// The existing disposable Timescale gate also verifies the small settings log
// keyset dataset under its non-UTC PostgreSQL session; no production DB is used.
func testSettingsLogCursorNative(t *testing.T, db *gorm.DB) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.AutoMigrate(&model.SystemSettingHistory{}, &model.PushEventOutbox{}, &model.NotificationEventOutbox{}))
	from := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 0, 1)
	mid := from.Add(12 * time.Hour)
	bounds, err := logrange.Parse("2026-12-15", "2026-12-15")
	must(err)
	var wide uint64 = 9007199254741000
	base := uint(wide)
	if uint64(base) != wide {
		base = 100
	}
	for i := uint(1); i <= 18; i++ {
		when := mid
		if i == 1 {
			when = from
		} else if i == 18 {
			when = to.Add(-time.Second)
		}
		must(db.Create(&model.SystemSettingHistory{ID: base + i, ActorID: 1, SettingKey: "fixture", Storage: "application", ChangedAt: when}).Error)
	}
	for i, when := range []time.Time{from.Add(-time.Second), to} {
		must(db.Create(&model.SystemSettingHistory{ID: base + 100 + uint(i), ActorID: 1, SettingKey: "outside", Storage: "application", ChangedAt: when}).Error)
	}
	for i := uint(1); i <= 33; i++ {
		when := mid
		if i == 1 {
			when = from
		} else if i == 33 {
			when = to.Add(-time.Second)
		}
		row := model.PushEventOutbox{IdModel: model.IdModel{Id: base + i}, Status: "failed", Payload: "fixture private field", LastError: "synthetic", TimeModel: model.TimeModel{CreatedAt: custom_types.AutoTime(when)}}
		must(db.Create(&row).Error)
	}
	must(db.Create(&model.PushEventOutbox{IdModel: model.IdModel{Id: base + 200}, Status: "pending", Payload: "fixture", TimeModel: model.TimeModel{CreatedAt: custom_types.AutoTime(mid)}}).Error)
	for i, when := range []time.Time{from.Add(-time.Second), to} {
		must(db.Create(&model.PushEventOutbox{IdModel: model.IdModel{Id: base + 210 + uint(i)}, Status: "failed", Payload: "outside", TimeModel: model.TimeModel{CreatedAt: custom_types.AutoTime(when)}}).Error)
	}
	for i := uint(1); i <= 2; i++ {
		must(db.Create(&model.NotificationEventOutbox{IdModel: model.IdModel{Id: base + i}, Status: "failed", Event: "fixture", Reference: "fixture internal context", Description: "fixture internal context", TimeModel: model.TimeModel{CreatedAt: custom_types.AutoTime(mid)}}).Error)
	}
	ctx := context.Background()
	full, err := service.ListSettingHistoryInRange(100, bounds)
	must(err)
	if len(full) != 18 {
		t.Fatalf("existing stored date history range expected 18 got %d", len(full))
	}
	first, err := service.ListSettingHistoryCursor(ctx, logrange.CursorPage{Size: 15}, bounds)
	must(err)
	if first.Total != 18 || len(first.List) != 15 || !first.HasMore || first.NextBeforeID != strconv.FormatUint(uint64(base+4), 10) {
		t.Fatalf("bad history page: %+v", first)
	}
	before, err := strconv.ParseUint(first.NextBeforeID, 10, 63)
	must(err)
	last, err := service.ListSettingHistoryCursor(ctx, logrange.CursorPage{Size: 15, BeforeID: before}, bounds)
	must(err)
	if last.Total != 18 || len(last.List) != 3 || last.HasMore || last.NextBeforeID != "" {
		t.Fatalf("bad history last page: %+v", last)
	}
	for i, row := range append(first.List, last.List...) {
		if row.ID != full[i].ID {
			t.Fatalf("history cursor changed legacy order/coverage: %v", row.ID)
		}
	}
	fullOut, err := service.FailedOutboxEntriesInRange("push", 100, bounds)
	must(err)
	legacy := fullOut.([]model.PushEventOutbox)
	if len(legacy) != 33 {
		t.Fatalf("legacy filtered outbox expected 33 got %d", len(legacy))
	}
	read := func(before uint64) service.SettingsLogCursorPage[model.PushEventOutbox] {
		v, err := service.FailedOutboxEntriesCursor(ctx, "push", logrange.CursorPage{Size: 30, BeforeID: before}, bounds)
		must(err)
		return v.(service.SettingsLogCursorPage[model.PushEventOutbox])
	}
	a := read(0)
	if a.Total != 33 || len(a.List) != 30 || !a.HasMore || a.NextBeforeID != strconv.FormatUint(uint64(base+4), 10) {
		t.Fatalf("bad first outbox page: %+v", a)
	}
	before, err = strconv.ParseUint(a.NextBeforeID, 10, 63)
	must(err)
	b := read(before)
	if b.Total != 33 || len(b.List) != 3 || b.HasMore || b.NextBeforeID != "" {
		t.Fatalf("bad last outbox page: %+v", b)
	}
	for i, row := range append(a.List, b.List...) {
		if row.Id != legacy[i].Id || row.Status != "failed" || row.Payload != "" {
			t.Fatalf("outbox coverage or projection changed: %v", row.Id)
		}
	}
	nv, err := service.FailedOutboxEntriesCursor(ctx, "notification", logrange.CursorPage{Size: 30}, bounds)
	must(err)
	notification := nv.(service.SettingsLogCursorPage[model.NotificationEventOutbox])
	if notification.Total != 2 || len(notification.List) != 2 || notification.List[0].Reference != "" || notification.List[0].Description != "" || notification.HasMore {
		t.Fatalf("notification category bleed: %+v", notification)
	}
	t.Log("isolated native PostgreSQL: history 18 and failed outbox 33 same stored day fully traversed, exact total, stable order and string cursor, legacy range parity, no internal fields exposed")
}
