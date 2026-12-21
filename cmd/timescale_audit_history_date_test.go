package main

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/http/controller/admin"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/model/custom_types"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/sirupsen/logrus"
)

func TestRuntimeTimescaleAuditHistoryDatePages(t *testing.T) {
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_TIMESCALE_AUDIT_HISTORY_DSN", "rustdesk_gate_audit_history")
	requireDisposablePublicTables(t, cfg, 0)
	cfg.Postgresql.TimeZone = "UTC"
	log := logrus.New()
	log.SetOutput(io.Discard)
	db, err := openRuntimeDatabase(cfg, log)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(err)
	conn, err := db.DB()
	must(err)
	defer conn.Close()
	var name string
	var version, extensions int
	var absent bool
	must(db.Raw("SELECT current_database(),current_setting('server_version_num')::integer,(SELECT count(*) FROM pg_extension WHERE extname IN ('timescaledb','pg_stat_statements')),to_regclass('public.audit_conns') IS NULL AND to_regclass('public.audit_files') IS NULL AND to_regclass('public.peers') IS NULL AND to_regclass('public.users') IS NULL").Row().Scan(&name, &version, &extensions, &absent))
	if name != "rustdesk_gate_audit_history" || version < 180000 || version >= 190000 || extensions != 2 || !absent {
		t.Fatal("require fresh exact PG18 TimescaleDB fixture")
	}
	var statEntries int64
	must(db.Raw("SELECT count(*) FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database())").Row().Scan(&statEntries))
	must(db.AutoMigrate(&model.User{}, &model.Peer{}, &model.AuditConn{}, &model.AuditFile{}))
	must(db.Exec("CREATE INDEX idx_audit_conns_created_at ON public.audit_conns (created_at)").Error)
	must(db.Exec("CREATE INDEX idx_audit_files_created_at ON public.audit_files (created_at)").Error)
	for i, username := range []string{"fixture-owner-a", "fixture-owner-b", "fixture-owner-c"} {
		u := model.User{IdModel: model.IdModel{Id: uint(i + 1)}, Username: username, Status: model.COMMON_STATUS_ENABLE}
		must(db.Create(&u).Error)
	}
	for _, p := range []model.Peer{
		{Id: "fixture-a", UserId: 1, Hostname: "fixture-a"},
		{Id: "fixture-a2", UserId: 1, Hostname: "fixture-a2"},
		{Id: "fixture-b", UserId: 2, Hostname: "fixture-b"},
		{Id: "fixture-c", UserId: 3, Hostname: "fixture-c"},
	} {
		p.Uuid = p.Id
		must(db.Create(&p).Error)
	}
	// Same ordinary synthetic history in both tables: recorded ownership,
	// legacy unknown participant IDs, same-account traffic, and date edges.
	// Each peer occurs once. No actual device, credentials or network.
	for _, r := range []struct {
		id           uint
		day, second  int
		from, to     uint
		source, dest string
	}{
		{101, 14, 86399, 1, 2, "fixture-a", "fixture-b"},
		{102, 15, 0, 1, 2, "fixture-a", "fixture-b"},
		{103, 15, 1, 2, 1, "fixture-b", "fixture-a"},
		{104, 15, 1, 0, 2, "fixture-a", "fixture-b"},
		{105, 15, 1, 2, 0, "fixture-b", "fixture-a"},
		{106, 15, 300, 1, 1, "fixture-a", "fixture-a2"},
		{107, 15, 300, 0, 0, "fixture-a", "fixture-a2"},
		{108, 15, 301, 2, 3, "fixture-b", "fixture-c"},
		{109, 15, 86399, 1, 3, "fixture-b", "fixture-c"}, // historical recorded owner before an ordinary reassignment
		{110, 16, 0, 1, 2, "fixture-a", "fixture-b"},
	} {
		at := custom_types.AutoTime(time.Date(2025, 12, r.day, 0, 0, 0, 0, time.UTC).Add(time.Duration(r.second) * time.Second))
		tm := model.TimeModel{CreatedAt: at, UpdatedAt: at}
		a := model.AuditConn{IdModel: model.IdModel{Id: r.id}, TimeModel: tm, ConnId: int64(r.id), Action: model.AuditActionNew, FromPeer: r.source, PeerId: r.dest, FromUserId: r.from, ToUserId: r.to}
		b := model.AuditFile{IdModel: model.IdModel{Id: r.id}, TimeModel: tm, ConnId: int64(r.id), FromPeer: r.source, PeerId: r.dest, FromUserId: r.from, ToUserId: r.to, IsFile: true, Num: 1, Path: "fixture.txt"}
		must(db.Create(&a).Error)
		must(db.Create(&b).Error)
	}
	oldDB, oldSvc, oldMode := service.DB, service.AllService, gin.Mode()
	defer func() { service.DB, service.AllService = oldDB, oldSvc; gin.SetMode(oldMode) }()
	service.DB, service.AllService = db, &service.Service{AuditService: &service.AuditService{}, UserService: &service.UserService{}}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	// Test-only context for a single ordinary synthetic account, no listener.
	router.GET("/fixture/personal/connections", func(c *gin.Context) {
		c.Set("curUser", &model.User{IdModel: model.IdModel{Id: 1}})
		(&admin.MyAudit{}).Connections(c)
	})
	router.GET("/fixture/personal/files", func(c *gin.Context) {
		c.Set("curUser", &model.User{IdModel: model.IdModel{Id: 1}})
		(&admin.MyAudit{}).Files(c)
	})
	router.GET("/fixture/admin/connections", (&admin.Audit{}).ConnList)
	router.GET("/fixture/admin/files", (&admin.Audit{}).FileList)
	type row struct {
		Id        uint   `json:"id"`
		Direction string `json:"direction"`
	}
	type check struct {
		path, query string
		total       int
		ids         []uint
		directions  []string
	}
	const day = "from_date=2025-12-15&to_date=2025-12-15&sort_by=id&sort_dir=desc"
	checks := []check{
		{"personal", day + "&page=1&page_size=3", 7, []uint{109, 107, 106}, []string{"outgoing", "both", "both"}},
		{"personal", day + "&page=2&page_size=3", 7, []uint{105, 104, 103}, []string{"incoming", "outgoing", "incoming"}},
		{"personal", day + "&page=3&page_size=3", 7, []uint{102}, []string{"outgoing"}},
		{"personal", day + "&page=4&page_size=3", 7, []uint{}, []string{}},
		{"personal", "from_date=2025-12-15&page=1&page_size=20", 8, []uint{110, 109, 107, 106, 105, 104, 103, 102}, nil},
		{"personal", "to_date=2025-12-15&page=1&page_size=20", 8, []uint{109, 107, 106, 105, 104, 103, 102, 101}, nil},
		{"admin", day + "&page=1&page_size=3", 8, []uint{109, 108, 107}, nil},
		{"admin", day + "&page=2&page_size=3", 8, []uint{106, 105, 104}, nil},
		{"admin", day + "&page=3&page_size=3", 8, []uint{103, 102}, nil},
		{"admin", day + "&peer_id=fixture-a&page=1&page_size=20", 4, []uint{107, 106, 105, 103}, nil},
		{"admin", day + "&peer_id=fixture-a&from_peer=fixture-b&page=1&page_size=20", 2, []uint{105, 103}, nil},
	}
	// Validate index-only changes preserve exact business results. These tiny
	// correctness cases are not intended as a performance benchmark.
	checkAll := func(label string) {
		t.Helper()
		for _, kind := range []string{"connections", "files"} {
			for _, q := range checks {
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, httptest.NewRequest("GET", "/fixture/"+q.path+"/"+kind+"?"+q.query, nil))
				var res struct {
					Code int `json:"code"`
					Data struct {
						Total int   `json:"total"`
						List  []row `json:"list"`
					} `json:"data"`
				}
				must(json.Unmarshal(rec.Body.Bytes(), &res))
				got := []uint{}
				directions := []string{}
				for _, r := range res.Data.List {
					got = append(got, r.Id)
					directions = append(directions, r.Direction)
				}
				if rec.Code != 200 || res.Code != 0 || res.Data.Total != q.total || !reflect.DeepEqual(got, q.ids) || (q.directions != nil && !reflect.DeepEqual(directions, q.directions)) {
					t.Fatalf("%s %s/%s: code=%d total=%d ids=%v direction=%v", label, q.path, kind, res.Code, res.Data.Total, got, directions)
				}
			}
		}
		// Enrichment fills missing display fields only; durable recorded ID
		// values must remain unchanged for every seed row after each arm.
		for _, table := range []string{"audit_conns", "audit_files"} {
			var count int64
			must(db.Table(table).Where("id IN ? AND (from_user_id=0 OR to_user_id=0)", []uint{104, 105, 107}).Count(&count).Error)
			if count != 3 {
				t.Fatal("legacy source record was changed during listing")
			}
			var both int64
			must(db.Table(table).Where("id=107 AND from_user_id=0 AND to_user_id=0").Count(&both).Error)
			if both != 1 {
				t.Fatal("legacy same-account source record was changed")
			}
			var historical int64
			must(db.Table(table).Where("id=109 AND from_user_id=1 AND to_user_id=3").Count(&historical).Error)
			if historical != 1 {
				t.Fatal("recorded historical participant was changed")
			}
		}
	}
	checkAll("baseline")
	// B: explicitly recorded participants and date. Leave legacy branches
	// and their existing indexes alone. C: narrower legacy-only alternatives.
	// No claim that either candidate wins; drop candidate indexes after each.
	for _, arm := range []struct {
		label   string
		columns []string
		where   []string
	}{
		{"recorded-time", []string{"from_user_id,created_at", "to_user_id,created_at"}, []string{"", ""}},
		{"legacy-time", []string{"from_peer,created_at", "peer_id,created_at"}, []string{" WHERE from_user_id=0", " WHERE to_user_id=0"}},
	} {
		for _, table := range []string{"audit_conns", "audit_files"} {
			for i, column := range arm.columns {
				name := "idx_fixture_" + table + "_" + []string{"a", "b"}[i]
				must(db.Exec("CREATE INDEX " + name + " ON public." + table + " (" + column + ")" + arm.where[i]).Error)
			}
		}
		checkAll(arm.label)
		for _, table := range []string{"audit_conns", "audit_files"} {
			for _, suffix := range []string{"a", "b"} {
				must(db.Exec("DROP INDEX public.idx_fixture_" + table + "_" + suffix).Error)
			}
		}
	}
	checkAll("reverted")
}
