package main

// Native-only benchmark for the login-log query, independent of application
// migrations. This test owns its one table in an explicitly disposable
// loopback database. Never configure its DSN for an application database.
import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/http/controller/admin"
	"github.com/lejianwen/rustdesk-api/v2/http/controller/admin/my"
	"github.com/lejianwen/rustdesk-api/v2/internal/logrange"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/model/custom_types"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

const loginIdxRows = 240000
const loginIdxDay = 1440

var loginIdxStart = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

type loginIdxRow struct {
	id, user, deleted, minute int
}
type loginIdxQuery struct {
	path  string
	total int
	ids   []uint
}
type loginIdxDBStats struct {
	calls, hits, reads, wal int64
	execMS                  float64
}

func loginIdxFixture() []loginIdxRow {
	r := rand.New(rand.NewSource(164296))
	rows := make([]loginIdxRow, 0, loginIdxRows+4)
	for id := 1; id <= loginIdxRows; id++ {
		tier := r.Intn(100)
		uid := 0
		switch {
		case tier < 60:
			uid = 1 + r.Intn(8)
		case tier < 90:
			uid = 9 + r.Intn(72)
		default:
			uid = 81 + r.Intn(1920)
		}
		day := 0
		if r.Intn(100) < 65 {
			day = 275 + r.Intn(90)
		} else {
			day = r.Intn(275)
		}
		minute := day*loginIdxDay + r.Intn(loginIdxDay)
		delRate := 3
		if uid <= 8 {
			delRate = 15
		}
		deleted := 0
		if r.Intn(100) < delRate {
			deleted = 1
		}
		rows = append(rows, loginIdxRow{id, uid, deleted, minute})
	}
	return append(rows,
		loginIdxRow{loginIdxRows + 1, 1, 0, 300 * loginIdxDay},
		loginIdxRow{loginIdxRows + 2, 1, 0, 301 * loginIdxDay},
		loginIdxRow{loginIdxRows + 3, 1, 1, 300 * loginIdxDay},
		loginIdxRow{loginIdxRows + 4, 1, 0, 300 * loginIdxDay})
}

func loginIdxMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func loginIdxSeed(t *testing.T, db *gorm.DB, rows []loginIdxRow) {
	t.Helper()
	// This is only the fixture-owned table, created after the empty database
	// and server identity guards in TestRuntimeTimescaleLoginUserTimeIndexes.
	loginIdxMust(t, db.Exec("TRUNCATE public.login_logs RESTART IDENTITY").Error)
	const batch = 1000
	for start := 0; start < len(rows); start += batch {
		end := start + batch
		if end > len(rows) {
			end = len(rows)
		}
		var q strings.Builder
		q.WriteString("INSERT INTO public.login_logs (id,user_id,user_token_id,client,device_id,uuid,ip,type,platform,is_deleted,created_at,updated_at) VALUES ")
		args := make([]interface{}, 0, (end-start)*7)
		for i, row := range rows[start:end] {
			if i != 0 {
				q.WriteByte(',')
			}
			q.WriteString("(?,?,?,'webadmin',?,?,'192.0.2.1','account','linux',?,TIMESTAMP '2025-01-01' + CAST(? AS integer)*INTERVAL '1 minute',TIMESTAMP '2025-01-01')")
			args = append(args, row.id, row.user, row.id, fmt.Sprintf("fixture-device-%d", row.user), fmt.Sprintf("fixture-%d", row.id), row.deleted, row.minute)
		}
		loginIdxMust(t, db.Exec(q.String(), args...).Error)
	}
	var last int64
	loginIdxMust(t, db.Raw("SELECT setval(pg_get_serial_sequence('public.login_logs','id'),(SELECT max(id) FROM public.login_logs),true)").Row().Scan(&last))
	if last != int64(len(rows)) {
		t.Fatalf("fixture sequence=%d want %d", last, len(rows))
	}
	var n int64
	loginIdxMust(t, db.Model(&model.LoginLog{}).Count(&n).Error)
	if n != int64(len(rows)) {
		t.Fatalf("fixture count=%d want %d", n, len(rows))
	}
	loginIdxMust(t, db.Exec("ANALYZE public.login_logs").Error)
}

func loginIdxDayText(day int) string {
	return loginIdxStart.AddDate(0, 0, day).Format("2006-01-02")
}

func loginIdxQueries(t *testing.T, rows []loginIdxRow) []loginIdxQuery {
	t.Helper()
	type window struct{ from, through string }
	windows := []window{
		{loginIdxDayText(300), loginIdxDayText(300)},
		{loginIdxDayText(335), loginIdxDayText(364)},
		{loginIdxDayText(275), loginIdxDayText(364)},
		{"", ""},
		{"", loginIdxDayText(29)},
		{loginIdxDayText(350), ""},
		{loginIdxDayText(365), loginIdxDayText(365)},
	}
	var result []loginIdxQuery
	add := func(uid int, personal bool, w window) {
		bounds, err := logrange.Parse(w.from, w.through)
		loginIdxMust(t, err)
		var matches []loginIdxRow
		for _, row := range rows {
			if uid != 0 && uid != row.user {
				continue
			}
			if personal && row.deleted != 0 {
				continue
			}
			at := loginIdxStart.Add(time.Duration(row.minute) * time.Minute)
			if bounds.FromSet && at.Before(bounds.From) {
				continue
			}
			if bounds.ToSet && !at.Before(bounds.To) {
				continue
			}
			matches = append(matches, row)
		}
		for _, order := range [][2]string{{"id", "desc"}, {"created_at", "asc"}, {"created_at", "desc"}} {
			sort.Slice(matches, func(i, j int) bool {
				a, b := matches[i], matches[j]
				if order[0] == "id" {
					return a.id > b.id
				}
				if a.minute == b.minute {
					return a.id < b.id
				}
				if order[1] == "asc" {
					return a.minute < b.minute
				}
				return a.minute > b.minute
			})
			for _, page := range []int{1, 5, 20} {
				params := url.Values{"page": {strconv.Itoa(page)}, "page_size": {"20"}, "sort_by": {order[0]}, "sort_dir": {order[1]}}
				path := "/admin-fixture"
				if personal {
					path = "/personal-fixture"
					params.Set("fixture_uid", strconv.Itoa(uid))
				} else if uid != 0 {
					params.Set("user_id", strconv.Itoa(uid))
				}
				if w.from != "" {
					params.Set("from_date", w.from)
				}
				if w.through != "" {
					params.Set("to_date", w.through)
				}
				start := (page - 1) * 20
				var ids []uint
				for j := start; j < len(matches) && j < start+20; j++ {
					ids = append(ids, uint(matches[j].id))
				}
				result = append(result, loginIdxQuery{path + "?" + params.Encode(), len(matches), ids})
			}
		}
	}
	for _, uid := range []int{1, 7, 11, 44, 330, 1987, 9999} {
		for _, w := range windows {
			add(uid, false, w)
			add(uid, true, w)
		}
	}
	for _, w := range []window{windows[0], windows[2], windows[3]} {
		add(0, false, w)
	}
	if len(result) != 909 {
		t.Fatalf("query corpus has %d cases, want 909", len(result))
	}
	return result
}

func loginIdxServe(router http.Handler, q loginIdxQuery) (time.Duration, error) {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, q.path, nil)
	start := time.Now()
	router.ServeHTTP(w, req)
	var result struct {
		Code int
		Data struct {
			Total int
			List  []struct{ Id uint }
		}
	}
	err := json.Unmarshal(w.Body.Bytes(), &result)
	elapsed := time.Since(start)
	if err != nil {
		return elapsed, err
	}
	if w.Code != http.StatusOK || result.Code != 0 || result.Data.Total != q.total || len(result.Data.List) != len(q.ids) {
		return elapsed, fmt.Errorf("fixture result mismatch: %s status=%d code=%d total=%d/%d list=%d/%d", q.path, w.Code, result.Code, result.Data.Total, q.total, len(result.Data.List), len(q.ids))
	}
	for i, row := range result.Data.List {
		if row.Id != q.ids[i] {
			return elapsed, fmt.Errorf("fixture order mismatch: %s pos=%d got=%d want=%d", q.path, i, row.Id, q.ids[i])
		}
	}
	return elapsed, nil
}

func loginIdxConcurrent(n int, fn func(int) (time.Duration, error)) ([]time.Duration, error) {
	out := make([]time.Duration, n)
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			<-start
			for i := worker; i < n; i += 4 {
				out[i], errs[i] = fn(i)
			}
		}(worker)
	}
	close(start)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func loginIdxPercentiles(samples []time.Duration) (float64, float64) {
	samples = append([]time.Duration(nil), samples...)
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	// Nearest-rank percentiles. No cross-block pooling of p95.
	at := func(percent int) float64 {
		i := (len(samples)*percent+99)/100 - 1
		return float64(samples[i].Nanoseconds()) / 1e6
	}
	return at(50), at(95)
}

func loginIdxStats(t *testing.T, db *gorm.DB, write bool) (s loginIdxDBStats) {
	t.Helper()
	filter := " AND lower(ltrim(query)) LIKE 'select%'"
	if write {
		filter = " AND (lower(ltrim(query)) LIKE 'insert%' OR lower(ltrim(query)) LIKE 'update%')"
	}
	loginIdxMust(t, db.Raw("SELECT COALESCE(sum(calls),0)::bigint,COALESCE(sum(shared_blks_hit),0)::bigint,COALESCE(sum(shared_blks_read),0)::bigint,COALESCE(sum(wal_bytes),0)::bigint,COALESCE(sum(total_exec_time),0) FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND query LIKE '%login_logs%' AND query NOT LIKE '%pg_stat_statements%'"+filter).Row().Scan(&s.calls, &s.hits, &s.reads, &s.wal, &s.execMS))
	return
}

func loginIdxDelta(a, b loginIdxDBStats) loginIdxDBStats {
	return loginIdxDBStats{b.calls - a.calls, b.hits - a.hits, b.reads - a.reads, b.wal - a.wal, b.execMS - a.execMS}
}

func loginIdxArm(t *testing.T, db *gorm.DB, arm byte) {
	t.Helper()
	// Only these two test-specific indexes, never application indexes.
	loginIdxMust(t, db.Exec("DROP INDEX IF EXISTS public.idx_fixture_login_user_time_full").Error)
	loginIdxMust(t, db.Exec("DROP INDEX IF EXISTS public.idx_fixture_login_user_time_visible").Error)
	switch arm {
	case 'A':
	case 'B':
		loginIdxMust(t, db.Exec("CREATE INDEX idx_fixture_login_user_time_full ON public.login_logs (user_id,created_at)").Error)
	case 'C':
		loginIdxMust(t, db.Exec("CREATE INDEX idx_fixture_login_user_time_visible ON public.login_logs (user_id,created_at) WHERE is_deleted=0").Error)
	default:
		t.Fatalf("unknown fixture arm %c", arm)
	}
	loginIdxMust(t, db.Exec("ANALYZE public.login_logs").Error)
}

// Run fixed SQL on a dedicated local fixture connection to check whether a
// generic prepared plan can use C's partial index. This is diagnostic, not a
// forced planner setting for the real application's timed queries.
func loginIdxExplain(t *testing.T, db *sql.DB, arm byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := db.Conn(ctx)
	loginIdxMust(t, err)
	defer conn.Close()
	// Fixed variants of the actual Count and page queries, including the
	// GORM date-sort's stable ID tie-breaker. No user SQL is interpolated.
	probes := []struct{ name, selectSQL, suffix string }{
		{"count", "SELECT count(*)", ""},
		{"id-page", "SELECT *", " ORDER BY id DESC LIMIT 20"},
		{"date-page", "SELECT *", " ORDER BY created_at DESC,id ASC LIMIT 20"},
	}
	for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
		_, err = conn.ExecContext(ctx, "SET plan_cache_mode="+mode)
		loginIdxMust(t, err)
		for _, probe := range probes {
			stmt := "PREPARE fixture_login_idx(bigint,bigint,timestamp,timestamp) AS " + probe.selectSQL + " FROM public.login_logs WHERE user_id=$1 AND is_deleted=$2 AND created_at >= $3 AND created_at < $4" + probe.suffix
			_, err = conn.ExecContext(ctx, stmt)
			loginIdxMust(t, err)
			var plan []byte
			loginIdxMust(t, conn.QueryRowContext(ctx, "EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) EXECUTE fixture_login_idx(1,0,TIMESTAMP '2025-10-28',TIMESTAMP '2025-10-29')").Scan(&plan))
			_, err = conn.ExecContext(ctx, "DEALLOCATE fixture_login_idx")
			loginIdxMust(t, err)
			t.Logf("arm=%c %s isolated %s plan: %s", arm, mode, probe.name, plan)
		}
	}
	_, err = conn.ExecContext(ctx, "RESET plan_cache_mode")
	loginIdxMust(t, err)
}

func TestRuntimeTimescaleLoginUserTimeIndexes(t *testing.T) {
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_TIMESCALE_LOGIN_INDEX_DSN", "rustdesk_gate_login_index")
	requireDisposablePublicTables(t, cfg, 0)
	cfg.Postgresql.TimeZone = "UTC"
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	db, err := openRuntimeDatabase(cfg, logger)
	loginIdxMust(t, err)
	conn, err := db.DB()
	loginIdxMust(t, err)
	defer conn.Close()

	// Strengthen the existing fixture-only, exact database-name, numeric
	// loopback and empty-public-table checks before any write.
	var name string
	var version, extensions int
	var absent bool
	loginIdxMust(t, db.Raw("SELECT current_database(), current_setting('server_version_num')::integer, (SELECT count(*) FROM pg_extension WHERE extname IN ('timescaledb','pg_stat_statements')), to_regclass('public.login_logs') IS NULL AND to_regclass('public.idx_login_logs_created_at') IS NULL AND to_regclass('public.idx_fixture_login_user_time_full') IS NULL AND to_regclass('public.idx_fixture_login_user_time_visible') IS NULL").Row().Scan(&name, &version, &extensions, &absent))
	if name != "rustdesk_gate_login_index" || version < 180000 || version >= 190000 || extensions != 2 || !absent {
		t.Fatal("require exact disposable PG18 TimescaleDB fixture with pg_stat_statements")
	}
	_ = loginIdxStats(t, db, false) // fail before DDL if preload/permissions unavailable

	loginIdxMust(t, db.AutoMigrate(&model.LoginLog{}))
	loginIdxMust(t, db.Exec("CREATE INDEX idx_login_logs_created_at ON public.login_logs (created_at)").Error)
	rows := loginIdxFixture()
	loginIdxSeed(t, db, rows)
	requireDisposablePublicTables(t, cfg, 1)
	queries := loginIdxQueries(t, rows)
	beforeDB, beforeSvc := service.DB, service.AllService
	service.DB, service.AllService = db, &service.Service{UserService: &service.UserService{}, LoginLogService: &service.LoginLogService{}}
	defer func() { service.DB, service.AllService = beforeDB, beforeSvc }()
	// Fixture-only synthetic account context. These endpoints are never served
	// on a listener; no real user, credentials, or authorization path is used.
	router := gin.New()
	router.GET("/admin-fixture", (&admin.LoginLog{}).List)
	router.GET("/personal-fixture", func(c *gin.Context) {
		uid, err := strconv.ParseUint(c.Query("fixture_uid"), 10, 32)
		if err != nil || uid == 0 {
			c.AbortWithStatus(http.StatusBadRequest)
			return
		}
		c.Set("curUser", &model.User{IdModel: model.IdModel{Id: uint(uid)}})
		(&my.LoginLog{}).List(c)
	})
	arms := []byte("ABBABAABACCACAAC") // ABBA BAAB ACCA CAAC
	explained := map[byte]bool{}
	for block, arm := range arms {
		loginIdxArm(t, db, arm)
		if !explained[arm] {
			loginIdxExplain(t, conn, arm)
			explained[arm] = true
		}
		// Same full corpus and four clients in every arm. Untimed warm-up
		// checks exact results; timed repetitions retain all business checks.
		_, err := loginIdxConcurrent(len(queries), func(i int) (time.Duration, error) { return loginIdxServe(router, queries[i]) })
		loginIdxMust(t, err)
		before := loginIdxStats(t, db, false)
		samples, err := loginIdxConcurrent(len(queries), func(i int) (time.Duration, error) { return loginIdxServe(router, queries[i]) })
		loginIdxMust(t, err)
		d := loginIdxDelta(before, loginIdxStats(t, db, false))
		if d.calls != int64(2*len(queries)) {
			t.Fatalf("expected exactly %d count+page calls; observed %d", 2*len(queries), d.calls)
		}
		p50, p95 := loginIdxPercentiles(samples)
		var heap, indexes int64
		loginIdxMust(t, db.Raw("SELECT pg_relation_size('public.login_logs'),pg_indexes_size('public.login_logs')").Row().Scan(&heap, &indexes))
		t.Logf("read block=%d arm=%c n=%d p50=%.3fms p95=%.3fms PGSTAT calls=%d exec_ms=%.2f hits=%d reads=%d heap=%d indexes=%d", block, arm, len(samples), p50, p95, d.calls, d.execMS, d.hits, d.reads, heap, indexes)
	}
	if testing.Short() {
		t.Log("short run: native write/WAL arm omitted")
		return
	}
	// Independent write blocks; rebuild the identical seed each time so
	// previous arms cannot change table contents or soft-delete mix. No
	// application tables or migration versions are changed.
	const n = 320
	for block, arm := range arms {
		loginIdxArm(t, db, arm)
		requireDisposablePublicTables(t, cfg, 1)
		loginIdxSeed(t, db, rows)
		before := loginIdxStats(t, db, true)
		deletes := make([]time.Duration, n)
		inserts, err := loginIdxConcurrent(n, func(i int) (time.Duration, error) {
			at := custom_types.AutoTime(loginIdxStart.AddDate(0, 0, 366))
			row := model.LoginLog{UserId: uint(1 + i%80), Client: "webadmin", DeviceId: fmt.Sprintf("write-fixture-%d", i%80), Uuid: fmt.Sprintf("write-fixture-%d", i), Ip: "192.0.2.1", Type: "account", Platform: "linux", UserTokenId: uint(len(rows) + i + 1), TimeModel: model.TimeModel{CreatedAt: at, UpdatedAt: at}}
			start := time.Now()
			err := service.AllService.LoginLogService.Create(&row)
			elapsed := time.Since(start)
			if err != nil {
				return elapsed, err
			}
			if row.Id <= uint(len(rows)) {
				return elapsed, fmt.Errorf("unexpected fixture sequence %d", row.Id)
			}
			if (i/4+i)%4 == 0 {
				start = time.Now()
				err = service.AllService.LoginLogService.BatchSoftDelete(row.UserId, []uint{row.Id})
				deletes[i] = time.Since(start)
			}
			return elapsed, err
		})
		loginIdxMust(t, err)
		d := loginIdxDelta(before, loginIdxStats(t, db, true))
		if d.calls != int64(n+n/4) {
			t.Fatalf("expected exactly %d writes; observed %d", n+n/4, d.calls)
		}
		var added, deleted int64
		loginIdxMust(t, db.Model(&model.LoginLog{}).Where("id > ?", len(rows)).Count(&added).Error)
		loginIdxMust(t, db.Model(&model.LoginLog{}).Where("id > ? AND is_deleted = ?", len(rows), model.IsDeletedYes).Count(&deleted).Error)
		if added != n || deleted != n/4 {
			t.Fatalf("write semantics: inserted=%d deleted=%d", added, deleted)
		}
		var soft []time.Duration
		for _, d := range deletes {
			if d > 0 {
				soft = append(soft, d)
			}
		}
		if len(soft) != n/4 {
			t.Fatal("soft-delete samples incomplete")
		}
		ins50, ins95 := loginIdxPercentiles(inserts)
		del50, del95 := loginIdxPercentiles(soft)
		var heap, indexes int64
		loginIdxMust(t, db.Raw("SELECT pg_relation_size('public.login_logs'),pg_indexes_size('public.login_logs')").Row().Scan(&heap, &indexes))
		t.Logf("write block=%d arm=%c insert p50=%.3fms p95=%.3fms soft-delete p50=%.3fms p95=%.3fms PGSTAT calls=%d exec_ms=%.2f WAL=%d hits=%d reads=%d heap=%d indexes=%d", block, arm, ins50, ins95, del50, del95, d.calls, d.execMS, d.wal, d.hits, d.reads, heap, indexes)
	}
}
