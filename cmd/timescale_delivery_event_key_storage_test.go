package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/sirupsen/logrus"
)

// Fixture-only tagged representation. Canonical lower-case SHA256 hex is raw
// 32 bytes with a leading zero. All other existing exact UTF-8 text gets tag
// one. This avoids case folding as well as collisions between legacy and hash
// forms, without any second nullable legacy column.
func fixtureCanonicalEventKey(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range []byte(s) {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
func fixtureEncodeEventKey(s string) []byte {
	if fixtureCanonicalEventKey(s) {
		b, _ := hex.DecodeString(s)
		return append([]byte{0}, b...)
	}
	return append([]byte{1}, []byte(s)...)
}
func fixtureDecodeEventKey(b []byte) (string, bool) {
	if len(b) == 0 {
		return "", false
	}
	if b[0] == 0 && len(b) == 33 {
		return hex.EncodeToString(b[1:]), true
	}
	if b[0] == 1 && utf8.Valid(b[1:]) && !bytes.Contains(b[1:], []byte{0}) {
		s := string(b[1:])
		return s, !fixtureCanonicalEventKey(s)
	}
	return "", false
}
func fixtureDigestKey(i int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("fixture-key:%d", i)))
	return hex.EncodeToString(sum[:])
}
func TestDeliveryEventKeyCandidateMapping(t *testing.T) {
	values := []string{"", strings.Repeat("a", 64), strings.Repeat("A", 64), "旧键：历史消息", "legacy-first", strings.Repeat("x", 32), fixtureDigestKey(19)}
	seen := map[string]bool{}
	for _, s := range values {
		encoded := fixtureEncodeEventKey(s)
		if seen[string(encoded)] {
			t.Fatal("distinct strings collided")
		}
		seen[string(encoded)] = true
		got, ok := fixtureDecodeEventKey(encoded)
		if !ok || got != s {
			t.Fatal("exact event key string lost")
		}
		visible, err := json.Marshal(&model.NotificationDelivery{EventKey: got})
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(visible, &fields) != nil {
			t.Fatal("notification JSON decode")
		}
		var label string
		if json.Unmarshal(fields["event_key"], &label) != nil || label != s {
			t.Fatal("notification JSON event_key changed")
		}
		hidden, err := json.Marshal(&model.PushDelivery{EventKey: got})
		if err != nil {
			t.Fatal(err)
		}
		fields = nil
		if json.Unmarshal(hidden, &fields) != nil {
			t.Fatal("push JSON decode")
		}
		if _, ok := fields["event_key"]; ok {
			t.Fatal("internal push event key became public")
		}
		if fixtureCanonicalEventKey(s) && len(encoded) != 33 {
			t.Fatal("canonical digest width changed")
		}
	}
}

func TestRuntimeTimescaleDeliveryEventKeyStorageABBA(t *testing.T) {
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_TIMESCALE_EVENT_KEY_DSN", "rustdesk_gate_event_key")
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
	if name != "rustdesk_gate_event_key" || version < 180000 || version >= 190000 || extensions != 2 {
		t.Fatal("fresh exact PG18 Timescale fixture required")
	}
	must(db.AutoMigrate(&model.PushDelivery{}, &model.NotificationDelivery{}))
	type lane struct {
		model, candidate, view, scopeColumn, event string
		max                                        int
		push                                       bool
	}
	lanes := []lane{
		{"push_deliveries", "push_event_key_candidate", "push_event_key_readable", "channel_id", "device.online", 64, true},
		{"notification_deliveries", "notification_event_key_candidate", "notification_event_key_readable", "recipient", "login.failure", 80, false},
	}
	day := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	order := []int{0, 1, 1, 0, 1, 0, 0, 1}
	ident := regexp.MustCompile("^[a-z_][a-z_0-9]*$")
	type pgstat struct {
		calls, wal int64
		exec       float64
	}
	stat := func(prefix string) pgstat {
		var s pgstat
		must(db.Raw("SELECT COALESCE(sum(calls),0)::bigint,COALESCE(sum(wal_bytes),0)::bigint,COALESCE(sum(total_exec_time),0)::double precision FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND query LIKE ?", prefix+"%").Row().Scan(&s.calls, &s.wal, &s.exec))
		return s
	}
	diff := func(a, b pgstat) pgstat { return pgstat{b.calls - a.calls, b.wal - a.wal, b.exec - a.exec} }
	p95 := func(x []time.Duration) time.Duration {
		sort.Slice(x, func(i, j int) bool { return x[i] < x[j] })
		return x[(95*len(x)+99)/100-1]
	}
	for _, l := range lanes {
		old, newName, view := "public."+l.model, "public."+l.candidate, "public."+l.view
		must(db.Exec("CREATE TABLE " + newName + " (LIKE " + old + " INCLUDING ALL)").Error)
		// Work solely on a fresh synthetic candidate. ALTER rewrites the existing
		// unique index with the same original key columns and BYTEA equality.
		sqlEncode := "CASE WHEN char_length(event_key)=64 AND event_key ~ '^[0-9a-f]+$' THEN decode('00','hex')||decode(event_key,'hex') ELSE decode('01','hex')||convert_to(event_key,'UTF8') END"
		must(db.Exec("ALTER TABLE " + newName + " ALTER COLUMN event_key TYPE bytea USING (" + sqlEncode + ")").Error)
		check := fmt.Sprintf(`CHECK (CASE WHEN octet_length(event_key)=0 THEN false
		WHEN get_byte(event_key,0)=0 THEN octet_length(event_key)=33
		WHEN get_byte(event_key,0)=1 THEN char_length(convert_from(substring(event_key from 2),'UTF8'))<=%d
		  AND NOT (char_length(convert_from(substring(event_key from 2),'UTF8'))=64 AND convert_from(substring(event_key from 2),'UTF8') ~ '^[0-9a-f]+$')
		ELSE false END)`, l.max)
		must(db.Exec("ALTER TABLE " + newName + " ADD " + check).Error)
		var typ string
		must(db.Raw("SELECT data_type FROM information_schema.columns WHERE table_schema='public' AND table_name=? AND column_name='event_key'", l.candidate).Row().Scan(&typ))
		if typ != "bytea" {
			t.Fatal("candidate must physically use BYTEA")
		}
		var cols []string
		must(db.Raw("SELECT column_name FROM information_schema.columns WHERE table_schema='public' AND table_name=? ORDER BY ordinal_position", l.model).Scan(&cols).Error)
		var fields, proj, src []string
		for _, col := range cols {
			if !ident.MatchString(col) {
				t.Fatal("unexpected fixture field")
			}
			q := `"` + col + `"`
			fields = append(fields, q)
			if col == "event_key" {
				proj = append(proj, "CASE get_byte(event_key,0) WHEN 0 THEN encode(substring(event_key from 2),'hex') ELSE convert_from(substring(event_key from 2),'UTF8') END AS event_key")
				src = append(src, sqlEncode)
			} else {
				proj = append(proj, q)
				src = append(src, q)
			}
		}
		must(db.Exec("CREATE VIEW " + view + " AS SELECT " + strings.Join(proj, ",") + " FROM " + newName).Error)
		var kind string
		must(db.Raw("SELECT relkind::text FROM pg_class WHERE oid=?::regclass", view).Row().Scan(&kind))
		if kind != "v" {
			t.Fatal("view must not materialize")
		}

		// Current normal generators output a lowercase 64-character SHA256.
		// Legacy edge rows are explicit synthetic unknowns, not inferred live.
		keySQL := `CASE g WHEN 1 THEN '' WHEN 2 THEN repeat('a',64) WHEN 3 THEN repeat('A',64)
		 WHEN 4 THEN '旧键：历史消息' WHEN 5 THEN 'legacy-first' WHEN 6 THEN repeat('x',32)
		 ELSE encode(sha256(convert_to('fixture-key:'||g::text,'UTF8')),'hex') END`
		statusSQL := "CASE WHEN g%10=0 THEN 'failed' ELSE 'pending' END"
		if l.push {
			must(db.Exec("INSERT INTO " + old + "(id,channel_id,user_id,event_type,event_key,title,body,payload,status,attempts,next_attempt_at,last_error,created_at,updated_at) SELECT g,CASE WHEN g<=6 THEN 1 ELSE 1+g%100 END,77,'device.online'," + keySQL + ",'普通通知','合成普通消息',''," + statusSQL + ",1,1797283200,'',TIMESTAMP '2026-12-15 12:00:00',TIMESTAMP '2026-12-15 12:00:00' FROM generate_series(1,20000) g").Error)
		} else {
			must(db.Exec("INSERT INTO " + old + "(id,event_type,event_key,recipient,subject,body,status,attempts,next_attempt_at,last_error,created_at,updated_at) SELECT g,'login.failure'," + keySQL + ",'fixture-'||(CASE WHEN g<=6 THEN 1 ELSE 1+g%100 END)::text||'@example.test','普通通知','合成普通消息'," + statusSQL + ",1,1797283200,'',TIMESTAMP '2026-12-15 12:00:00',TIMESTAMP '2026-12-15 12:00:00' FROM generate_series(1,20000) g").Error)
		}
		must(db.Exec("INSERT INTO " + newName + " (" + strings.Join(fields, ",") + ") SELECT " + strings.Join(src, ",") + " FROM " + old).Error)
		checkEqual := func(want int64) {
			t.Helper()
			var count, delta int64
			must(db.Raw("SELECT count(*) FROM " + view).Row().Scan(&count))
			must(db.Raw("SELECT count(*) FROM ((SELECT * FROM " + old + " EXCEPT SELECT * FROM " + view + ") UNION ALL (SELECT * FROM " + view + " EXCEPT SELECT * FROM " + old + ")) d").Row().Scan(&delta))
			if count != want || delta != 0 {
				t.Fatalf("%s exact API/view parity count=%d delta=%d", l.model, count, delta)
			}
		}
		checkEqual(20000)

		scope := func(i int) any {
			if l.push {
				return i
			}
			return fmt.Sprintf("fixture-%d@example.test", i)
		}
		insert := func(table string) string {
			if l.push {
				return "INSERT INTO " + table + " (id,channel_id,user_id,event_type,event_key,title,body,payload,status,attempts,next_attempt_at,last_error,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT DO NOTHING"
			}
			return "INSERT INTO " + table + " (id,recipient,event_type,event_key,subject,body,status,attempts,next_attempt_at,last_error,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT DO NOTHING"
		}
		write := func(arm, id, scopeID int, key, event, status string) int64 {
			table := old
			var v any = key
			if arm == 1 {
				table = newName
				v = fixtureEncodeEventKey(key)
			}
			var args []any
			if l.push {
				args = []any{id, scope(scopeID), 77, event, v, "普通通知", "合成普通消息", "", status, 1, int64(1797283200), "", day.Add(12 * time.Hour), day.Add(12 * time.Hour)}
			} else {
				args = []any{id, scope(scopeID), event, v, "普通通知", "合成普通消息", status, 1, int64(1797283200), "", day.Add(12 * time.Hour), day.Add(12 * time.Hour)}
			}
			r := db.Exec(insert(table), args...)
			must(r.Error)
			return r.RowsAffected
		}
		// Assert exact duplicate behavior under each original composite unique key;
		// a case-distinct historical value must not collapse, and another scope
		// or event category with the same key remains independently deliverable.
		for arm := 0; arm < 2; arm++ {
			for i, key := range []string{"", strings.Repeat("a", 64), strings.Repeat("A", 64), "旧键：历史消息", "legacy-first", strings.Repeat("x", 32)} {
				if write(arm, 30000+i, 1, key, l.event, "pending") != 0 {
					t.Fatal("duplicate legacy key accepted")
				}
			}
			if write(arm, 30010, 2, strings.Repeat("a", 64), l.event, "pending") != 1 || write(arm, 30011, 1, strings.Repeat("a", 64), "test.manual", "pending") != 1 {
				t.Fatal("composite independent scope or event collapsed")
			}
		}
		checkEqual(20002)
		prefix := func(table string) string { return "INSERT INTO " + table + " (" }
		starts := [2]pgstat{stat(prefix(old)), stat(prefix(newName))}
		offsets := [2]int{}
		var writes, reads, retries [2][]time.Duration
		for _, arm := range order {
			for n := 0; n < 250; n++ {
				offsets[arm]++
				i := 20000 + offsets[arm]
				start := time.Now()
				if write(arm, i, 1+i%100, fixtureDigestKey(i), l.event, "pending") != 1 {
					t.Fatal("ordinary unique write not accepted")
				}
				writes[arm] = append(writes[arm], time.Since(start))
			}
		}
		ws := [2]pgstat{diff(starts[0], stat(prefix(old))), diff(starts[1], stat(prefix(newName)))}
		if ws[0].calls != 1000 || ws[1].calls != 1000 || ws[0].wal <= 0 || ws[1].wal <= 0 {
			t.Fatalf("unexpected write PGSTAT: %v", ws)
		}
		checkEqual(21002)

		must(db.Exec("ANALYZE " + old).Error)
		must(db.Exec("ANALYZE " + newName).Error)
		lookupSQL := func(table string) string {
			return "SELECT id FROM " + table + " WHERE " + l.scopeColumn + "=? AND event_type=? AND event_key=?"
		}
		lookup := func(arm, id, scopeID int, key string) {
			table := old
			var v any = key
			if arm == 1 {
				table = newName
				v = fixtureEncodeEventKey(key)
			}
			var got int64
			must(db.Raw(lookupSQL(table), scope(scopeID), l.event, v).Row().Scan(&got))
			if got != int64(id) {
				t.Fatal("unique ordinary lookup lost identity")
			}
		}
		readPrefix := func(table string) string { return "SELECT id FROM " + table + " WHERE " + l.scopeColumn + "=" }
		starts = [2]pgstat{stat(readPrefix(old)), stat(readPrefix(newName))}
		for _, arm := range order {
			for n := 0; n < 100; n++ {
				i := 100 + n
				start := time.Now()
				lookup(arm, i, 1+i%100, fixtureDigestKey(i))
				reads[arm] = append(reads[arm], time.Since(start))
			}
		}
		rs := [2]pgstat{diff(starts[0], stat(readPrefix(old))), diff(starts[1], stat(readPrefix(newName)))}
		if rs[0].calls != 400 || rs[1].calls != 400 {
			t.Fatalf("unexpected indexed lookup calls: %v", rs)
		}

		retrySQL := func(table string) string {
			if l.push {
				return "UPDATE " + table + " SET status='pending',attempts=0,last_error='',next_attempt_at=0,updated_at=TIMESTAMP '2026-12-15 12:01:00' WHERE id=? AND user_id=77 AND status='failed'"
			}
			return "UPDATE " + table + " SET status='pending',attempts=0,last_error='',next_attempt_at=1797283201,updated_at=TIMESTAMP '2026-12-15 12:01:00' WHERE id=? AND status='failed'"
		}
		retryPrefix := func(table string) string { return "UPDATE " + table + " SET status=" }
		starts = [2]pgstat{stat(retryPrefix(old)), stat(retryPrefix(newName))}
		offsets = [2]int{}
		for _, arm := range order {
			table := old
			if arm == 1 {
				table = newName
			}
			for n := 0; n < 25; n++ {
				offsets[arm]++
				id := 10 * offsets[arm]
				start := time.Now()
				r := db.Exec(retrySQL(table), id)
				must(r.Error)
				if r.RowsAffected != 1 {
					t.Fatal("normal retry failed to transition one eligible row")
				}
				retries[arm] = append(retries[arm], time.Since(start))
			}
		}
		ts := [2]pgstat{diff(starts[0], stat(retryPrefix(old))), diff(starts[1], stat(retryPrefix(newName)))}
		if ts[0].calls != 100 || ts[1].calls != 100 || ts[0].wal <= 0 || ts[1].wal <= 0 {
			t.Fatalf("unexpected retry PGSTAT: %v", ts)
		}
		checkEqual(21002)
		// Date-filtered ordinary delivery summary stays equivalent; no delivery
		// worker or network sending function is called in this test.
		list := func(table string) []int64 {
			var ids []int64
			must(db.Raw("SELECT id FROM "+table+" WHERE status=? AND created_at>=? AND created_at<? ORDER BY id DESC LIMIT 100", "pending", day, day.AddDate(0, 0, 1)).Scan(&ids).Error)
			return ids
		}
		if !reflect.DeepEqual(list(old), list(view)) {
			t.Fatal("ordinary delivery date/status view differs")
		}

		type size struct {
			heap, index, total int64
			n                  int
			avg                float64
		}
		sizes := func(table string) size {
			var s size
			must(db.Raw("SELECT pg_table_size(?::regclass),pg_indexes_size(?::regclass),pg_total_relation_size(?::regclass),(SELECT count(*) FROM pg_index WHERE indrelid=?::regclass)", table, table, table, table).Row().Scan(&s.heap, &s.index, &s.total, &s.n))
			must(db.Raw("SELECT avg(pg_column_size(t))::double precision FROM " + table + " t").Row().Scan(&s.avg))
			return s
		}
		a, b := sizes(old), sizes(newName)
		if a.n != b.n {
			t.Fatal("A/B changed original index count")
		}
		t.Logf("%s: 21002 full rows/view exact, legacy empty/case/Unicode/dedup scope exact, date/status and retries exact", l.model)
		t.Logf("%s write ABBA/BAAB n=1000/1000 p95=%s/%s PGSTAT exec_ms=%.3f/%.3f WAL=%d/%d", l.model, p95(writes[0]), p95(writes[1]), ws[0].exec, ws[1].exec, ws[0].wal, ws[1].wal)
		t.Logf("%s unique lookup ABBA/BAAB n=400/400 p95=%s/%s PGSTAT exec_ms=%.3f/%.3f", l.model, p95(reads[0]), p95(reads[1]), rs[0].exec, rs[1].exec)
		t.Logf("%s retry ABBA/BAAB n=100/100 p95=%s/%s PGSTAT exec_ms=%.3f/%.3f WAL=%d/%d", l.model, p95(retries[0]), p95(retries[1]), ts[0].exec, ts[1].exec, ts[0].wal, ts[1].wal)
		t.Logf("%s old heap/index/total=%d/%d/%d candidate=%d/%d/%d indexes=%d/%d avg row=%.2f/%.2f", l.model, a.heap, a.index, a.total, b.heap, b.index, b.total, a.n, b.n, a.avg, b.avg)
	}
	t.Log("Synthetic measurement only, no product schema changes or real event or email/push delivery.")
}
