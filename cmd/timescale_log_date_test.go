package main

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"sort"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/http/controller/admin"
	"github.com/lejianwen/rustdesk-api/v2/internal/logrange"
	"github.com/lejianwen/rustdesk-api/v2/model"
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
