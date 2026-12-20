package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/internal/workerwake"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

func TestRuntimeTimescaleWorkerWakeDeliveryIsTransactional(t *testing.T) {
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_TIMESCALE_WORKER_WAKE_DSN", "rustdesk_gate_notify")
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
	takeErr := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	takeErr(db.AutoMigrate(&model.ClientBuildTask{}, &model.PushDelivery{}, &model.NotificationDelivery{}, &model.PushPresence{}, &model.DeviceActiveConnection{}, &model.DeviceDisconnectRequest{}, &model.PushEventOutbox{}, &model.NotificationEventOutbox{}))
	takeErr(db.Transaction(service.InstallSharedDatabaseWakeSchema))
	dsn, err := cfg.TimescaleDSN()
	takeErr(err)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	f := workerwake.NewFanout()
	done := make(chan struct{})
	go func() { defer close(done); workerwake.Run(ctx, f, workerwake.PostgreSQLConnector(dsn)) }()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("worker listener did not close")
		}
	}()
	wait := func(topic workerwake.Topic) {
		t.Helper()
		select {
		case <-f.Wake(topic):
		case <-ctx.Done():
			t.Fatalf("timed out waiting for wake topic %d", topic)
		}
	}
	for _, topic := range []workerwake.Topic{workerwake.Installer, workerwake.PushDelivery, workerwake.EmailDelivery, workerwake.Presence, workerwake.Sessions, workerwake.PushEvents, workerwake.EmailEvents} {
		wait(topic)
	}
	rolledBack := errors.New("synthetic rollback")
	err = db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&model.ClientBuildTask{Status: "pending", Filename: "synthetic-rollback.exe"}).Error; err != nil {
			return err
		}
		return rolledBack
	})
	if !errors.Is(err, rolledBack) {
		t.Fatalf("unexpected rollback: %v", err)
	}
	takeErr(db.Create(&model.NotificationDelivery{EventType: "synthetic", EventKey: "notify-barrier-a", Recipient: "fixture@example.test", Status: "pending"}).Error)
	wait(workerwake.EmailDelivery)
	select {
	case <-f.Wake(workerwake.Installer):
		t.Fatal("rolled-back installer insert woke worker")
	default:
	}
	takeErr(db.Create(&model.ClientBuildTask{Status: "pending", Filename: "synthetic-commit.exe"}).Error)
	wait(workerwake.Installer)
	presence := &model.PushPresence{PeerRowId: 800, DeviceId: "fixture-peer", Online: true, LastSeenAt: 1}
	takeErr(db.Create(presence).Error)
	wait(workerwake.Presence)
	takeErr(db.Model(presence).UpdateColumn("last_seen_at", 5).Error)
	takeErr(db.Create(&model.NotificationDelivery{EventType: "synthetic", EventKey: "notify-barrier-b", Recipient: "fixture@example.test", Status: "pending"}).Error)
	wait(workerwake.EmailDelivery)
	select {
	case <-f.Wake(workerwake.Presence):
		t.Fatal("steady heartbeat write woke another process")
	default:
	}
}
