package main

import (
	"encoding/csv"
	"io"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/http/controller/admin"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/sirupsen/logrus"
)

func TestRuntimeTimescaleAuditExportDateCursor(t *testing.T) {
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_TIMESCALE_AUDIT_EXPORT_DSN", "rustdesk_gate_audit_export")
	requireDisposablePublicTables(t, cfg, 0)
	cfg.Postgresql.TimeZone = "Pacific/Auckland"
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
	must(db.Raw("SELECT current_database(),current_setting('server_version_num')::integer,(SELECT count(*) FROM pg_extension WHERE extname IN ('timescaledb','pg_stat_statements')),to_regclass('public.audit_conns') IS NULL").Row().Scan(&name, &version, &extensions, &absent))
	if name != "rustdesk_gate_audit_export" || version < 180000 || version >= 190000 || extensions != 2 || !absent {
		t.Fatal("fresh exact PG18 fixture required")
	}
	var statCount int64
	must(db.Raw("SELECT count(*) FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database())").Row().Scan(&statCount))
	must(db.AutoMigrate(&model.AuditConn{}))
	must(db.Exec("CREATE INDEX idx_audit_conns_created_at ON public.audit_conns(created_at)").Error)
	// 10,005 normal synthetic audit rows all within the same stored calendar
	// day; a date-only split cannot retrieve them all within a 10k cap.
	must(db.Exec(`INSERT INTO public.audit_conns(id,action,peer_id,from_peer,from_user_id,to_user_id,conn_id,created_at,updated_at)
 SELECT 1000+g,'new','fixture-target','fixture-origin',79,80,g,
 TIMESTAMP '2026-12-15 12:00:00'+(g%60)*INTERVAL '1 second',
 TIMESTAMP '2026-12-15 12:00:00' FROM generate_series(1,10005) g`).Error)
	// Two exact >2^53 IDs near the calendar boundaries. In UTC+08, the
	// first stored midnight belongs to the previous UTC day; conversely
	// the late UTC row belongs to the next UTC+08 day. Keep stored dates.
	east := time.FixedZone("fixture-east", 8*3600)
	const hi uint = 9007199254740993
	const lo uint = 9007199254740992
	for _, r := range []struct {
		id           uint
		at           time.Time
		owner        uint
		peer, action string
	}{
		{hi, time.Date(2026, 12, 15, 0, 0, 0, 0, east), 79, "fixture-target-edge", "new"},
		{lo, time.Date(2026, 12, 15, 23, 59, 59, 0, time.UTC), 79, "fixture-target-edge", "new"},
		{hi + 1, time.Date(2026, 12, 14, 23, 59, 59, 0, east), 79, "fixture-target-edge", "new"},
		{hi + 2, time.Date(2026, 12, 16, 0, 0, 0, 0, east), 79, "fixture-target-edge", "new"},
		{hi + 3, time.Date(2026, 12, 15, 12, 0, 0, 0, east), 81, "fixture-target-edge", "new"},
		{hi + 4, time.Date(2026, 12, 15, 12, 0, 0, 0, east), 79, "fixture-target-edge", "close"},
		{hi + 5, time.Date(2026, 12, 15, 12, 0, 0, 0, east), 79, "fixture-other", "new"},
	} {
		row := model.AuditConn{IdModel: model.IdModel{Id: r.id}, PeerId: r.peer, FromPeer: "fixture-origin", FromUserId: r.owner, ToUserId: 80, Action: r.action, ConnId: int64(r.id)}
		must(db.Create(&row).Error)
		must(db.Model(&row).UpdateColumn("created_at", r.at).Error)
	}
	oldDB, oldSvc, oldMode := service.DB, service.AllService, gin.Mode()
	defer func() { service.DB, service.AllService = oldDB, oldSvc; gin.SetMode(oldMode) }()
	service.DB, service.AllService = db, &service.Service{AuditService: &service.AuditService{}}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	// Recorder only, no listener or external access. This exercises the
	// administrator export implementation but does not alter production auth.
	router.GET("/fixture/export", (&admin.AuditManagement{}).Export)
	base := url.Values{"kind": {"audit_conn"}, "peer_id": {"fixture-target"}, "from_user_id": {"79"}, "action": {"new"}, "from_date": {"2026-12-15"}, "to_date": {"2026-12-15"}}
	request := func(cursor, peer string) *httptest.ResponseRecorder {
		q := url.Values{}
		for k, vs := range base {
			q[k] = append([]string(nil), vs...)
		}
		if cursor != "" {
			q.Set("from_id", cursor)
		}
		if peer != "" {
			q.Set("peer_id", peer)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("GET", "/fixture/export?"+q.Encode(), nil))
		return rec
	}
	read := func(rec *httptest.ResponseRecorder) []uint64 {
		t.Helper()
		if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") {
			t.Fatal("ordinary export did not return CSV")
		}
		rows, err := csv.NewReader(rec.Body).ReadAll()
		must(err)
		if len(rows) == 0 || rows[0][0] != "id" {
			t.Fatal("CSV header missing")
		}
		dateColumn := -1
		for i, k := range rows[0] {
			if k == "created_at" {
				dateColumn = i
			}
		}
		if dateColumn < 0 {
			t.Fatal("CSV created_at missing")
		}
		ids := make([]uint64, 0, len(rows)-1)
		for _, r := range rows[1:] {
			id, e := strconv.ParseUint(r[0], 10, 63)
			must(e)
			ids = append(ids, id)
			if !strings.HasPrefix(r[dateColumn], "2026-12-15") {
				t.Fatal("export changed stored calendar day")
			}
		}
		return ids
	}
	want := []uint64{uint64(hi), uint64(lo)}
	for i := 11005; i >= 1001; i-- {
		want = append(want, uint64(i))
	}
	first := read(request("", ""))
	if len(first) != 10000 || !reflect.DeepEqual(first, want[:10000]) {
		t.Fatal("first page cap/order/combined filters changed")
	}
	second := read(request(strconv.FormatUint(first[len(first)-1], 10), ""))
	if len(second) != 7 || !reflect.DeepEqual(second, want[10000:]) {
		t.Fatal("exclusive cursor lost or duplicated entries")
	}
	third := read(request(strconv.FormatUint(second[len(second)-1], 10), ""))
	if len(third) != 0 {
		t.Fatal("last exclusive page did not terminate")
	}
	exact := read(request(strconv.FormatUint(uint64(hi), 10), "fixture-target-edge"))
	if !reflect.DeepEqual(exact, []uint64{uint64(lo)}) {
		t.Fatal("large signed cursor lost precision")
	}
	for _, invalid := range []string{"0", "9223372036854775808", "not-a-number"} {
		rec := request(invalid, "")
		if strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") {
			t.Fatal("invalid cursor produced CSV")
		}
	}
	t.Log("ordinary CSV exact stored-calendar dates/peer/owner/action: first 10000, second 7, third 0; high-ID cursor exact, invalid range rejected")
}
