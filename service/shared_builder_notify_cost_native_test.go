package service

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestSharedClientBuildNotifyCostNative(t *testing.T) {
	dsn := os.Getenv("RUSTDESK_TEST_BUILDER_NOTIFY_COST_DSN")
	if dsn == "" {
		t.Skip("isolated native fixture only")
	}
	u, e := url.Parse(dsn)
	if e != nil || u.Scheme != "postgres" || u.Hostname() != "127.0.0.1" || u.Path != "/rustdesk_gate_builder_notify_cost" || u.User == nil || u.User.Username() != "rustdesk" || u.RawQuery != "sslmode=disable" {
		t.Fatal("fixture database guard")
	}
	port, e := strconv.Atoi(u.Port())
	if e != nil || port < 1 || port > 65535 {
		t.Fatal("fixture port guard")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal("fixture connection failed")
	}
	sqlDB, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	defer sqlDB.Close()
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
	if e = db.Raw("SELECT current_database()").Scan(&name).Error; e != nil || name != "rustdesk_gate_builder_notify_cost" {
		t.Fatal("unexpected fixture database")
	}
	var n int64
	if e = db.Raw("SELECT count(*) FROM pg_extension WHERE extname IN ('timescaledb','pg_stat_statements')").Scan(&n).Error; e != nil || n != 2 {
		t.Fatal("required fixture extensions absent")
	}
	if e = db.Raw("SELECT count(*) FROM information_schema.tables WHERE table_schema='public' AND table_name IN ('client_build_tasks','client_build_profiles')").Scan(&n).Error; e != nil || n != 0 {
		t.Fatal("fixture requires fresh database")
	}
	if e = db.AutoMigrate(&model.ClientBuildTask{}, &model.ClientBuildProfile{}); e != nil {
		t.Fatal(e)
	}
	must(`CREATE FUNCTION fixture_builder_cost_notify() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
   IF NEW.status='pending' THEN
     IF TG_OP='INSERT' THEN
       PERFORM pg_notify('fixture_builder_cost_wake','');
     ELSIF OLD.status IS DISTINCT FROM NEW.status THEN
       PERFORM pg_notify('fixture_builder_cost_wake','');
     END IF;
   END IF;
   RETURN NEW;
 END $$`)
	must("CREATE TRIGGER fixture_builder_cost_notify AFTER INSERT OR UPDATE OF status ON client_build_tasks FOR EACH ROW EXECUTE FUNCTION fixture_builder_cost_notify()")
	profile := &model.ClientBuildProfile{Name: "synthetic fixture", Platform: "linux-x64", Version: "1.5.3", Host: "synthetic.example.test", PublicKey: base64.StdEncoding.EncodeToString(make([]byte, 32))}
	if e = SaveClientBuildProfile(profile); e != nil {
		t.Fatal(e)
	}
	const warm = 10
	const samples = 120
	const seedRows = 20000
	type stats struct {
		QueueCalls int64
		RetryCalls int64
		QueueExec  float64
		RetryExec  float64
		QueueWAL   float64
		RetryWAL   float64
	}
	var totals [2]stats
	var times [2][2][]time.Duration
	for arm, lane := range []int{0, 1, 1, 0, 1, 0, 0, 1} {
		t.Run(fmt.Sprintf("arm-%d-lane-%d", arm, lane), func(t *testing.T) {
			// Same fresh task history and sequence in each arm. No actual downloads.
			must("ALTER TABLE client_build_tasks DISABLE TRIGGER fixture_builder_cost_notify")
			must("TRUNCATE TABLE client_build_tasks RESTART IDENTITY")
			must("INSERT INTO client_build_tasks (profile_id,requested_by,platform,version,config_snapshot,status,filename,error,created_at,updated_at) SELECT ?,1,'linux-x64','1.5.3','{}','failed','synthetic.zip','synthetic failure',timestamp '2026-01-01',timestamp '2026-01-01' FROM generate_series(1,?)", profile.Id, seedRows)
			must("ANALYZE client_build_tasks")
			if lane == 1 {
				must("ALTER TABLE client_build_tasks ENABLE TRIGGER fixture_builder_cost_notify")
			}
			listener, e := pgx.Connect(ctx, dsn)
			if e != nil {
				t.Fatal("fixture listener connection failed")
			}
			if _, e = listener.Exec(ctx, "LISTEN fixture_builder_cost_wake"); e != nil {
				listener.Close(ctx)
				t.Fatal(e)
			}
			lctx, stop := context.WithCancel(ctx)
			done := make(chan error, 1)
			var received atomic.Int64
			go func() {
				for {
					note, e := listener.WaitForNotification(lctx)
					if e != nil {
						if lctx.Err() != nil {
							done <- nil
						} else {
							done <- e
						}
						return
					}
					if note.Channel != "fixture_builder_cost_wake" || note.Payload != "" {
						done <- errors.New("unexpected fixture notification")
						return
					}
					received.Add(1)
				}
			}()
			defer func() {
				stop()
				if e := <-done; e != nil {
					t.Error(e)
				}
				listener.Close(context.Background())
			}()
			waitCount := func(want int64) {
				t.Helper()
				end := time.Now().Add(4 * time.Second)
				for received.Load() < want && time.Now().Before(end) {
					time.Sleep(5 * time.Millisecond)
				}
				if received.Load() != want {
					t.Fatalf("notification count got=%d want=%d", received.Load(), want)
				}
			}
			for i := 1; i <= warm; i++ {
				if _, e := QueueClientBuild(profile.Id, 1); e != nil {
					t.Fatal(e)
				}
				if e := RetryClientBuild(uint(i)); e != nil {
					t.Fatal(e)
				}
			}
			if lane == 1 {
				waitCount(warm * 2)
			} else {
				time.Sleep(100 * time.Millisecond)
				waitCount(0)
			}
			prior := received.Load()
			must("SELECT pg_stat_statements_reset()")
			for i := 1; i <= samples; i++ {
				start := time.Now()
				if _, e := QueueClientBuild(profile.Id, 1); e != nil {
					t.Fatal(e)
				}
				times[lane][0] = append(times[lane][0], time.Since(start))
				start = time.Now()
				if e := RetryClientBuild(uint(warm + i)); e != nil {
					t.Fatal(e)
				}
				times[lane][1] = append(times[lane][1], time.Since(start))
			}
			if lane == 1 {
				waitCount(prior + samples*2)
			} else {
				time.Sleep(100 * time.Millisecond)
				waitCount(0)
			}
			var row stats
			q := `SELECT
     COALESCE(sum(calls) FILTER (WHERE query ILIKE 'INSERT INTO%'),0) AS queue_calls,
     COALESCE(sum(calls) FILTER (WHERE query ILIKE 'UPDATE%'),0) AS retry_calls,
     COALESCE(sum(total_exec_time) FILTER (WHERE query ILIKE 'INSERT INTO%'),0) AS queue_exec,
     COALESCE(sum(total_exec_time) FILTER (WHERE query ILIKE 'UPDATE%'),0) AS retry_exec,
     COALESCE(sum(wal_bytes) FILTER (WHERE query ILIKE 'INSERT INTO%'),0) AS queue_wal,
     COALESCE(sum(wal_bytes) FILTER (WHERE query ILIKE 'UPDATE%'),0) AS retry_wal
     FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND query ILIKE '%client_build_tasks%' AND query NOT ILIKE '%pg_stat_statements%'`
			if e := db.Raw(q).Scan(&row).Error; e != nil {
				t.Fatal(e)
			}
			if row.QueueCalls != samples || row.RetryCalls != samples {
				t.Fatalf("unexpected write count: %+v", row)
			}
			a := &totals[lane]
			a.QueueCalls += row.QueueCalls
			a.RetryCalls += row.RetryCalls
			a.QueueExec += row.QueueExec
			a.RetryExec += row.RetryExec
			a.QueueWAL += row.QueueWAL
			a.RetryWAL += row.RetryWAL
			var queueUsage float64
			if e := db.Raw("SELECT pg_notification_queue_usage()").Scan(&queueUsage).Error; e != nil {
				t.Fatal(e)
			}
			var pendingCount int64
			if e := db.Model(&model.ClientBuildTask{}).Where("status='pending'").Count(&pendingCount).Error; e != nil || pendingCount != (warm+samples)*2 {
				t.Fatalf("durable rows: %d", pendingCount)
			}
			t.Logf("lane=%d measured notification_delta=%d pgstat=%+v pending=%d queue_usage=%.6f", lane, received.Load()-prior, row, pendingCount, queueUsage)
		})
	}
	p95 := func(v []time.Duration) time.Duration {
		sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
		return v[(95*len(v)+99)/100-1]
	}
	for op, label := range []string{"queue", "retry"} {
		a, b := p95(times[0][op]), p95(times[1][op])
		t.Logf("ABBA+BAAB %s count_per_lane=%d p95_off=%s p95_on=%s delta=%.2f%%", label, len(times[0][op]), a, b, (float64(b)/float64(a)-1)*100)
	}
	t.Logf("PGSTAT measured totals trigger_off=%+v trigger_on=%+v", totals[0], totals[1])
	// Existing polling fallback remains untouched; a disconnected listener must
	// not suppress the current five-second shared-worker recovery behavior.
	must("ALTER TABLE client_build_tasks ENABLE TRIGGER fixture_builder_cost_notify")
	must("UPDATE client_build_tasks SET status='failed' WHERE status='pending'")
	listener, e := pgx.Connect(ctx, dsn)
	if e != nil {
		t.Fatal("fixture reconnect preparation failed")
	}
	if _, e = listener.Exec(ctx, "LISTEN fixture_builder_cost_wake"); e != nil {
		listener.Close(ctx)
		t.Fatal(e)
	}
	if e = listener.Close(ctx); e != nil {
		t.Fatal(e)
	}
	t.Setenv("RUSTDESK_API_SHARED_EVENT_WORKERS", "0")
	t.Setenv("RUSTDESK_API_MULTI_INSTANCE_CACHE", "1")
	delay, scheduled, e := nextClientBuildDelay()
	if e != nil || !scheduled || delay != sharedDatabaseRefresh {
		t.Fatalf("current idle fallback lost: %v %v %v", delay, scheduled, e)
	}
	result := make(chan *model.ClientBuildTask, 1)
	failure := make(chan error, 1)
	go func() {
		time.Sleep(100 * time.Millisecond)
		job, e := QueueClientBuild(profile.Id, 1)
		if e != nil {
			failure <- e
			return
		}
		result <- job
	}()
	start := time.Now()
	if !waitForWorkContext(ctx, nil, delay, scheduled) {
		t.Fatal("fallback wait interrupted")
	}
	elapsed := time.Since(start)
	select {
	case e := <-failure:
		t.Fatal(e)
	case job := <-result:
		if delay, scheduled, e = nextClientBuildDelay(); e != nil || !scheduled || delay != 0 {
			t.Fatalf("existing fallback did not see pending: %v %v %v", delay, scheduled, e)
		}
		var actual model.ClientBuildTask
		if e = db.First(&actual, job.Id).Error; e != nil || actual.Status != "pending" {
			t.Fatal("committed fallback job lost")
		}
	case <-ctx.Done():
		t.Fatal("fixture writer did not finish")
	}
	if elapsed < sharedDatabaseRefresh || elapsed > 10*time.Second {
		t.Fatalf("unexpected fallback duration %s", elapsed)
	}
	t.Logf("disconnected listener: existing normal fallback woke at %s and found durable pending task; no automatic build executed", elapsed)
}
