package main

import (
	"fmt"
	"io"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/sirupsen/logrus"
)

// A candidate representation for this fixture only. Zero is the exact legacy
// empty string, not inferred "new". Unknown historical text is retained verbatim.
func fixtureActionCode(action string) (int16, *string) {
	switch action {
	case "":
		return 0, nil
	case "new":
		return 1, nil
	case "close":
		return 2, nil
	default:
		return -1, &action
	}
}

func fixtureActionLabel(code int16, legacy *string) (string, bool) {
	switch code {
	case 0:
		return "", legacy == nil
	case 1:
		return "new", legacy == nil
	case 2:
		return "close", legacy == nil
	case -1:
		if legacy != nil && *legacy != "" && *legacy != "new" && *legacy != "close" {
			return *legacy, true
		}
	}
	return "", false
}

func TestAuditActionCandidateMapping(t *testing.T) {
	for _, label := range []string{"", "new", "close", "legacy-custom", "new ", "CLOSE", "历史普通标签"} {
		code, legacy := fixtureActionCode(label)
		got, ok := fixtureActionLabel(code, legacy)
		if !ok || got != label {
			t.Fatalf("action mapping lost exact historical or ordinary label %q", label)
		}
	}
}

func TestRuntimeTimescaleAuditActionStorageABBA(t *testing.T) {
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_TIMESCALE_ACTION_TYPE_DSN", "rustdesk_gate_action_type")
	requireDisposablePublicTables(t, cfg, 0)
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
	must(db.Raw("SELECT current_database(),current_setting('server_version_num')::integer,(SELECT count(*) FROM pg_extension WHERE extname IN ('timescaledb','pg_stat_statements'))").Row().Scan(&name, &version, &extensions))
	if name != "rustdesk_gate_action_type" || version < 180000 || version >= 190000 || extensions != 2 {
		t.Fatal("fresh exact PG18 TimescaleDB and PGSTAT fixture required")
	}
	must(db.AutoMigrate(&model.AuditConn{}))
	must(db.Exec("CREATE INDEX idx_audit_conns_created_at ON public.audit_conns(created_at)").Error)
	// Clone all existing model indexes, changing only the action representation.
	// Appending the columns also includes the likely physical migration layout
	// cost of a deleted attribute + nullable legacy text; do not hide overhead.
	must(db.Exec("CREATE TABLE public.audit_conn_action_candidate (LIKE public.audit_conns INCLUDING ALL)").Error)
	must(db.Exec("ALTER TABLE public.audit_conn_action_candidate DROP COLUMN action, ADD COLUMN action_code smallint NOT NULL, ADD COLUMN action_legacy text").Error)
	must(db.Exec(`ALTER TABLE public.audit_conn_action_candidate ADD CHECK (
		(action_code IN (0,1,2) AND action_legacy IS NULL) OR
		(action_code=-1 AND action_legacy IS NOT NULL AND action_legacy NOT IN ('','new','close'))
	)`).Error)
	var actualType, candidateType string
	must(db.Raw("SELECT data_type FROM information_schema.columns WHERE table_schema='public' AND table_name='audit_conns' AND column_name='action'").Row().Scan(&actualType))
	must(db.Raw("SELECT data_type FROM information_schema.columns WHERE table_schema='public' AND table_name='audit_conn_action_candidate' AND column_name='action_code'").Row().Scan(&candidateType))
	if actualType != "text" || candidateType != "smallint" {
		t.Fatal("physical action types differ from intended A/B")
	}

	// Ordinary non-materialized view restores every original column, in ordinal
	// order, without joining a lookup table or flattening unknown labels.
	var columns []string
	must(db.Raw("SELECT column_name FROM information_schema.columns WHERE table_schema='public' AND table_name='audit_conns' ORDER BY ordinal_position").Scan(&columns).Error)
	identifier := regexp.MustCompile("^[a-z_][a-z_0-9]*$")
	var original, projection, target, source []string
	for _, column := range columns {
		if !identifier.MatchString(column) {
			t.Fatal("unexpected fixture model column")
		}
		q := `"` + column + `"`
		original = append(original, q)
		if column == "action" {
			projection = append(projection, "CASE action_code WHEN 0 THEN '' WHEN 1 THEN 'new' WHEN 2 THEN 'close' ELSE action_legacy END AS action")
			target = append(target, "action_code", "action_legacy")
			source = append(source, "CASE action WHEN '' THEN 0 WHEN 'new' THEN 1 WHEN 'close' THEN 2 ELSE -1 END", "CASE WHEN action IN ('','new','close') THEN NULL ELSE action END")
		} else {
			projection = append(projection, q)
			target = append(target, q)
			source = append(source, q)
		}
	}
	if len(original) < 10 {
		t.Fatal("unexpected narrow connection model")
	}
	must(db.Exec("CREATE VIEW public.audit_conn_action_readable AS SELECT " + strings.Join(projection, ",") + " FROM public.audit_conn_action_candidate").Error)
	var kind string
	must(db.Raw("SELECT relkind::text FROM pg_class WHERE oid='public.audit_conn_action_readable'::regclass").Row().Scan(&kind))
	if kind != "v" {
		t.Fatal("readable view must not materialize data")
	}

	// Deterministic synthetic distribution, not live traffic: 98% new, 2% close,
	// plus four exact legacy values. Actual connection row fields and all original
	// indexes are present. Two calendar days and multiple source owners.
	must(db.Exec(`INSERT INTO public.audit_conns
	(id,action,conn_id,peer_id,from_peer,from_user_id,to_user_id,from_account,to_account,from_device_name,to_device_name,ip,session_id,uuid,created_at,updated_at)
	SELECT g,CASE WHEN g=1 THEN '' WHEN g=2 THEN 'legacy-custom' WHEN g=3 THEN 'new ' WHEN g=4 THEN '历史普通标签'
	WHEN g%50=0 THEN 'close' ELSE 'new' END,g,'fixture-target','fixture-source',1+g%100,101+g%100,
	'fixture-source-account','fixture-target-account','fixture-source-computer','fixture-target-computer','192.0.2.11','fixture-session','fixture-uuid',
	TIMESTAMP '2026-12-14 12:00:00'+(g%2)*INTERVAL '1 day',TIMESTAMP '2026-12-15 12:00:00'
	FROM generate_series(1,20000) g`).Error)
	must(db.Exec("INSERT INTO public.audit_conn_action_candidate (" + strings.Join(target, ",") + ") SELECT " + strings.Join(source, ",") + " FROM public.audit_conns").Error)
	checkEqual := func(want int64) {
		t.Helper()
		var count, diff int64
		must(db.Raw("SELECT count(*) FROM public.audit_conn_action_readable").Row().Scan(&count))
		must(db.Raw("SELECT count(*) FROM ((SELECT * FROM public.audit_conns EXCEPT SELECT * FROM public.audit_conn_action_readable) UNION ALL (SELECT * FROM public.audit_conn_action_readable EXCEPT SELECT * FROM public.audit_conns)) d").Row().Scan(&diff))
		if count != want || diff != 0 {
			t.Fatalf("readable view lost original data: count=%d diff=%d", count, diff)
		}
	}
	checkEqual(20000)

	const oldInsert = "INSERT INTO public.audit_conns (id,action,conn_id,peer_id,from_peer,from_user_id,to_user_id,from_account,to_account,from_device_name,to_device_name,ip,session_id,uuid,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"
	const newInsert = "INSERT INTO public.audit_conn_action_candidate (id,action_code,action_legacy,conn_id,peer_id,from_peer,from_user_id,to_user_id,from_account,to_account,from_device_name,to_device_name,ip,session_id,uuid,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"
	const oldRead = "SELECT id FROM public.audit_conns WHERE from_user_id=? AND created_at>=? AND created_at<? AND action=? ORDER BY id DESC LIMIT 20"
	const newRead = "SELECT id FROM public.audit_conn_action_candidate WHERE from_user_id=? AND created_at>=? AND created_at<? AND action_code=? ORDER BY id DESC LIMIT 20"
	const viewRead = "SELECT id FROM public.audit_conn_action_readable WHERE from_user_id=? AND created_at>=? AND created_at<? AND action=? ORDER BY id DESC LIMIT 20"

	type pgstat struct {
		calls, wal int64
		exec       float64
	}
	stat := func(prefix string) pgstat {
		t.Helper()
		var s pgstat
		must(db.Raw("SELECT COALESCE(sum(calls),0)::bigint,COALESCE(sum(wal_bytes),0)::bigint,COALESCE(sum(total_exec_time),0)::double precision FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND query LIKE ?", prefix+"%").Row().Scan(&s.calls, &s.wal, &s.exec))
		return s
	}
	diff := func(a, b pgstat) pgstat { return pgstat{b.calls - a.calls, b.wal - a.wal, b.exec - a.exec} }
	oldWritePrefix, newWritePrefix := "INSERT INTO public.audit_conns (id,action,", "INSERT INTO public.audit_conn_action_candidate (id,action_code,action_legacy,"
	oldReadPrefix, newReadPrefix := "SELECT id FROM public.audit_conns WHERE from_user_id=", "SELECT id FROM public.audit_conn_action_candidate WHERE from_user_id="
	oldWriteStart, newWriteStart := stat(oldWritePrefix), stat(newWritePrefix)

	day := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	var oldWrite, newWrite, oldReads, newReads []time.Duration
	var offsets = [2]int{}
	order := []int{0, 1, 1, 0, 1, 0, 0, 1} // ABBA then BAAB
	for _, arm := range order {
		for n := 0; n < 250; n++ {
			offsets[arm]++
			i := 20000 + offsets[arm]
			action := "new"
			if i%50 == 0 {
				action = "close"
			}
			rest := []any{i, "fixture-target", "fixture-source", 1 + i%100, 101 + i%100, "fixture-source-account", "fixture-target-account", "fixture-source-computer", "fixture-target-computer", "192.0.2.11", "fixture-session", "fixture-uuid", day.Add(12 * time.Hour), day.Add(12 * time.Hour)}
			start := time.Now()
			if arm == 0 {
				args := append([]any{i, action}, rest...)
				must(db.Exec(oldInsert, args...).Error)
				oldWrite = append(oldWrite, time.Since(start))
			} else {
				code, legacy := fixtureActionCode(action)
				args := append([]any{i, code, legacy}, rest...)
				must(db.Exec(newInsert, args...).Error)
				newWrite = append(newWrite, time.Since(start))
			}
		}
	}
	oldWriteStats, newWriteStats := diff(oldWriteStart, stat(oldWritePrefix)), diff(newWriteStart, stat(newWritePrefix))
	if oldWriteStats.calls != 1000 || newWriteStats.calls != 1000 || oldWriteStats.wal <= 0 || newWriteStats.wal <= 0 {
		t.Fatalf("unexpected measured write PGSTAT calls/WAL: %v %v", oldWriteStats, newWriteStats)
	}
	checkEqual(21000)
	must(db.Exec("ANALYZE public.audit_conns").Error)
	must(db.Exec("ANALYZE public.audit_conn_action_candidate").Error)

	// Compare the exact date/owner/action filters used by ordinary CSV export.
	// This measures only the bounded ID query, not complete CSV serialization.
	for _, label := range []string{"new", "close", "", "legacy-custom", "new ", "历史普通标签"} {
		for _, owner := range []int{2, 3, 4, 5, 51, 76} {
			for _, date := range []time.Time{day.AddDate(0, 0, -1), day} {
				var old, view, direct []int64
				must(db.Raw(oldRead, owner, date, date.AddDate(0, 0, 1), label).Scan(&old).Error)
				must(db.Raw(viewRead, owner, date, date.AddDate(0, 0, 1), label).Scan(&view).Error)
				if !reflect.DeepEqual(old, view) {
					t.Fatal("ordinary or historical action/date/owner filter differs")
				}
				if code, legacy := fixtureActionCode(label); legacy == nil {
					must(db.Raw(newRead, owner, date, date.AddDate(0, 0, 1), code).Scan(&direct).Error)
					if !reflect.DeepEqual(old, direct) {
						t.Fatal("mapped ordinary filter differs")
					}
				}
			}
		}
	}
	oldReadStart, newReadStart := stat(oldReadPrefix), stat(newReadPrefix)
	for _, arm := range order {
		for n := 0; n < 100; n++ {
			var ids []int64
			start := time.Now()
			if arm == 0 {
				must(db.Raw(oldRead, 1+n%100, day, day.AddDate(0, 0, 1), "new").Scan(&ids).Error)
				oldReads = append(oldReads, time.Since(start))
			} else {
				must(db.Raw(newRead, 1+n%100, day, day.AddDate(0, 0, 1), int16(1)).Scan(&ids).Error)
				newReads = append(newReads, time.Since(start))
			}
		}
	}
	oldReadStats, newReadStats := diff(oldReadStart, stat(oldReadPrefix)), diff(newReadStart, stat(newReadPrefix))
	if oldReadStats.calls != 400 || newReadStats.calls != 400 {
		t.Fatalf("unexpected measured read calls: %v %v", oldReadStats, newReadStats)
	}

	type size struct {
		heap, index, total int64
		indexes            int
		avg                float64
	}
	relationSize := func(name string) size {
		var s size
		must(db.Raw("SELECT pg_table_size(?::regclass),pg_indexes_size(?::regclass),pg_total_relation_size(?::regclass),(SELECT count(*) FROM pg_index WHERE indrelid=?::regclass)", name, name, name, name).Row().Scan(&s.heap, &s.index, &s.total, &s.indexes))
		// Both names below are hardcoded synthetic tables, no external identifier.
		must(db.Raw(fmt.Sprintf("SELECT avg(pg_column_size(t))::double precision FROM %s t", name)).Row().Scan(&s.avg))
		return s
	}
	oldSize, newSize := relationSize("public.audit_conns"), relationSize("public.audit_conn_action_candidate")
	if oldSize.indexes != newSize.indexes {
		t.Fatal("A/B changed original index count")
	}
	p95 := func(samples []time.Duration) time.Duration {
		sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
		return samples[(95*len(samples)+99)/100-1]
	}
	t.Logf("schema old=%s candidate=%s ordinary view; 21000 complete rows exact; legacy empty/unknown exact; date/owner/action filters unchanged", actualType, candidateType)
	t.Logf("synthetic write ABBA/BAAB n=%d/%d p95=%s/%s PGSTAT exec_ms=%.3f/%.3f WAL=%d/%d bytes", len(oldWrite), len(newWrite), p95(oldWrite), p95(newWrite), oldWriteStats.exec, newWriteStats.exec, oldWriteStats.wal, newWriteStats.wal)
	t.Logf("synthetic bounded read ABBA/BAAB n=%d/%d p95=%s/%s PGSTAT exec_ms=%.3f/%.3f", len(oldReads), len(newReads), p95(oldReads), p95(newReads), oldReadStats.exec, newReadStats.exec)
	t.Logf("old heap/index/total=%d/%d/%d candidate=%d/%d/%d, indexes=%d/%d avg row=%.2f/%.2f", oldSize.heap, oldSize.index, oldSize.total, newSize.heap, newSize.index, newSize.total, oldSize.indexes, newSize.indexes, oldSize.avg, newSize.avg)
	t.Log("Synthetic measurement only; no product migration or inferred production gain; nullable legacy field, alignment and index/WAL overhead must be assessed.")
}
