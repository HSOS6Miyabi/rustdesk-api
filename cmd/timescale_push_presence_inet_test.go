package main

import (
	"fmt"
	"io"
	"net/netip"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/sirupsen/logrus"
)

// Fixture only: preserve exact original text when a parsed host address has
// noncanonical spelling, or when a historical value isn't a host IP at all.
// Empty is explicit (both NULL), not a guessed address or unknown sentinel.
func fixturePresenceIP(s string) (addr, raw *string) {
	if s == "" {
		return nil, nil
	}
	ip, e := netip.ParseAddr(s)
	if e != nil || ip.Zone() != "" {
		return nil, &s
	}
	canonical := ip.String()
	if canonical != s {
		return &canonical, &s
	}
	return &canonical, nil
}
func fixturePresenceLabel(addr, raw *string) string {
	if raw != nil {
		return *raw
	}
	if addr != nil {
		return *addr
	}
	return ""
}
func TestPresenceIPCandidateMapping(t *testing.T) {
	for _, s := range []string{"", "192.0.2.5", "2001:db8::2", "2001:0DB8:0000:0000:0000:0000:0000:0002", "::ffff:192.0.2.5", "192.0.2.001", "192.0.2.9/24", "fe80::1%fixture", "历史地址"} {
		a, b := fixturePresenceIP(s)
		if fixturePresenceLabel(a, b) != s {
			t.Fatal("exact ordinary or historical display changed")
		}
	}
}

func TestRuntimeTimescalePushPresenceINETABBA(t *testing.T) {
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_TIMESCALE_PRESENCE_IP_DSN", "rustdesk_gate_presence_ip")
	requireDisposablePublicTables(t, cfg, 0)
	log := logrus.New()
	log.SetOutput(io.Discard)
	db, e := openRuntimeDatabase(cfg, log)
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(e)
	conn, e := db.DB()
	must(e)
	defer conn.Close()
	var name string
	var version, extensions int
	must(db.Raw("SELECT current_database(),current_setting('server_version_num')::integer,(SELECT count(*) FROM pg_extension WHERE extname IN ('timescaledb','pg_stat_statements'))").Row().Scan(&name, &version, &extensions))
	if name != "rustdesk_gate_presence_ip" || version < 180000 || version >= 190000 || extensions != 2 {
		t.Fatal("fresh exact PG18 Timescale fixture required")
	}
	must(db.AutoMigrate(&model.PushPresence{}))
	const old = "public.push_presences"
	const candidate = "public.push_presence_ip_candidate"
	const view = "public.push_presence_ip_readable"
	must(db.Exec("CREATE TABLE " + candidate + " (LIKE " + old + " INCLUDING ALL)").Error)
	must(db.Exec("ALTER TABLE " + candidate + " DROP COLUMN last_ip, ADD COLUMN last_ip_addr inet, ADD COLUMN last_ip_raw varchar(64)").Error)
	must(db.Exec("ALTER TABLE " + candidate + " ADD CHECK (last_ip_addr IS NULL OR masklen(last_ip_addr)=CASE family(last_ip_addr) WHEN 4 THEN 32 ELSE 128 END)").Error)
	must(db.Exec("ALTER TABLE " + candidate + " ADD CHECK (last_ip_raw IS NULL OR last_ip_raw <> '')").Error)
	// Ordinary readable view restores the original model column sequence,
	// preserves exact legacy strings and exposes normal host() without CIDR.
	var cols []string
	must(db.Raw("SELECT column_name FROM information_schema.columns WHERE table_schema='public' AND table_name='push_presences' ORDER BY ordinal_position").Scan(&cols).Error)
	var projection []string
	for _, col := range cols {
		if col == "last_ip" {
			projection = append(projection, "COALESCE(last_ip_raw,host(last_ip_addr),'') AS last_ip")
		} else {
			switch col {
			case "peer_row_id", "device_id", "online", "last_seen_at", "created_at", "updated_at":
				projection = append(projection, `"`+col+`"`)
			default:
				t.Fatal("unexpected model column")
			}
		}
	}
	must(db.Exec("CREATE VIEW " + view + " AS SELECT " + strings.Join(projection, ",") + " FROM " + candidate).Error)
	var typ, kind string
	must(db.Raw("SELECT data_type FROM information_schema.columns WHERE table_schema='public' AND table_name='push_presence_ip_candidate' AND column_name='last_ip_addr'").Row().Scan(&typ))
	must(db.Raw("SELECT relkind::text FROM pg_class WHERE oid=?::regclass", view).Row().Scan(&kind))
	if typ != "inet" || kind != "v" {
		t.Fatal("candidate must use INET and an ordinary view")
	}

	day := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	baseSeen := day.Unix()
	special := []string{"", "192.0.2.5", "2001:db8::2", "2001:0DB8:0000:0000:0000:0000:0000:0002", "::ffff:192.0.2.5", "192.0.2.001", "192.0.2.9/24", "fe80::1%fixture", "历史地址"}
	ipFor := func(i int) string {
		if i >= 1 && i <= len(special) {
			return special[i-1]
		}
		// Synthetic documentation addresses only; 70% v4, 30% v6.
		if i%10 < 7 {
			return fmt.Sprintf("192.0.2.%d", 1+i%253)
		}
		return fmt.Sprintf("2001:db8::%x", i%65535+1)
	}
	// Application-side mapping for every seed, not an assumed database cast of
	// unvalidated legacy strings. Same peer IDs, rows, values and real indexes.
	for start := 1; start <= 20000; start += 500 {
		var oldArgs, newArgs []any
		for i := start; i < start+500; i++ {
			raw := ipFor(i)
			addr, legacy := fixturePresenceIP(raw)
			device := fmt.Sprintf("fixture-device-%05d", i)
			online := i%10 != 0
			seen := baseSeen + int64(i%120)
			oldArgs = append(oldArgs, i, device, online, seen, raw, day, day)
			newArgs = append(newArgs, i, device, online, seen, addr, legacy, day, day)
		}
		must(db.Exec("INSERT INTO "+old+" (peer_row_id,device_id,online,last_seen_at,last_ip,created_at,updated_at) VALUES "+strings.TrimSuffix(strings.Repeat("(?,?,?,?,?,?,?),", 500), ","), oldArgs...).Error)
		must(db.Exec("INSERT INTO "+candidate+" (peer_row_id,device_id,online,last_seen_at,last_ip_addr,last_ip_raw,created_at,updated_at) VALUES "+strings.TrimSuffix(strings.Repeat("(?,?,?,?,?::inet,?,?,?),", 500), ","), newArgs...).Error)
	}
	checkEqual := func() {
		t.Helper()
		var count, delta int64
		must(db.Raw("SELECT count(*) FROM " + view).Row().Scan(&count))
		must(db.Raw("SELECT count(*) FROM ((SELECT * FROM " + old + " EXCEPT SELECT * FROM " + view + ") UNION ALL (SELECT * FROM " + view + " EXCEPT SELECT * FROM " + old + ")) d").Row().Scan(&delta))
		if count != 20000 || delta != 0 {
			t.Fatalf("ordinary presence raw/inet view lost data: count=%d delta=%d", count, delta)
		}
	}
	checkEqual()

	// The actual ordinary admitted online heartbeat condition is unchanged;
	// no notification, real device, or authorization logic runs in this fixture.
	updateOld := "UPDATE " + old + " SET device_id=?,last_seen_at=?,last_ip=?,updated_at=? WHERE peer_row_id=? AND online=? AND last_seen_at<=?"
	updateNew := "UPDATE " + candidate + " SET device_id=?,last_seen_at=?,last_ip_addr=?::inet,last_ip_raw=?,updated_at=? WHERE peer_row_id=? AND online=? AND last_seen_at<=?"
	change := func(arm, id int, ip string, seen int64) int64 {
		device := fmt.Sprintf("fixture-device-%05d", id)
		if arm == 0 {
			r := db.Exec(updateOld, device, seen, ip, day.Add(time.Minute), id, true, seen)
			must(r.Error)
			return r.RowsAffected
		}
		addr, raw := fixturePresenceIP(ip)
		r := db.Exec(updateNew, device, seen, addr, raw, day.Add(time.Minute), id, true, seen)
		must(r.Error)
		return r.RowsAffected
	}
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
	var writes, reads, deadlines [2][]time.Duration
	order := []int{0, 1, 1, 0, 1, 0, 0, 1}
	offsets := [2]int{}
	starts := [2]pgstat{stat("UPDATE " + old + " SET device_id="), stat("UPDATE " + candidate + " SET device_id=")}
	for _, arm := range order {
		for n := 0; n < 250; n++ {
			offsets[arm]++
			id := 10*offsets[arm] + 1
			// Mix v4/v6 updates evenly within the two lanes, avoid real traffic.
			ip := fmt.Sprintf("192.0.2.%d", 1+id%253)
			if offsets[arm]%10 >= 7 {
				ip = fmt.Sprintf("2001:db8::%x", id)
			}
			start := time.Now()
			if change(arm, id, ip, baseSeen+300) != 1 {
				t.Fatal("ordinary online heartbeat did not update one row")
			}
			writes[arm] = append(writes[arm], time.Since(start))
		}
	}
	ws := [2]pgstat{diff(starts[0], stat("UPDATE "+old+" SET device_id=")), diff(starts[1], stat("UPDATE "+candidate+" SET device_id="))}
	if ws[0].calls != 1000 || ws[1].calls != 1000 || ws[0].wal <= 0 || ws[1].wal <= 0 {
		t.Fatalf("unexpected update calls/WAL: %v", ws)
	}
	for arm := 0; arm < 2; arm++ {
		// A stale normal observation must not regress the last-seen IP; an
		// offline row requires the existing separate transition path.
		if change(arm, 11, "192.0.2.44", baseSeen+1) != 0 || change(arm, 10, "192.0.2.45", baseSeen+500) != 0 {
			t.Fatal("stale/offline ordinary condition changed")
		}
	}
	checkEqual()
	must(db.Exec("ANALYZE " + old).Error)
	must(db.Exec("ANALYZE " + candidate).Error)

	// Actual timeout selection is unordered LIMIT; compare complete eligible
	// rows first (already full view equal), then verify each bounded result
	// belongs to that exact eligible set. Do not fabricate a stable order.
	type presence struct {
		PeerRowID  int64
		DeviceID   string
		LastSeenAt int64
		LastIP     string
	}
	cutoff := baseSeen + 60
	selectExpired := func(table string) string {
		return "SELECT peer_row_id,device_id,last_seen_at,last_ip FROM " + table + " WHERE online=? AND last_seen_at<?"
	}
	var allOld, allNew []presence
	must(db.Raw(selectExpired(old)+" ORDER BY peer_row_id", true, cutoff).Scan(&allOld).Error)
	must(db.Raw(selectExpired(view)+" ORDER BY peer_row_id", true, cutoff).Scan(&allNew).Error)
	if !reflect.DeepEqual(allOld, allNew) || len(allOld) < 100 {
		t.Fatal("expiry candidates or displayed LastIP changed")
	}
	eligible := map[int64]presence{}
	for _, p := range allOld {
		eligible[p.PeerRowID] = p
	}
	minSQL := func(table string) string { return "SELECT MIN(last_seen_at) FROM " + table + " WHERE online=?" }
	var oldMin, newMin int64
	must(db.Raw(minSQL(old), true).Row().Scan(&oldMin))
	must(db.Raw(minSQL(candidate), true).Row().Scan(&newMin))
	if oldMin != newMin {
		t.Fatal("next ordinary deadline changed")
	}

	readPrefix := func(table string) string {
		return "SELECT peer_row_id,device_id,last_seen_at,last_ip FROM " + table + " WHERE online="
	}
	deadlinePrefix := func(table string) string { return "SELECT MIN(last_seen_at) FROM " + table + " WHERE online=" }
	readStart := [2]pgstat{stat(readPrefix(old)), stat(readPrefix(view))}
	deadlineStart := [2]pgstat{stat(deadlinePrefix(old)), stat(deadlinePrefix(candidate))}
	for _, arm := range order {
		table := old
		physical := old
		if arm == 1 {
			table = view
			physical = candidate
		}
		for n := 0; n < 100; n++ {
			var got []presence
			start := time.Now()
			must(db.Raw(selectExpired(table)+" LIMIT 100", true, cutoff).Scan(&got).Error)
			reads[arm] = append(reads[arm], time.Since(start))
			if len(got) != 100 {
				t.Fatal("bounded timeout read count changed")
			}
			for _, p := range got {
				if eligible[p.PeerRowID] != p {
					t.Fatal("expired LastIP or membership changed")
				}
			}
			var deadline int64
			start = time.Now()
			must(db.Raw(minSQL(physical), true).Row().Scan(&deadline))
			deadlines[arm] = append(deadlines[arm], time.Since(start))
			if deadline != oldMin {
				t.Fatal("deadline changed")
			}
		}
	}
	rs := [2]pgstat{diff(readStart[0], stat(readPrefix(old))), diff(readStart[1], stat(readPrefix(view)))}
	ds := [2]pgstat{diff(deadlineStart[0], stat(deadlinePrefix(old))), diff(deadlineStart[1], stat(deadlinePrefix(candidate)))}
	if rs[0].calls != 400 || rs[1].calls != 400 || ds[0].calls != 400 || ds[1].calls != 400 {
		t.Fatalf("unexpected measured reads/deadlines: %v %v", rs, ds)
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
	a, b := sizes(old), sizes(candidate)
	if a.n != b.n {
		t.Fatal("A/B changed indexes")
	}
	t.Log("20000 complete rows exact after 1000/arm heartbeats; legacy empty/expanded/mapped/zone/prefix/invalid/Unicode text exact; stale/offline no write; timeout eligible/display and next deadline equivalent")
	t.Logf("synthetic heartbeat UPDATE n=1000/1000 p95=%s/%s PGSTAT exec_ms=%.3f/%.3f WAL=%d/%d", p95(writes[0]), p95(writes[1]), ws[0].exec, ws[1].exec, ws[0].wal, ws[1].wal)
	t.Logf("synthetic timeout view read n=400/400 p95=%s/%s PGSTAT exec_ms=%.3f/%.3f; deadline read n=400/400 p95=%s/%s exec_ms=%.3f/%.3f", p95(reads[0]), p95(reads[1]), rs[0].exec, rs[1].exec, p95(deadlines[0]), p95(deadlines[1]), ds[0].exec, ds[1].exec)
	t.Logf("old heap/index/total=%d/%d/%d candidate=%d/%d/%d indexes=%d/%d avg row=%.2f/%.2f", a.heap, a.index, a.total, b.heap, b.index, b.total, a.n, b.n, a.avg, b.avg)
	t.Log("Synthetic subscribed, admitted heartbeat scenario only; no production distribution, actual IPs, notifications, product schema or delivery.")
}
