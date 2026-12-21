package service

import (
	"fmt"
	"net/url"
	"os"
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

// Test only: exercise the existing ordinary administrative email queue writes.
// No worker or SMTP sender is started; all recipients and rows are synthetic.
func TestNativeAdminMailWakeCost(t *testing.T) {
	dsn := os.Getenv("RUSTDESK_TEST_MAIL_WAKE_COST_DSN")
	if dsn == "" {
		t.Skip("isolated native fixture only")
	}
	u, e := url.Parse(dsn)
	if e != nil || u.Scheme != "postgres" || u.Hostname() != "127.0.0.1" || u.Path != "/rustdesk_gate_mail_wake" || u.User == nil || u.User.Username() != "rustdesk" || u.RawQuery != "sslmode=disable" {
		t.Fatal("fixture database guard")
	}
	p, e := strconv.Atoi(u.Port())
	if e != nil || p < 1 || p > 65535 {
		t.Fatal("fixture loopback port guard")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal("fixture connection unavailable")
	}
	conn, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)
	oldDB := DB
	DB = db
	defer func() { DB = oldDB; invalidateAdministrativeNotificationActivityLocal() }()
	must := func(q string, args ...interface{}) {
		t.Helper()
		if e := db.Exec(q, args...).Error; e != nil {
			t.Fatal(e)
		}
	}
	var current string
	if e := db.Raw("SELECT current_database()").Scan(&current).Error; e != nil || current != "rustdesk_gate_mail_wake" {
		t.Fatal("wrong isolated database")
	}
	var n int64
	if e := db.Raw("SELECT count(*) FROM pg_extension WHERE extname IN ('timescaledb','pg_stat_statements')").Scan(&n).Error; e != nil || n != 2 {
		t.Fatal("extensions required")
	}
	if e := db.Raw("SELECT count(*) FROM information_schema.tables WHERE table_schema='public' AND table_name IN ('notification_deliveries','notification_settings')").Scan(&n).Error; e != nil || n != 0 {
		t.Fatal("fresh fixture required")
	}
	if e := db.AutoMigrate(&model.NotificationDelivery{}, &model.NotificationSetting{}); e != nil {
		t.Fatal(e)
	}
	must("INSERT INTO notification_deliveries(event_type,event_key,recipient,subject,body,status,attempts,next_attempt_at,locked_at,sent_at,last_error,created_at,updated_at) SELECT 'audit.file',md5('history-'||g),'synthetic@example.test','fixture history','fixture','sent',1,0,0,1,'',now(),now() FROM generate_series(1,4000) g")
	must("ANALYZE notification_deliveries")
	// Match the old #79 rule for this single ordinary delivery table, not the builder or other tables.
	must(`CREATE FUNCTION rd_notify_worker() RETURNS trigger LANGUAGE plpgsql AS $fn$ BEGIN PERFORM pg_catalog.pg_notify(TG_ARGV[0], ''); RETURN NULL; END; $fn$`)
	toggle := func(on bool) {
		must("DROP TRIGGER IF EXISTS rd_worker_insert ON notification_deliveries")
		must("DROP TRIGGER IF EXISTS rd_worker_update ON notification_deliveries")
		if on {
			must(`CREATE TRIGGER rd_worker_insert AFTER INSERT ON notification_deliveries FOR EACH ROW WHEN (NEW.status IN ('pending','retry')) EXECUTE FUNCTION rd_notify_worker('rd_wake_email_delivery')`)
			must(`CREATE TRIGGER rd_worker_update AFTER UPDATE OF status,next_attempt_at ON notification_deliveries FOR EACH ROW WHEN ((NEW.status IN ('pending','retry')) AND (OLD.status IS DISTINCT FROM NEW.status OR NEW.next_attempt_at < OLD.next_attempt_at)) EXECUTE FUNCTION rd_notify_worker('rd_wake_email_delivery')`)
		}
	}
	type pgstats struct {
		Fingerprints, Calls, Rows int64
		Exec, WAL                 float64
		QueryID                   string
	}
	stats := func(kind string) pgstats {
		var s pgstats
		if e := db.Raw("SELECT count(*) AS fingerprints,COALESCE(sum(calls),0) AS calls,COALESCE(sum(rows),0) AS rows,COALESCE(sum(total_exec_time),0) AS exec,COALESCE(sum(wal_bytes),0) AS wal,COALESCE(min(queryid)::text,'') AS query_id FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND lower(ltrim(query)) LIKE ? AND query ILIKE '%notification_deliveries%' AND query NOT ILIKE '%pg_stat_statements%'", kind+"%").Scan(&s).Error; e != nil {
			t.Fatal(e)
		}
		return s
	}
	q := func(v []time.Duration, p float64) time.Duration {
		a := append([]time.Duration(nil), v...)
		sort.Slice(a, func(i, j int) bool { return a[i] < a[j] })
		return a[int(p*float64(len(a)-1)+0.999999)]
	}
	// Each scenario has ABBA plus BAAB, 60 samples/block, 240 per arm.
	const blockN = 60
	lanes := []int{0, 1, 1, 0, 1, 0, 0, 1}
	for _, scenario := range []struct {
		name       string
		recipients int
		retry      bool
	}{{"enqueue-one", 1, false}, {"enqueue-five", 5, false}, {"manual-retry", 1, true}} {
		t.Run(scenario.name, func(t *testing.T) {
			recipients := make([]string, scenario.recipients)
			for i := range recipients {
				recipients[i] = fmt.Sprintf("synthetic-%d@example.test", i+1)
			}
			if e := db.Exec("INSERT INTO notification_settings(id,enabled,recipients,events,created_at,updated_at) VALUES (1,true,?,'audit.file',now(),now()) ON CONFLICT(id) DO UPDATE SET recipients=excluded.recipients,enabled=true,events=excluded.events", strings.Join(recipients, ",")).Error; e != nil {
				t.Fatal(e)
			}
			invalidateAdministrativeNotificationActivityLocal()
			if cfg, e := notificationSettingsForEvent("audit.file"); e != nil || cfg == nil || cfg.Recipients != strings.Join(recipients, ",") {
				t.Fatal("synthetic settings unavailable")
			}
			var elapsed [2][]time.Duration
			var totals [2]pgstats
			var firstID string
			for b, lane := range lanes {
				toggle(lane == 1)
				ids := make([]uint, blockN)
				if scenario.retry {
					rows := make([]model.NotificationDelivery, blockN)
					for i := range rows {
						rows[i] = model.NotificationDelivery{EventType: "audit.file", EventKey: fmt.Sprintf("synthetic-retry-%d-%d", b, i), Recipient: "synthetic@example.test", Subject: "synthetic", Body: "synthetic", Status: "failed", Attempts: 3, LastError: "synthetic outcome"}
					}
					if e := db.Create(&rows).Error; e != nil {
						t.Fatal(e)
					}
					for i := range rows {
						ids[i] = rows[i].Id
					}
				}
				// Warm the ordinary settings lookup outside the measured block.
				if cfg, e := notificationSettingsForEvent("audit.file"); e != nil || cfg == nil {
					t.Fatal("settings unavailable")
				}
				must("SELECT pg_stat_statements_reset()")
				var durations []time.Duration
				for i := 0; i < blockN; i++ {
					start := time.Now()
					var err error
					if scenario.retry {
						err = RetryNotification(ids[i])
					} else {
						err = QueueNotification("audit.file", fmt.Sprintf("synthetic-%s-%d-%d", scenario.name, b, i), "ordinary synthetic notification")
					}
					durations = append(durations, time.Since(start))
					if err != nil {
						t.Fatal(err)
					}
				}
				kind := "insert into"
				if scenario.retry {
					kind = "update"
				}
				st := stats(kind)
				if st.Fingerprints != 1 || st.Calls != blockN || st.Rows != int64(blockN*scenario.recipients) {
					t.Fatalf("write fingerprint/rows changed: %+v", st)
				}
				if firstID == "" {
					firstID = st.QueryID
				} else if firstID != st.QueryID {
					t.Fatal("ordinary write SQL fingerprint changed")
				}
				elapsed[lane] = append(elapsed[lane], durations...)
				totals[lane].Calls += st.Calls
				totals[lane].Rows += st.Rows
				totals[lane].Exec += st.Exec
				totals[lane].WAL += st.WAL
				if scenario.retry {
					var count int64
					if e := db.Model(&model.NotificationDelivery{}).Where("id IN ? AND status='pending' AND attempts=0 AND last_error=''", ids).Count(&count).Error; e != nil || count != blockN {
						t.Fatal("ordinary retry was not preserved")
					}
				}
				t.Logf("scenario=%s block=%d lane=%d p95=%s pgstat=%+v", scenario.name, b, lane, q(durations, .95), st)
			}
			t.Logf("scenario=%s old p50/p95=%s/%s new=%s/%s oldPG=%+v newPG=%+v", scenario.name, q(elapsed[0], .50), q(elapsed[0], .95), q(elapsed[1], .50), q(elapsed[1], .95), totals[0], totals[1])
		})
	}
	toggle(false)
	// No delivery worker was started, and status remains pending after enqueue/retry.
	var count int64
	if e := db.Model(&model.NotificationDelivery{}).Where("status='pending'").Count(&count).Error; e != nil || count != 3360 {
		t.Fatalf("unexpected total queued rows: %d", count)
	}
	t.Log("Synthetic administrative email queue and manual retry only; no SMTP calls. CI pass verifies measurement integrity, not performance adoption.")
}
