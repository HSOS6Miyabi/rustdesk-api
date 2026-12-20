package main

import (
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

func TestRuntimeTimescaleSharedConsumersDoNotReadWhileIdle(t *testing.T) {
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_TIMESCALE_IDLE_WORKER_DSN", "rustdesk_gate_notify_idle")
	requireDisposablePublicTables(t, cfg, 0)
	db, err := openRuntimeDatabase(cfg, logrus.New())
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.AutoMigrate(&model.ClientBuildTask{}, &model.PushDelivery{}, &model.NotificationDelivery{}, &model.PushPresence{}, &model.DeviceActiveConnection{}, &model.DeviceDisconnectRequest{}, &model.PushEventOutbox{}, &model.NotificationEventOutbox{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Transaction(service.InstallSharedDatabaseWakeSchema); err != nil {
		t.Fatal(err)
	}

	names := []string{"client_build_tasks", "push_deliveries", "notification_deliveries", "push_presences", "device_active_connections", "device_disconnect_requests", "push_event_outboxes", "notification_event_outboxes"}
	type counter struct{ read, write atomic.Int64 }
	counters := make(map[string]*counter, len(names))
	for _, name := range names {
		counters[name] = &counter{}
	}
	activity := make(chan struct{}, 1)
	mark := func(tx *gorm.DB, reading bool) {
		c, ok := counters[tx.Statement.Table]
		if !ok {
			return
		}
		if reading {
			c.read.Add(1)
		} else {
			c.write.Add(1)
		}
		select {
		case activity <- struct{}{}:
		default:
		}
	}
	if err := db.Callback().Query().After("gorm:query").Register("notify_test:reads", func(tx *gorm.DB) { mark(tx, true) }); err != nil {
		t.Fatal(err)
	}
	// GORM Scan and Rows use the row callback, not the Find/query path.
	if err := db.Callback().Row().After("gorm:row").Register("notify_test:row_reads", func(tx *gorm.DB) { mark(tx, true) }); err != nil {
		t.Fatal(err)
	}
	if err := db.Callback().Create().After("gorm:create").Register("notify_test:creates", func(tx *gorm.DB) { mark(tx, false) }); err != nil {
		t.Fatal(err)
	}
	var probe struct{ Seen *int64 }
	if err := db.Model(&model.PushPresence{}).Select("MIN(last_seen_at) AS seen").Scan(&probe).Error; err != nil {
		t.Fatal(err)
	}
	if got := counters["push_presences"].read.Swap(0); got != 1 {
		t.Fatalf("GORM row instrumentation must observe one actual Scan, got %d", got)
	}
	if err := db.Callback().Update().After("gorm:update").Register("notify_test:updates", func(tx *gorm.DB) { mark(tx, false) }); err != nil {
		t.Fatal(err)
	}
	if err := db.Callback().Delete().After("gorm:delete").Register("notify_test:deletes", func(tx *gorm.DB) { mark(tx, false) }); err != nil {
		t.Fatal(err)
	}
	old := service.DB
	service.DB = db
	defer func() { service.DB = old }()
	t.Setenv("RUSTDESK_API_MULTI_INSTANCE_CACHE", "1")
	t.Setenv("RUSTDESK_API_SHARED_EVENT_WORKERS", "1")
	if err := service.StartSharedDatabaseWake(&cfg); err != nil {
		t.Fatal(err)
	}
	service.StartClientBuildWorker()
	service.StartSessionMaintenance()
	service.StartNotificationWorker()
	service.StartPushWorker()
	defer func() {
		if !service.StopServiceWorkers(4 * time.Second) {
			t.Error("workers did not stop")
		}
	}()

	type metric struct{ Read, Write int64 }
	snapshot := func() map[string]metric {
		results := make(map[string]metric, len(names))
		for _, name := range names {
			c := counters[name]
			results[name] = metric{c.read.Load(), c.write.Load()}
		}
		return results
	}
	checkAllObserved := func(previous map[string]metric) {
		t.Helper()
		timer := time.NewTimer(3 * time.Second)
		defer timer.Stop()
		for {
			missed := ""
			for _, name := range names {
				if counters[name].read.Load() <= previous[name].Read {
					missed = name
					break
				}
			}
			if missed == "" {
				return
			}
			select {
			case <-activity:
			case <-timer.C:
				t.Fatalf("consumer did not read its actual queue: %s", missed)
			}
		}
	}
	silent := func(label string) map[string]metric {
		t.Helper()
		// Startup and post-LISTEN attempt can both inspect an idle queue.
		time.Sleep(750 * time.Millisecond)
		before := snapshot()
		// Strictly beyond the former shared-database 5-second polling cap.
		time.Sleep(5500 * time.Millisecond)
		after := snapshot()
		if !reflect.DeepEqual(before, after) {
			t.Fatalf("%s: worker did SQL during idle window: before=%v after=%v", label, before, after)
		}
		for _, name := range names {
			t.Logf("%s %s: initial read=%d write=%d; then 0 reads / 0 writes over 5.5s", label, name, before[name].Read, before[name].Write)
		}
		return before
	}
	checkAllObserved(nil)
	empty := silent("empty")
	now := time.Now().Unix()
	// These are future-only, real leases or deadlines; no build/network/email
	// is eligible. The event notification is committed atomically with records.
	if err := db.Transaction(func(tx *gorm.DB) error {
		for _, r := range []interface{}{
			&model.ClientBuildTask{Status: "building", Filename: "future-lease.exe", StartedAt: now},
			&model.PushDelivery{ChannelId: 900, UserId: 900, EventType: "synthetic", EventKey: "future-push-lease", Status: "sending", Attempts: 1, LockedAt: now},
			&model.NotificationDelivery{EventType: "synthetic", EventKey: "future-mail-lease", Recipient: "fixture@example.test", Status: "sending", Attempts: 1, LockedAt: now},
			&model.PushPresence{PeerRowId: 800, DeviceId: "fixture-present", Online: true, LastSeenAt: now},
			&model.DeviceActiveConnection{DeviceId: "fixture-active", ConnId: 42, LastSeenAt: now},
			&model.DeviceDisconnectRequest{DeviceId: "fixture-active", ConnId: 42, Status: "pending", ExpiresAt: now + 180},
			&model.PushEventOutbox{Payload: "{}", Status: "retry", NextAttemptAt: now + 180},
			&model.NotificationEventOutbox{Event: "synthetic", Reference: "fixture-future", Description: "fixture only", Status: "retry", NextAttemptAt: now + 180},
		} {
			if err := tx.Create(r).Error; err != nil {
				return err
			}
		}
		return tx.Exec(`SELECT pg_catalog.pg_notify('rd_wake_installer',''),
 pg_catalog.pg_notify('rd_wake_push_delivery',''),pg_catalog.pg_notify('rd_wake_email_delivery',''),
 pg_catalog.pg_notify('rd_wake_presence',''),pg_catalog.pg_notify('rd_wake_sessions',''),
 pg_catalog.pg_notify('rd_wake_push_events',''),pg_catalog.pg_notify('rd_wake_email_events','')`).Error
	}); err != nil {
		t.Fatal(err)
	}
	checkAllObserved(empty)
	silent("future native leases and deadlines")
}
