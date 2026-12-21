package service

import (
	"fmt"
	"net/url"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Native test-only measurement for the existing address book list and write
// services. No product migration, authentication, or real account/device data.
func TestNativeAddressBookActivePageIndex(t *testing.T) {
	dsn := os.Getenv("RUSTDESK_TEST_ADDRESSBOOK_INDEX_DSN")
	if dsn == "" {
		t.Skip("isolated native fixture only")
	}
	u, e := url.Parse(dsn)
	if e != nil || u.Scheme != "postgres" || u.Hostname() != "127.0.0.1" || u.Path != "/rustdesk_gate_ab_index" || u.User == nil || u.User.Username() != "rustdesk" || u.RawQuery != "sslmode=disable" {
		t.Fatal("fixture database guard")
	}
	p, e := strconv.Atoi(u.Port())
	if e != nil || p < 1 || p > 65535 {
		t.Fatal("loopback port guard")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent), DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal("fixture unavailable")
	}
	conn, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	conn.SetMaxIdleConns(1)
	conn.SetMaxOpenConns(1)
	old := DB
	DB = db
	defer func() { DB = old }()
	must := func(sql string, args ...interface{}) {
		t.Helper()
		if e := db.Exec(sql, args...).Error; e != nil {
			t.Fatal(e)
		}
	}
	var name string
	if e := db.Raw("SELECT current_database()").Scan(&name).Error; e != nil || name != "rustdesk_gate_ab_index" {
		t.Fatal("wrong fixture")
	}
	var n int64
	if e := db.Raw("SELECT count(*) FROM pg_extension WHERE extname IN ('timescaledb','pg_stat_statements')").Scan(&n).Error; e != nil || n != 2 {
		t.Fatal("native extensions absent")
	}
	if e := db.Raw("SELECT count(*) FROM information_schema.tables WHERE table_schema='public' AND table_name IN ('address_books','address_book_collections','users')").Scan(&n).Error; e != nil || n != 0 {
		t.Fatal("fresh fixture required")
	}
	if e := db.AutoMigrate(&model.User{}, &model.AddressBookCollection{}, &model.AddressBook{}); e != nil {
		t.Fatal(e)
	}
	var indexes []string
	if e := db.Raw("SELECT indexdef FROM pg_indexes WHERE schemaname='public' AND tablename='address_books' ORDER BY indexname").Scan(&indexes).Error; e != nil {
		t.Fatal(e)
	}
	t.Logf("actual model-migrated address_books indexes=%v", indexes)
	if len(indexes) != 5 {
		t.Fatalf("unexpected existing fixture indexes: %d", len(indexes))
	}
	// Only synthetic owner rows required by the existing restore service; no login.
	users := make([]model.User, 100)
	ordinary := false
	for i := range users {
		users[i] = model.User{IdModel: model.IdModel{Id: uint(i + 1)}, Username: fmt.Sprintf("synthetic-owner-%d", i+1), IsAdmin: &ordinary}
	}
	if e := db.CreateInBatches(users, 100).Error; e != nil {
		t.Fatal(e)
	}
	for _, col := range []model.AddressBookCollection{{IdModel: model.IdModel{Id: 1001}, UserId: 3, Name: "synthetic class"}, {IdModel: model.IdModel{Id: 1002}, UserId: 1, Name: "synthetic other class"}} {
		v := col
		if e := db.Create(&v).Error; e != nil {
			t.Fatal(e)
		}
	}
	// 5000 active default rows, 500 archived, a smaller ordinary owner, a
	// non-default collection, and many owners reusing the zero collection.
	// md5 ordering interleaves global row_id values; no clustered owner shortcut.
	must(`WITH population(owner,collection,seq,archived) AS (
 SELECT 1,0,g,g>5000 FROM generate_series(1,5500) g UNION ALL
 SELECT 2,0,g,g>30 FROM generate_series(1,40) g UNION ALL
 SELECT 3,1001,g,g>1000 FROM generate_series(1,1100) g UNION ALL
 SELECT 1,1002,g,false FROM generate_series(1,120) g UNION ALL
 SELECT o,0,g,g>300 FROM generate_series(4,100) o CROSS JOIN generate_series(1,330) g)
 INSERT INTO address_books(id,user_id,collection_id,alias,hostname,username,platform,tags,created_at,updated_at,deleted_at)
 SELECT 'synthetic-'||owner||'-'||collection||'-'||seq,owner,collection,'ordinary alias','ordinary host','ordinary user','Linux','[]',timestamp '2026-12-01',timestamp '2026-12-01',CASE WHEN archived THEN timestamp '2026-12-02' ELSE NULL END FROM population
 ORDER BY md5(owner::text||':'||collection::text||':'||seq::text)`)
	must("VACUUM (ANALYZE) address_books")
	svc := &AddressBookService{}
	toggle := func(on bool) {
		must("DROP INDEX IF EXISTS review_ab_owner_collection_row_active")
		if on {
			must("CREATE INDEX review_ab_owner_collection_row_active ON address_books(user_id,collection_id,row_id) WHERE deleted_at IS NULL")
		}
	}
	type sizeInfo struct{ Heap, Indexes, Total int64 }
	size := func() sizeInfo {
		var s sizeInfo
		if e := db.Raw("SELECT pg_relation_size('address_books') AS heap,pg_indexes_size('address_books') AS indexes,pg_total_relation_size('address_books') AS total").Scan(&s).Error; e != nil {
			t.Fatal(e)
		}
		return s
	}
	before := size()
	toggle(true)
	after := size()
	toggle(false)
	t.Logf("same untouched dataset physical bytes old=%+v proposed=%+v", before, after)
	type scenario struct {
		name                           string
		owner, collection, page, limit uint
		total                          int64
	}
	scenarios := []scenario{{"large-first", 1, 0, 1, 100, 5000}, {"large-deep", 1, 0, 45, 100, 5000}, {"native-first-1000", 1, 0, 1, 1000, 5000}, {"small-reused-zero", 2, 0, 1, 100, 30}, {"nondefault-deep", 3, 1001, 8, 100, 1000}}
	read := func(s scenario) []uint {
		t.Helper()
		res, e := svc.ListWithError(s.page, s.limit, func(tx *gorm.DB) { tx.Where("user_id = ? AND collection_id = ?", s.owner, s.collection) })
		if e != nil || res.Total != s.total || res.Page != int64(s.page) || res.PageSize != int64(s.limit) {
			t.Fatalf("ordinary count/page mismatch %s", s.name)
		}
		ids := make([]uint, len(res.AddressBooks))
		for i, v := range res.AddressBooks {
			if v.UserId != s.owner || v.CollectionId != s.collection || v.DeletedAt.Valid || (i > 0 && v.RowId <= ids[i-1]) {
				t.Fatal("ordinary owner, active status or order changed")
			}
			ids[i] = v.RowId
		}
		return ids
	}
	expected := make(map[string][]uint)
	for _, s := range scenarios {
		expected[s.name] = read(s)
		if len(expected[s.name]) == 0 {
			t.Fatal("invalid fixture")
		}
	}
	empty := scenario{"empty", 2, 1001, 1, 100, 0}
	if len(read(empty)) != 0 {
		t.Fatal("true empty changed")
	}
	toggle(true)
	if len(read(empty)) != 0 {
		t.Fatal("true empty changed with index")
	}
	toggle(false)
	type stats struct {
		Fingerprints, Calls, Rows int64
		Exec, WAL                 float64
		Fingerprint               string
	}
	getStats := func() stats {
		var s stats
		if e := db.Raw("SELECT count(*) AS fingerprints,COALESCE(sum(calls),0) AS calls,COALESCE(sum(rows),0) AS rows,COALESCE(sum(total_exec_time),0) AS exec,COALESCE(sum(wal_bytes),0) AS wal,COALESCE(string_agg(queryid::text,',' ORDER BY queryid),'') AS fingerprint FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND (query ILIKE '%address_books%' OR query ILIKE '%\"users\"%') AND query NOT ILIKE '%pg_stat_statements%' AND (lower(ltrim(query)) LIKE 'select%' OR lower(ltrim(query)) LIKE 'insert%' OR lower(ltrim(query)) LIKE 'update%' OR lower(ltrim(query)) LIKE 'delete%')").Scan(&s).Error; e != nil {
			t.Fatal(e)
		}
		return s
	}
	pctl := func(samples []time.Duration, p float64) time.Duration {
		a := append([]time.Duration(nil), samples...)
		sort.Slice(a, func(i, j int) bool { return a[i] < a[j] })
		return a[int(p*float64(len(a)-1)+0.999999)]
	}
	type accum struct {
		times       []time.Duration
		Calls, Rows int64
		Exec, WAL   float64
		fingerprint string
	}
	add := func(a *accum, block []time.Duration, st stats) {
		a.times = append(a.times, block...)
		a.Calls += st.Calls
		a.Rows += st.Rows
		a.Exec += st.Exec
		a.WAL += st.WAL
		if a.fingerprint == "" {
			a.fingerprint = st.Fingerprint
		} else if a.fingerprint != st.Fingerprint {
			t.Fatal("ordinary SQL fingerprint drift")
		}
	}
	report := func(label string, a [2]accum) {
		if a[0].fingerprint != a[1].fingerprint || a[0].Calls != a[1].Calls || a[0].Rows != a[1].Rows {
			t.Fatalf("ordinary workload changed %s", label)
		}
		x, y := pctl(a[0].times, .95), pctl(a[1].times, .95)
		t.Logf("summary %s old-p50=%s old-p95=%s new-p50=%s new-p95=%s p95-delta=%.2f%% pgstat old-calls=%d new-calls=%d old-rows=%d new-rows=%d old-exec-ms=%.5f new-exec-ms=%.5f old-wal=%.0f new-wal=%.0f", label, pctl(a[0].times, .50), x, pctl(a[1].times, .50), y, (float64(y)/float64(x)-1)*100, a[0].Calls, a[1].Calls, a[0].Rows, a[1].Rows, a[0].Exec, a[1].Exec, a[0].WAL, a[1].WAL)
		if strings.HasPrefix(label, "write/") && (float64(y) > 1.05*float64(x) || a[1].Exec > 1.05*a[0].Exec) {
			t.Logf("HOLD measured write regression exceeds 5%% engineering guard for %s; CI success is not adoption", label)
		}
	}
	explain := func(label string, sql string, args ...interface{}) {
		rows, e := db.Raw("EXPLAIN (ANALYZE,BUFFERS) "+sql, args...).Rows()
		if e != nil {
			t.Fatal(e)
		}
		defer rows.Close()
		var plan []string
		for rows.Next() {
			var line string
			if e := rows.Scan(&line); e != nil {
				t.Fatal(e)
			}
			plan = append(plan, line)
		}
		if e := rows.Err(); e != nil {
			t.Fatal(e)
		}
		t.Logf("plan %s %s", label, strings.Join(plan, " | "))
	}
	lanes := []int{0, 1, 1, 0, 1, 0, 0, 1}
	const readBlock = 30
	results := make(map[string][2]accum)
	for b, lane := range lanes {
		toggle(lane == 1)
		for _, s := range scenarios {
			if b == 0 || b == 1 {
				explain(fmt.Sprintf("lane=%d/%s/count", lane, s.name), "SELECT count(*) FROM address_books WHERE user_id=? AND collection_id=? AND deleted_at IS NULL", s.owner, s.collection)
				explain(fmt.Sprintf("lane=%d/%s/page", lane, s.name), "SELECT * FROM address_books WHERE user_id=? AND collection_id=? AND deleted_at IS NULL ORDER BY row_id ASC LIMIT ? OFFSET ?", s.owner, s.collection, s.limit, (s.page-1)*s.limit)
			}
			for i := 0; i < 3; i++ {
				if !reflect.DeepEqual(read(s), expected[s.name]) {
					t.Fatal("warm read differs")
				}
			}
			must("SELECT pg_stat_statements_reset()")
			vals := make([]time.Duration, readBlock)
			for i := range vals {
				start := time.Now()
				got := read(s)
				vals[i] = time.Since(start)
				if !reflect.DeepEqual(got, expected[s.name]) {
					t.Fatal("count/page changed")
				}
			}
			st := getStats()
			if st.Fingerprints != 2 || st.Calls != readBlock*2 || st.Rows != int64(readBlock*(len(expected[s.name])+1)) {
				t.Fatalf("ordinary read SQL changed: %+v", st)
			}
			a := results[s.name]
			add(&a[lane], vals, st)
			results[s.name] = a
			t.Logf("read block=%d lane=%d scenario=%s p95=%s pgstat=%+v", b, lane, s.name, pctl(vals, .95), st)
		}
	}
	for _, s := range scenarios {
		report("read/"+s.name, results[s.name])
	}
	// Prove the ordinary unchanged default sync still emits zero write SQL.
	for _, lane := range []int{0, 1} {
		toggle(lane == 1)
		r, e := svc.ListWithError(1, 100, func(tx *gorm.DB) { tx.Where("user_id=? AND collection_id=0", uint(2)) })
		if e != nil {
			t.Fatal(e)
		}
		must("SELECT pg_stat_statements_reset()")
		if e := svc.UpdateAddressBook(r.AddressBooks, 2); e != nil {
			t.Fatal(e)
		}
		var writes int64
		if e := db.Raw("SELECT COALESCE(sum(calls),0) FROM pg_stat_statements WHERE query ILIKE '%address_books%' AND query NOT ILIKE '%pg_stat_statements%' AND (lower(ltrim(query)) LIKE 'insert%' OR lower(ltrim(query)) LIKE 'update%' OR lower(ltrim(query)) LIKE 'delete%')").Scan(&writes).Error; e != nil || writes != 0 {
			t.Fatal("identical sync additional write")
		}
		t.Logf("lane=%d ordinary unchanged 30-row sync address-book writes=0", lane)
	}
	// Real normal service writes, distinct synthetic entries across ABBA+BAAB.
	const writeBlock = 60
	writeResults := make(map[string][2]accum)
	for b, lane := range lanes {
		toggle(lane == 1)
		rows := make([]model.AddressBook, writeBlock)
		for i := range rows {
			rows[i] = model.AddressBook{Id: fmt.Sprintf("synthetic-new-%d-%d", b, i), UserId: 1, CollectionId: 0, Alias: "ordinary", Hostname: "ordinary", Username: "ordinary", Platform: "Linux", Tags: []byte("[]")}
		}
		works := []struct {
			name  string
			calls int64
			run   func(*model.AddressBook) error
		}{{"insert", 1, svc.AddAddressBook}, {"edit-alias", 1, func(r *model.AddressBook) error {
			r.Alias = "changed ordinary"
			return svc.UpdateFields(r, 1, []string{"alias"})
		}}, {"soft-delete", 1, svc.Delete}, {"restore", 4, func(r *model.AddressBook) error { return RestoreAddressBookEntry(1, r.RowId) }}}
		for _, w := range works {
			must("SELECT pg_stat_statements_reset()")
			vals := make([]time.Duration, writeBlock)
			for i := range rows {
				start := time.Now()
				e := w.run(&rows[i])
				vals[i] = time.Since(start)
				if e != nil {
					t.Fatalf("ordinary write %s failed: %v", w.name, e)
				}
			}
			st := getStats()
			if st.Calls != w.calls*writeBlock || st.Rows != w.calls*writeBlock || st.Fingerprints != w.calls {
				t.Fatalf("ordinary %s statement count changed: %+v", w.name, st)
			}
			a := writeResults[w.name]
			add(&a[lane], vals, st)
			writeResults[w.name] = a
			t.Logf("write block=%d lane=%d scenario=%s p95=%s pgstat=%+v", b, lane, w.name, pctl(vals, .95), st)
			ids := make([]uint, len(rows))
			for i, v := range rows {
				ids[i] = v.RowId
			}
			var n int64
			query := db.Model(&model.AddressBook{}).Where("user_id=1 AND collection_id=0 AND row_id IN ?", ids)
			if e := query.Count(&n).Error; e != nil {
				t.Fatal(e)
			}
			want := int64(writeBlock)
			if w.name == "soft-delete" {
				want = 0
			}
			if n != want {
				t.Fatal("normal active/archived state differs")
			}
		}
	}
	for _, label := range []string{"insert", "edit-alias", "soft-delete", "restore"} {
		report("write/"+label, writeResults[label])
	}
	toggle(false)
	t.Log("Synthetic fixture only. Any material or unproven write degradation remains HOLD; do not promote an index solely on read benefit.")
}
