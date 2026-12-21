package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/internal/logrange"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type loginIndexRead struct {
	name          string
	uid           uint
	own           bool
	from, through string
	page          uint
}

type loginIndexStats struct {
	Calls    int64
	Rows     int64
	ExecMS   float64
	WALBytes float64
}

func TestSyntheticTimescaleLoginDateIndexABBA(t *testing.T) {
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_LOGIN_DATE_INDEX_DSN", "rustdesk_gate_login_date_index")
	requireDisposablePublicTables(t, cfg, 0)
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	db, err := openRuntimeDatabase(cfg, logger)
	if err != nil {
		t.Fatal("isolated Timescale fixture open failed")
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)
	old := service.DB
	service.DB = db
	defer func() { service.DB = old }()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var extensions int
	must(db.Raw("SELECT count(*) FROM pg_extension WHERE extname IN ('timescaledb','pg_stat_statements')").Scan(&extensions).Error)
	if extensions != 2 {
		t.Fatal("required fixture extensions missing")
	}
	var database string
	must(db.Raw("SELECT current_database()").Scan(&database).Error)
	if database != "rustdesk_gate_login_date_index" {
		t.Fatal("wrong fixture")
	}
	var preload string
	must(db.Raw("SHOW shared_preload_libraries").Scan(&preload).Error)
	if !strings.Contains(preload, "pg_stat_statements") {
		t.Fatal("PGSTAT not preloaded")
	}
	reset := func() { must(db.Exec("SELECT pg_stat_statements_reset()").Error) }
	stats := func() loginIndexStats {
		var v loginIndexStats
		must(db.Raw("SELECT COALESCE(sum(calls),0)::bigint AS calls, COALESCE(sum(rows),0)::bigint AS rows, COALESCE(sum(total_exec_time),0) AS exec_ms, COALESCE(sum(wal_bytes),0)::float8 AS wal_bytes FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND query ILIKE '%login_logs%'").Scan(&v).Error)
		if v.Calls == 0 {
			t.Fatal("no actual PGSTAT login query calls")
		}
		return v
	}
	lsn := func() string {
		var v string
		must(db.Raw("SELECT pg_current_wal_insert_lsn()::text").Scan(&v).Error)
		return v
	}
	wal := func(before, after string) int64 {
		var v int64
		must(db.Raw("SELECT pg_wal_lsn_diff(?::pg_lsn,?::pg_lsn)::bigint", after, before).Scan(&v).Error)
		return v
	}
	size := func() (int64, int64) {
		var a, b int64
		must(db.Raw("SELECT pg_relation_size('login_logs')").Scan(&a).Error)
		must(db.Raw("SELECT pg_indexes_size('login_logs')").Scan(&b).Error)
		return a, b
	}
	percentiles := func(samples []float64) (float64, float64) {
		sort.Float64s(samples)
		return samples[len(samples)/2], samples[(len(samples)*95+99)/100-1]
	}
	cases := []loginIndexRead{
		{"hot-personal-narrow", 1, true, "2024-07-01", "2024-07-07", 1},
		{"hot-personal-narrow-page2", 1, true, "2024-07-01", "2024-07-07", 2},
		{"hot-admin-narrow", 1, false, "2024-07-01", "2024-07-07", 1},
		{"hot-personal-broad", 1, true, "2024-01-01", "2025-12-30", 1},
		{"hot-personal-default", 1, true, "", "", 1},
		{"uniform-personal-narrow", 3, true, "2024-07-01", "2024-07-07", 1},
		{"uniform-admin-default", 3, false, "", "", 1},
		{"admin-global-narrow", 0, false, "2024-07-01", "2024-07-07", 1},
		{"hot-personal-one-sided", 1, true, "2025-10-01", "", 1},
	}
	svc := &service.LoginLogService{}
	read := func(c loginIndexRead) *model.LoginLogList {
		bounds, e := logrange.Parse(c.from, c.through)
		must(e)
		r, e := svc.List(c.page, 25, func(tx *gorm.DB) {
			service.ApplyLogDateRange(tx, bounds)
			if c.own {
				tx.Where("user_id = ? and is_deleted = ?", c.uid, model.IsDeletedNo)
			} else if c.uid != 0 {
				tx.Where("user_id = ?", c.uid)
			}
			tx.Order("id desc")
		}, "", "")
		must(e)
		return r
	}
	for _, rows := range []int{20000, 500000} {
		reference := map[string][32]byte{}
		for arm, candidate := range []bool{false, true, true, false} {
			// Created from the exact source model with the existing retention index,
			// solely inside the guarded empty, disposable test database.
			must(db.Exec("DROP TABLE IF EXISTS login_logs").Error)
			must(db.AutoMigrate(&model.LoginLog{}))
			must(db.Exec("CREATE INDEX idx_login_logs_created_at ON login_logs (created_at)").Error)
			if candidate {
				must(db.Exec("CREATE INDEX idx_fixture_login_user_created_at ON login_logs(user_id,created_at)").Error)
			}
			must(db.Exec(`INSERT INTO login_logs(user_id,client,device_id,uuid,ip,type,platform,user_token_id,is_deleted,created_at,updated_at)
     SELECT CASE WHEN g%4=0 THEN 1 ELSE 2+((g*17+g/1009)%1000) END,
       'webclient','synthetic','synthetic','192.0.2.1','account','linux',
       1+(g%4096),CASE WHEN g%11=0 THEN 1 ELSE 0 END,
       TIMESTAMP '2024-01-01'+((g*37)%730)*INTERVAL '1 day',
       TIMESTAMP '2024-01-01'+((g*37)%730)*INTERVAL '1 day'
     FROM generate_series(1,?) g ORDER BY g`, rows).Error)
			must(db.Exec("VACUUM (ANALYZE) login_logs").Error)
			tableBytes, indexBytes := size()
			kind := "A"
			if candidate {
				kind = "B"
			}
			t.Logf("scale=%d arm=%d variant=%s seeded-table=%d seeded-index=%d", rows, arm+1, kind, tableBytes, indexBytes)
			// Exact original GORM count, page, default ID DESC and owner/hidden rules.
			for _, c := range cases {
				got := read(c)
				enc, e := json.Marshal(got)
				must(e)
				digest := sha256.Sum256(enc)
				if arm == 0 {
					reference[c.name] = digest
				} else if !reflect.DeepEqual(digest, reference[c.name]) {
					t.Fatalf("result mismatch at scale=%d arm=%d case=%s", rows, arm+1, c.name)
				}
				for _, r := range got.LoginLogs {
					if c.uid != 0 && r.UserId != c.uid {
						t.Fatal("owner fixture mismatch")
					}
					if c.own && r.IsDeleted != model.IsDeletedNo {
						t.Fatal("hidden fixture mismatch")
					}
				}
				for i := 1; i < len(got.LoginLogs); i++ {
					if got.LoginLogs[i-1].Id <= got.LoginLogs[i].Id {
						t.Fatal("default id ordering changed")
					}
				}
				for i := 0; i < 3; i++ {
					read(c)
				}
				reset()
				samples := make([]float64, 0, 30)
				for i := 0; i < 30; i++ {
					start := time.Now()
					read(c)
					samples = append(samples, float64(time.Since(start).Microseconds())/1000)
				}
				p50, p95 := percentiles(samples)
				s := stats()
				if s.Calls != 60 {
					t.Fatalf("expected exact count+page calls=60, got %d case=%s", s.Calls, c.name)
				}
				t.Logf("READ scale=%d arm=%d variant=%s case=%s total=%d page=%d p50_ms=%.6f p95_ms=%.6f pg_calls=%d pg_rows=%d pg_exec_ms=%.6f pg_wal_bytes=%.0f", rows, arm+1, kind, c.name, got.Total, len(got.LoginLogs), p50, p95, s.Calls, s.Rows, s.ExecMS, s.WALBytes)
			}
			// Measure actual ordinary insert and explicit existing hide operation separately.
			for _, op := range []string{"insert", "hide"} {
				reset()
				before := lsn()
				samples := make([]float64, 0, 600)
				for i := 1; i <= 600; i++ {
					start := time.Now()
					if op == "insert" {
						uid := uint(2 + (i % 1000))
						if i%4 == 0 {
							uid = 1
						}
						must(svc.Create(&model.LoginLog{UserId: uid, Client: "webclient", DeviceId: "synthetic", Uuid: "synthetic", Ip: "192.0.2.1", Type: "account", Platform: "linux", UserTokenId: uint(1 + i%4096)}))
					} else {
						must(svc.BatchSoftDelete(1, []uint{uint(i * 4)}))
					}
					samples = append(samples, float64(time.Since(start).Microseconds())/1000)
				}
				after := lsn()
				s := stats()
				p50, p95 := percentiles(samples)
				if s.Calls != 600 {
					t.Fatalf("expected 600 normal writes, got %d", s.Calls)
				}
				t.Logf("WRITE scale=%d arm=%d variant=%s op=%s p50_ms=%.6f p95_ms=%.6f pg_calls=%d pg_rows=%d pg_exec_ms=%.6f pg_wal_bytes=%.0f cluster_wal_bytes=%d", rows, arm+1, kind, op, p50, p95, s.Calls, s.Rows, s.ExecMS, s.WALBytes, wal(before, after))
			}
			tableAfter, indexAfter := size()
			t.Logf("SIZE scale=%d arm=%d variant=%s table_after=%d index_after=%d", rows, arm+1, kind, tableAfter, indexAfter)
		}
	}
	fmt.Println("ABBA real TimescaleDB fixture: exact result parity and measurement complete; no automatic performance acceptance")
}
