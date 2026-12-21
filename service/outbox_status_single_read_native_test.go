package service

import (
	"net/url"
	"os"
	"reflect"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestOutboxStatusSingleReadNative(t *testing.T) {
	dsn := os.Getenv("RUSTDESK_TEST_OUTBOX_SINGLE_READ_DSN")
	if dsn == "" {
		t.Skip("isolated native fixture only")
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Scheme != "postgres" || u.Hostname() != "127.0.0.1" || u.Path != "/rustdesk_gate_outbox_single_read" || u.User == nil || u.User.Username() != "rustdesk" || u.RawQuery != "sslmode=disable" {
		t.Fatal("fixture database guard")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 {
		t.Fatal("fixture loopback port guard")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("fixture connection failed")
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	old := DB
	DB = db
	defer func() { DB = old }()
	must := func(q string, args ...interface{}) {
		t.Helper()
		if err := db.Exec(q, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	var name string
	if err := db.Raw("SELECT current_database()").Scan(&name).Error; err != nil || name != "rustdesk_gate_outbox_single_read" {
		t.Fatal("unexpected database")
	}
	var n int64
	if err := db.Raw("SELECT count(*) FROM pg_extension WHERE extname IN ('timescaledb','pg_stat_statements')").Scan(&n).Error; err != nil || n != 2 {
		t.Fatal("required database extensions absent")
	}
	// The legacy comparator preserves the exact three-query implementation.
	legacy := func(table interface{}) (OutboxStatus, error) {
		var stats OutboxStatus
		if err := DB.Model(table).Where("status IN ?", []string{"pending", "retry"}).Count(&stats.Pending).Error; err != nil {
			return stats, err
		}
		if err := DB.Model(table).Where("status = ?", "failed").Count(&stats.Failed).Error; err != nil {
			return stats, err
		}
		if stats.Pending > 0 {
			var oldest struct {
				CreatedAt *time.Time `gorm:"column:created_at"`
			}
			if err := DB.Model(table).Select("created_at").Where("status IN ? AND created_at IS NOT NULL", []string{"pending", "retry"}).Order("created_at ASC").Limit(1).Scan(&oldest).Error; err != nil {
				return stats, err
			}
			stats.OldestPendingAt = oldest.CreatedAt
		}
		return stats, nil
	}
	type fixture struct {
		name           string
		table          interface{}
		fields, values string
	}
	for _, f := range []fixture{
		{"push_event_outboxes", &model.PushEventOutbox{}, "payload", "'{}'"},
		{"notification_event_outboxes", &model.NotificationEventOutbox{}, "event,reference,description", "'synthetic','synthetic','synthetic'"},
	} {
		t.Run(f.name, func(t *testing.T) {
			if err := db.AutoMigrate(f.table); err != nil {
				t.Fatal(err)
			}
			check := func(wantPending, wantFailed int64) {
				t.Helper()
				a, e := legacy(f.table)
				if e != nil {
					t.Fatal(e)
				}
				b, e := ReadOutboxStatus(f.table)
				if e != nil {
					t.Fatal(e)
				}
				if !reflect.DeepEqual(a, b) || a.Pending != wantPending || a.Failed != wantFailed {
					t.Fatalf("status not equal old=%+v new=%+v", a, b)
				}
			}
			for _, scenario := range []struct {
				name                  string
				rows, pending, failed int
				allNull               bool
			}{
				{"empty", 0, 0, 0, false}, {"sparse", 30, 2, 8, false}, {"null-only", 4, 2, 1, true}, {"large-failed", 20000, 8, 18000, false}, {"large-active", 20000, 16000, 1800, false},
			} {
				t.Run(scenario.name, func(t *testing.T) {
					must("DELETE FROM " + f.name)
					if scenario.rows > 0 {
						must("INSERT INTO "+f.name+" ("+f.fields+",status,created_at,updated_at) SELECT "+f.values+",CASE WHEN i<=? THEN CASE WHEN i%2=0 THEN 'pending' ELSE 'retry' END WHEN i<=? THEN 'failed' ELSE 'legacy' END, CASE WHEN ? OR i%7=0 THEN NULL ELSE timestamp '2026-01-01 00:00:00'+ i * interval '1 second' END, timestamp '2026-01-01' FROM generate_series(1,?) AS i", scenario.pending, scenario.pending+scenario.failed, scenario.allNull, scenario.rows)
					}
					must("ANALYZE " + f.name)
					check(int64(scenario.pending), int64(scenario.failed))
					if scenario.name == "large-failed" {
						rows, e := db.Raw("EXPLAIN (FORMAT TEXT) "+outboxStatusSelect, outboxStatusSubqueries(f.table)...).Rows()
						if e != nil {
							t.Fatal(e)
						}
						for rows.Next() {
							var line string
							if e := rows.Scan(&line); e != nil {
								rows.Close()
								t.Fatal(e)
							}
							t.Log("scalar plan:", line)
						}
						if e := rows.Err(); e != nil {
							rows.Close()
							t.Fatal(e)
						}
						rows.Close()
					}
					var times [2][]time.Duration
					var calls [2]int64
					var execMs [2]float64
					for _, lane := range []int{0, 1, 1, 0} {
						for i := 0; i < 8; i++ {
							if lane == 0 {
								_, err = legacy(f.table)
							} else {
								_, err = ReadOutboxStatus(f.table)
							}
							if err != nil {
								t.Fatal(err)
							}
						}
						must("SELECT pg_stat_statements_reset()")
						for i := 0; i < 120; i++ {
							start := time.Now()
							if lane == 0 {
								_, err = legacy(f.table)
							} else {
								_, err = ReadOutboxStatus(f.table)
							}
							if err != nil {
								t.Fatal(err)
							}
							times[lane] = append(times[lane], time.Since(start))
						}
						var stat struct {
							Calls int64
							Exec  float64
						}
						if err := db.Raw("SELECT COALESCE(sum(calls),0) AS calls, COALESCE(sum(total_exec_time),0) AS exec FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND query ILIKE ? AND query NOT ILIKE '%pg_stat_statements%'", "%"+f.name+"%").Scan(&stat).Error; err != nil {
							t.Fatal(err)
						}
						want := int64(120)
						if lane == 0 {
							want = 240
							if scenario.pending > 0 {
								want = 360
							}
						}
						if stat.Calls != want {
							t.Fatalf("unexpected calls lane=%d actual=%d want=%d", lane, stat.Calls, want)
						}
						calls[lane] += stat.Calls
						execMs[lane] += stat.Exec
					}
					p95 := func(d []time.Duration) time.Duration {
						sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
						return d[(95*len(d)+99)/100-1]
					}
					a, b := p95(times[0]), p95(times[1])
					t.Logf("status=%s rows=%d old/new calls=%d/%d p95=%s/%s delta=%.2f%% pgstat_ms=%.3f/%.3f", scenario.name, scenario.rows, calls[0], calls[1], a, b, (float64(b)/float64(a)-1)*100, execMs[0], execMs[1])
				})
			}
			// A legitimate event moves pending->failed between two legacy reads.
			// No unsafe network, accounts or event delivery is involved.
			must("DELETE FROM " + f.name)
			must("INSERT INTO " + f.name + " (" + f.fields + ",status,created_at) VALUES (" + f.values + ",'pending',timestamp '2026-01-01')")
			var pending, failed int64
			if err := db.Model(f.table).Where("status IN ?", []string{"pending", "retry"}).Count(&pending).Error; err != nil {
				t.Fatal(err)
			}
			must("UPDATE " + f.name + " SET status='failed' WHERE status='pending'")
			if err := db.Model(f.table).Where("status = ?", "failed").Count(&failed).Error; err != nil {
				t.Fatal(err)
			}
			a, e := ReadOutboxStatus(f.table)
			if e != nil {
				t.Fatal(e)
			}
			if pending != 1 || failed != 1 || a.Pending != 0 || a.Failed != 1 || a.OldestPendingAt != nil {
				t.Fatalf("snapshot witness unexpected: %d/%d %+v", pending, failed, a)
			}
			t.Log("normal transition: split snapshots count 2 for one event; single snapshot counts exactly 1, no pending timestamp")
		})
	}
}
