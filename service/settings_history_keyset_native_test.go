package service

import (
	"math/rand"
	"net/url"
	"os"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/internal/logrange"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Test-only candidate for bounded manual continuation of the existing admin
// previews. No production handler, authorization, retry or migration is changed.
func TestSettingsKeysetPushNoise(t *testing.T) {
	dsn := os.Getenv("RUSTDESK_TEST_SETTINGS_KEYSET_DSN")
	if dsn == "" {
		t.Skip("isolated native fixture only")
	}
	u, e := url.Parse(dsn)
	if e != nil || u.Scheme != "postgres" || u.Hostname() != "127.0.0.1" || u.Path != "/rustdesk_gate_settings_keyset" || u.User == nil || u.User.Username() != "rustdesk" || u.RawQuery != "sslmode=disable" {
		t.Fatal("fixture database guard")
	}
	port, e := strconv.Atoi(u.Port())
	if e != nil || port < 1 || port > 65535 {
		t.Fatal("fixture loopback port guard")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal("fixture connection failed")
	}
	conn, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	old := DB
	DB = db
	defer func() { DB = old }()
	must := func(q string, args ...interface{}) {
		t.Helper()
		if e := db.Exec(q, args...).Error; e != nil {
			t.Fatal(e)
		}
	}
	var name string
	if e = db.Raw("SELECT current_database()").Scan(&name).Error; e != nil || name != "rustdesk_gate_settings_keyset" {
		t.Fatal("wrong fixture database")
	}
	var n int64
	if e = db.Raw("SELECT count(*) FROM pg_extension WHERE extname IN ('timescaledb','pg_stat_statements')").Scan(&n).Error; e != nil || n != 2 {
		t.Fatal("extensions absent")
	}
	if e = db.Raw("SELECT count(*) FROM information_schema.tables WHERE table_schema='public' AND table_name IN ('system_setting_histories','push_event_outboxes','notification_event_outboxes')").Scan(&n).Error; e != nil || n != 0 {
		t.Fatal("fresh fixture required")
	}
	if e = db.AutoMigrate(&model.PushEventOutbox{}); e != nil {
		t.Fatal(e)
	}
	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)
	must("INSERT INTO push_event_outboxes(id,payload,status,created_at,updated_at) SELECT g,'{}',CASE WHEN g%3=0 THEN 'pending' ELSE 'failed' END,timestamp '2026-01-01 12:00:00'+(g%20)*interval '1 day',timestamp '2026-01-01' FROM generate_series(1,20000) g")
	must("ANALYZE push_event_outboxes")
	bounds, e := logrange.Parse("2026-01-01", "2026-01-20")
	if e != nil {
		t.Fatal(e)
	}
	const limit = 30
	var cursorSink string
	run := func(arm int) {
		t.Helper()
		rows, err := FailedOutboxEntriesInRange("push", limit, bounds)
		if err != nil {
			t.Fatal(err)
		}
		vs, ok := rows.([]model.PushEventOutbox)
		if !ok || len(vs) != limit {
			t.Fatal("unexpected page representation")
		}
		var ids []uint
		for i, v := range vs {
			if v.Status != "failed" || (i > 0 && v.Id >= vs[i-1].Id) {
				t.Fatal("invalid ordinary first page")
			}
			ids = append(ids, v.Id)
		}
		if arm == 1 {
			cursorSink = strconv.FormatUint(uint64(ids[len(ids)-1]), 10)
		}
		if len(ids) != limit {
			t.Fatal("first page row count")
		}
	}
	type stats struct {
		Fingerprints, Calls, Rows int64
		Exec, WAL                 float64
		QueryID                   string
	}
	stat := func() stats {
		var out stats
		if err := db.Raw("SELECT count(*) AS fingerprints,COALESCE(sum(calls),0) AS calls,COALESCE(sum(rows),0) AS rows,COALESCE(sum(total_exec_time),0) AS exec,COALESCE(sum(wal_bytes),0) AS wal,COALESCE(min(queryid)::text,'') AS query_id FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND query ILIKE '%push_event_outboxes%' AND query ILIKE 'SELECT%' AND query NOT ILIKE '%pg_stat_statements%'").Scan(&out).Error; err != nil {
			t.Fatal(err)
		}
		return out
	}
	for i := 0; i < 18; i++ {
		run(i % 3)
	}
	var fp string
	for _, arm := range []int{0, 1, 2} {
		must("SELECT pg_stat_statements_reset()")
		for i := 0; i < 12; i++ {
			run(arm)
		}
		st := stat()
		if st.Fingerprints != 1 || st.Calls != 12 || st.Rows != 12*limit || st.WAL != 0 || (fp != "" && fp != st.QueryID) {
			t.Fatalf("separate exact SQL guard: %+v", st)
		}
		fp = st.QueryID
		t.Logf("separate arm=%d pgstat=%+v", arm, st)
	}
	const blocks = 12
	const perArm = 20
	type block [3][]time.Duration
	var samples [blocks]block
	must("SELECT pg_stat_statements_reset()")
	for b := range samples {
		rng := rand.New(rand.NewSource(int64(20261221 + b)))
		// Balanced random order within each triplet; each block sees identical counts.
		for i := 0; i < perArm; i++ {
			arms := rng.Perm(3)
			for _, arm := range arms {
				start := time.Now()
				run(arm)
				elapsed := time.Since(start)
				samples[b][arm] = append(samples[b][arm], elapsed)
			}
		}
	}
	st := stat()
	if st.Fingerprints != 1 || st.Calls != blocks*perArm*3 || st.Rows != blocks*perArm*3*limit || st.WAL != 0 || st.QueryID != fp {
		t.Fatalf("interleaved total SQL guard: %+v", st)
	}
	t.Logf("interleaved pgstat aggregate only=%+v, exact cursor=%s", st, cursorSink)
	{ // Verify cursor from the actual ordinary result, outside timed scope.
		rows, err := FailedOutboxEntriesInRange("push", limit, bounds)
		if err != nil {
			t.Fatal(err)
		}
		vs, ok := rows.([]model.PushEventOutbox)
		if !ok || len(vs) != limit || cursorSink != strconv.FormatUint(uint64(vs[len(vs)-1].Id), 10) {
			t.Fatal("cursor not last returned row")
		}
	}
	q := func(v []time.Duration, p float64) time.Duration {
		a := append([]time.Duration(nil), v...)
		sort.Slice(a, func(i, j int) bool { return a[i] < a[j] })
		idx := int(p*float64(len(a)-1) + 0.999999)
		return a[idx]
	}
	summary := func(indices []int) [3][]time.Duration {
		var out [3][]time.Duration
		for _, b := range indices {
			for a := 0; a < 3; a++ {
				out[a] = append(out[a], samples[b][a]...)
			}
		}
		return out
	}
	var all []int
	for b := range samples {
		all = append(all, b)
		t.Logf("block=%d A/B/C p95=%s/%s/%s", b, q(samples[b][0], .95), q(samples[b][1], .95), q(samples[b][2], .95))
	}
	pooled := summary(all)
	for arm, v := range pooled {
		t.Logf("arm=%d n=%d p50=%s p95=%s max=%s", arm, len(v), q(v, .50), q(v, .95), q(v, 1))
	}
	// Resample whole synchronized blocks, not individual measurements. No removal of slow samples.
	var ratios [2][]float64
	boot := rand.New(rand.NewSource(217))
	for r := 0; r < 2000; r++ {
		ix := make([]int, blocks)
		for i := range ix {
			ix[i] = boot.Intn(blocks)
		}
		p := summary(ix)
		base := float64(q(p[0], .95))
		ratios[0] = append(ratios[0], float64(q(p[1], .95))/base)
		ratios[1] = append(ratios[1], float64(q(p[2], .95))/base)
	}
	for i, values := range ratios {
		sort.Float64s(values)
		arm := i + 1
		point := float64(q(pooled[arm], .95)) / float64(q(pooled[0], .95))
		t.Logf("arm%d/A p95 ratio=%.5f block-bootstrap95=[%.5f,%.5f]", arm, point, values[50], values[1949])
	}
	t.Log("HOLD unless independent engineering review confirms no regression; CI pass means fixture integrity only")
}
