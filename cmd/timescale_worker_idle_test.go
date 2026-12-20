package main

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

func TestRuntimeTimescaleSharedInstallerDoesNotReadWhileIdle(t *testing.T) {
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
	var count atomic.Int64
	first := make(chan struct{}, 1)
	if err := db.Callback().Query().After("gorm:query").Register("notify_test:count_reads", func(tx *gorm.DB) {
		if tx.Statement.Table != "client_build_tasks" {
			return
		}
		count.Add(1)
		select {
		case first <- struct{}{}:
		default:
		}
	}); err != nil {
		t.Fatal(err)
	}
	old := service.DB
	service.DB = db
	defer func() { service.DB = old }()
	t.Setenv("RUSTDESK_API_MULTI_INSTANCE_CACHE", "1")
	if err := service.StartSharedDatabaseWake(&cfg); err != nil {
		t.Fatal(err)
	}
	service.StartClientBuildWorker()
	defer func() {
		if !service.StopServiceWorkers(4 * time.Second) {
			t.Error("worker did not stop")
		}
	}()
	select {
	case <-first:
	case <-time.After(2 * time.Second):
		t.Fatal("real installer scheduler never initially read queue")
	}
	// Allow one deliberate post-LISTEN rescan, then observe beyond the old
	// 5s shared-database polling interval without touching the queue.
	time.Sleep(750 * time.Millisecond)
	before := count.Load()
	if before == 0 {
		t.Fatal("worker did not use the real DB")
	}
	time.Sleep(5500 * time.Millisecond)
	after := count.Load()
	if before != after {
		t.Fatalf("idle shared worker re-read DB: before=%d after=%d", before, after)
	}
	t.Logf("actual native worker query callbacks: %d initially, zero additional over 5.5s idle", before)
}
