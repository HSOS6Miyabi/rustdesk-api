package service

import (
	"net/url"
	"os"
	"reflect"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/internal/logrange"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/model/custom_types"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Test-only candidate for bounded manual continuation of the existing admin
// previews. No production handler, authorization, retry or migration is changed.
func TestSettingsHistoryKeysetNative(t *testing.T) {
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
	if e = db.AutoMigrate(&model.SystemSettingHistory{}, &model.PushEventOutbox{}, &model.NotificationEventOutbox{}); e != nil {
		t.Fatal(e)
	}
	type kind struct {
		name, table         string
		limit, specialCount int
		firstID             uint
	}
	const high uint = 9007199254740993
	kinds := []kind{{"history", "system_setting_histories", 15, 18, high}, {"push", "push_event_outboxes", 30, 33, high + 100}, {"notification", "notification_event_outboxes", 30, 60, high + 200}}
	for _, k := range kinds {
		switch k.name {
		case "history":
			must("INSERT INTO system_setting_histories(id,actor_id,setting_key,enabled,storage,changed_at) SELECT g,1,'synthetic_key',true,'application',timestamp '2026-01-01 12:00:00'+(g%20)*interval '1 day' FROM generate_series(1,20000) g")
		case "push":
			must("INSERT INTO push_event_outboxes(id,payload,status,created_at,updated_at) SELECT g,'{}',CASE WHEN g%3=0 THEN 'pending' ELSE 'failed' END,timestamp '2026-01-01 12:00:00'+(g%20)*interval '1 day',timestamp '2026-01-01' FROM generate_series(1,20000) g")
		case "notification":
			must("INSERT INTO notification_event_outboxes(id,event,reference,description,status,created_at,updated_at) SELECT g,'synthetic','synthetic','synthetic',CASE WHEN g%3=0 THEN 'retry' ELSE 'failed' END,timestamp '2026-01-01 12:00:00'+(g%20)*interval '1 day',timestamp '2026-01-01' FROM generate_series(1,20000) g")
		}
	}
	insert := func(k kind, id uint, at time.Time, failed bool) {
		t.Helper()
		status := "pending"
		if failed {
			status = "failed"
		}
		tm := model.TimeModel{CreatedAt: custom_types.AutoTime(at), UpdatedAt: custom_types.AutoTime(at)}
		var row interface{}
		switch k.name {
		case "history":
			row = &model.SystemSettingHistory{ID: id, ActorID: 1, SettingKey: "synthetic", Enabled: true, Storage: "application", ChangedAt: at}
		case "push":
			row = &model.PushEventOutbox{IdModel: model.IdModel{Id: id}, TimeModel: tm, Payload: "{}", Status: status}
		case "notification":
			row = &model.NotificationEventOutbox{IdModel: model.IdModel{Id: id}, TimeModel: tm, Event: "synthetic", Reference: "synthetic", Description: "synthetic", Status: status}
		}
		if e := db.Create(row).Error; e != nil {
			t.Fatal(e)
		}
	}
	day := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	for _, k := range kinds {
		for i := 0; i < k.specialCount; i++ {
			at := day.Add(12 * time.Hour)
			if i == 0 {
				at = day
			}
			if i == k.specialCount-1 {
				at = day.Add(24*time.Hour - time.Second)
			}
			insert(k, k.firstID+uint(i), at, true)
		}
		insert(k, k.firstID+80, day.Add(-time.Second), true)
		insert(k, k.firstID+81, day.Add(24*time.Hour), true)
		if k.name != "history" {
			insert(k, k.firstID+82, day.Add(time.Hour), false)
		}
		must("ANALYZE " + k.table)
	}
	bounds, e := logrange.Parse("2026-12-15", "2026-12-15")
	if e != nil {
		t.Fatal(e)
	}
	broad, e := logrange.Parse("2026-01-01", "2026-01-20")
	if e != nil {
		t.Fatal(e)
	}
	sparse, e := logrange.Parse("2026-01-07", "2026-01-07")
	if e != nil {
		t.Fatal(e)
	}
	idsOf := func(rows interface{}) []uint {
		var ids []uint
		switch vs := rows.(type) {
		case []model.SystemSettingHistory:
			for _, v := range vs {
				ids = append(ids, v.ID)
			}
		case []model.PushEventOutbox:
			for _, v := range vs {
				if v.Status != "failed" {
					t.Fatal("push state filter changed")
				}
				ids = append(ids, v.Id)
			}
		case []model.NotificationEventOutbox:
			for _, v := range vs {
				if v.Status != "failed" {
					t.Fatal("notification state filter changed")
				}
				ids = append(ids, v.Id)
			}
		default:
			t.Fatal("unexpected fixture row type")
		}
		return ids
	}
	first := func(k kind, b logrange.Range) ([]uint, error) {
		if k.name == "history" {
			r, e := ListSettingHistoryInRange(k.limit, b)
			return idsOf(r), e
		}
		r, e := FailedOutboxEntriesInRange(k.name, k.limit, b)
		if e != nil {
			return nil, e
		}
		return idsOf(r), nil
	}
	type page struct {
		IDs  []uint
		Next string
	}
	read := func(k kind, b logrange.Range, before string) (out page, err error) {
		// Initial page delegates to exactly the existing query and limit.
		if before == "" {
			out.IDs, err = first(k, b)
		} else {
			id, e := strconv.ParseUint(before, 10, 63)
			if e != nil || id == 0 {
				t.Fatal("invalid synthetic cursor")
			}
			switch k.name {
			case "history":
				var rows []model.SystemSettingHistory
				err = applyLogDateColumn(DB.Model(&model.SystemSettingHistory{}), b, "changed_at").Where("id < ?", id).Order("id DESC").Limit(k.limit).Find(&rows).Error
				out.IDs = idsOf(rows)
			case "push":
				var rows []model.PushEventOutbox
				err = ApplyLogDateRange(DB.Model(&rows), b).Select("id, status, attempts, last_error, created_at").Where("status = ?", "failed").Where("id < ?", id).Order("id DESC").Limit(k.limit).Find(&rows).Error
				out.IDs = idsOf(rows)
			case "notification":
				var rows []model.NotificationEventOutbox
				err = ApplyLogDateRange(DB.Model(&rows), b).Select("id, status, attempts, last_error, created_at").Where("status = ?", "failed").Where("id < ?", id).Order("id DESC").Limit(k.limit).Find(&rows).Error
				out.IDs = idsOf(rows)
			}
		}
		if err == nil && len(out.IDs) == k.limit {
			out.Next = strconv.FormatUint(uint64(out.IDs[len(out.IDs)-1]), 10)
		}
		return
	}
	statsFor := func(k kind) struct {
		Fingerprints, Calls, Rows int64
		Exec, WAL                 float64
		QueryID                   string
	} { t.Helper(); var st struct {
		Fingerprints, Calls, Rows int64
		Exec, WAL                 float64
		QueryID                   string
	}; e := db.Raw("SELECT count(*) AS fingerprints,COALESCE(sum(calls),0) AS calls,COALESCE(sum(rows),0) AS rows,COALESCE(sum(total_exec_time),0) AS exec,COALESCE(sum(wal_bytes),0) AS wal,COALESCE(min(queryid)::text,'') AS query_id FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND query ILIKE ? AND query ILIKE 'SELECT%' AND query NOT ILIKE '%pg_stat_statements%'", "%"+k.table+"%").Scan(&st).Error; if e != nil {
		t.Fatal(e)
	}; return st }
	p95 := func(d []time.Duration) time.Duration {
		sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
		return d[(95*len(d)+99)/100-1]
	}
	for _, k := range kinds {
		t.Run(k.name, func(t *testing.T) {
			expected := make([]uint, 0, k.specialCount)
			for i := k.specialCount - 1; i >= 0; i-- {
				expected = append(expected, k.firstID+uint(i))
			}
			old, e := first(k, bounds)
			if e != nil {
				t.Fatal(e)
			}
			one, e := read(k, bounds, "")
			if e != nil {
				t.Fatal(e)
			}
			if !reflect.DeepEqual(one.IDs, old) || !reflect.DeepEqual(old, expected[:k.limit]) || one.Next != strconv.FormatUint(uint64(expected[k.limit-1]), 10) {
				t.Fatal("first-page identity/cursor changed")
			}
			// A newer legitimate row arrives while the administrator reads the earlier
			// page. It is intentionally not part of the exclusive older-page traversal.
			insert(k, k.firstID+90, day.Add(2*time.Hour), true)
			two, e := read(k, bounds, one.Next)
			if e != nil {
				t.Fatal(e)
			}
			got := append(append([]uint{}, one.IDs...), two.IDs...)
			if !reflect.DeepEqual(got, expected) {
				t.Fatalf("same-day page missed/duplicated rows: got=%d want=%d", len(got), len(expected))
			}
			if k.specialCount == 2*k.limit {
				if two.Next == "" {
					t.Fatal("exactly-full last page has no manual continuation")
				}
				three, e := read(k, bounds, two.Next)
				if e != nil || len(three.IDs) != 0 || three.Next != "" {
					t.Fatal("exactly full end must return explicit empty page, no next")
				}
			} else if two.Next != "" {
				t.Fatal("short final page offered next")
			}
			refreshed, e := read(k, bounds, "")
			if e != nil || refreshed.IDs[0] != k.firstID+90 {
				t.Fatal("manual first-page refresh did not include new row")
			}
			t.Logf("same day %d original rows complete with %d cap, high decimal cursor=%s, newer row excluded in older page, boundary/status/category retained", k.specialCount, k.limit, one.Next)
			// Same first page SQL, calls, rows and WAL. No N+1 or COUNT is introduced.
			var timings [2][]time.Duration
			var fingerprints [2]string
			for _, lane := range []int{0, 1, 1, 0} {
				for j := 0; j < 6; j++ {
					if lane == 0 {
						_, e = first(k, broad)
					} else {
						_, e = read(k, broad, "")
					}
					if e != nil {
						t.Fatal(e)
					}
				}
				must("SELECT pg_stat_statements_reset()")
				for j := 0; j < 120; j++ {
					start := time.Now()
					if lane == 0 {
						_, e = first(k, broad)
					} else {
						_, e = read(k, broad, "")
					}
					if e != nil {
						t.Fatal(e)
					}
					timings[lane] = append(timings[lane], time.Since(start))
				}
				st := statsFor(k)
				if st.Fingerprints != 1 || st.Calls != 120 || st.Rows != int64(120*k.limit) || st.WAL != 0 {
					t.Fatalf("first-page SQL additional query/row/wal: %+v", st)
				}
				if fingerprints[lane] != "" && fingerprints[lane] != st.QueryID {
					t.Fatal("unstable first-page SQL fingerprint")
				}
				fingerprints[lane] = st.QueryID
				t.Logf("first lane=%d actual pgstat=%+v", lane, st)
			}
			if fingerprints[0] != fingerprints[1] {
				t.Fatal("first-page query fingerprint changed")
			}
			t.Logf("first ABBA old/new SQL fingerprint identical, p95=%s/%s", p95(timings[0]), p95(timings[1]))
			for _, scenario := range []struct {
				name string
				b    logrange.Range
			}{{"broad", broad}, {"single-day", sparse}} {
				var times []time.Duration
				for j := 0; j < 6; j++ {
					r, e := read(k, scenario.b, "15000")
					if e != nil || len(r.IDs) != k.limit {
						t.Fatal("deep fixture incomplete")
					}
				}
				must("SELECT pg_stat_statements_reset()")
				for j := 0; j < 240; j++ {
					start := time.Now()
					r, e := read(k, scenario.b, "15000")
					if e != nil || len(r.IDs) != k.limit {
						t.Fatal("deep fixture result")
					}
					if r.IDs[0] >= 15000 {
						t.Fatal("exclusive cursor not enforced")
					}
					times = append(times, time.Since(start))
				}
				st := statsFor(k)
				if st.Fingerprints != 1 || st.Calls != 240 || st.Rows != int64(240*k.limit) || st.WAL != 0 {
					t.Fatalf("unexpected deep read cost: %+v", st)
				}
				t.Logf("deep=%s cursor=15000 p95=%s pgstat=%+v", scenario.name, p95(times), st)
			}
		})
	}
}
