package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

func TestDeliveryClaimRejectsStaleWorker(t *testing.T) {
	cleanup := setupPushTestDB(t)
	defer cleanup()
	if err := DB.AutoMigrate(&model.NotificationDelivery{}); err != nil { t.Fatal(err) }
	push := &model.PushDelivery{Status: "sending", Attempts: 1, LockedAt: 200}
	mail := &model.NotificationDelivery{Status: "sending", Attempts: 1, LockedAt: 200}
	if err := DB.Create(push).Error; err != nil { t.Fatal(err) }
	if err := DB.Create(mail).Error; err != nil { t.Fatal(err) }
	for _, tc := range []struct { table interface{}; id uint }{
		{&model.PushDelivery{}, push.Id}, {&model.NotificationDelivery{}, mail.Id},
	} {
		for _, attempt := range []struct { count int; locked int64 }{{1, 100}, {0, 200}} {
			result := activeDeliveryClaim(tc.table, tc.id, attempt.count, attempt.locked).Update("status", "failed")
			if result.Error != nil || result.RowsAffected != 0 { t.Fatalf("stale worker update: %d %v", result.RowsAffected, result.Error) }
		}
		result := activeDeliveryClaim(tc.table, tc.id, 1, 100).Delete(tc.table)
		if result.Error != nil || result.RowsAffected != 0 { t.Fatalf("stale worker delete: %d %v", result.RowsAffected, result.Error) }
		result = activeDeliveryClaim(tc.table, tc.id, 1, 200).Updates(map[string]interface{}{"status": "sent", "locked_at": 0})
		if result.Error != nil || result.RowsAffected != 1 { t.Fatalf("current worker update: %d %v", result.RowsAffected, result.Error) }
	}
}

func TestNotificationTextRemainsValidUTF8(t *testing.T) {
	cleanup := setupPushTestDB(t)
	defer cleanup()
	text := strings.Repeat("中", 700) + "\x00"
	if err := persistNotificationEvent("login.failure", text, text); err != nil { t.Fatal(err) }
	var row model.NotificationEventOutbox
	if err := DB.First(&row).Error; err != nil { t.Fatal(err) }
	if len(row.Reference) > 512 || len(row.Description) > 2000 ||
		!utf8.ValidString(row.Reference) || !utf8.ValidString(row.Description) ||
		strings.ContainsRune(row.Reference, 0) || strings.ContainsRune(row.Description, 0) {
		t.Fatal("invalid notification text")
	}
}

func TestPushChannelStateAndDeliveryQueueCommitTogether(t *testing.T) {
	cleanup := setupPushTestDB(t)
	defer cleanup()
	input := PushChannelInput{Kind: "messagepusher", Name: "test", Enabled: true,
		BaseURL: "https://push.example.test", APIKey: "mpk_test", Events: []string{"device.online"}}
	channel, err := SavePushChannel(1, input)
	if err != nil { t.Fatal(err) }
	row := &model.PushDelivery{ChannelId: channel.Id, UserId: 1, EventType: "device.online",
		EventKey: "pause-transaction", Status: "pending", NextAttemptAt: time.Now().Unix()}
	if err := DB.Create(row).Error; err != nil { t.Fatal(err) }
	input.Id, input.Enabled, input.APIKey = channel.Id, false, ""
	const callback = "test:fail_push_delivery_update"
	if err := DB.Callback().Update().Before("gorm:update").Register(callback, func(tx *gorm.DB) {
		if tx.Statement.Table == "push_deliveries" { tx.AddError(errors.New("queue update failed")) }
	}); err != nil { t.Fatal(err) }
	_, err = SavePushChannel(1, input)
	DB.Callback().Update().Remove(callback)
	if err == nil { t.Fatal("expected delivery update failure") }
	var saved model.PushChannel
	if err := DB.First(&saved, channel.Id).Error; err != nil { t.Fatal(err) }
	if !saved.Enabled { t.Fatal("channel change committed despite queue update failure") }
	if _, err := SavePushChannel(1, input); err != nil { t.Fatal(err) }
	if err := DB.First(row, row.Id).Error; err != nil { t.Fatal(err) }
	if row.Status != "paused" { t.Fatalf("unexpected paused status: %s", row.Status) }
	if err := DB.Model(row).Updates(map[string]interface{}{"status": "sending", "locked_at": time.Now().Unix()-100}).Error; err != nil { t.Fatal(err) }
	if _, err := loadPushChannelsForDelivery([]uint{channel.Id}); err != nil { t.Fatal(err) }
	if err := DB.First(row, row.Id).Error; err != nil { t.Fatal(err) }
	if row.Status != "paused" || row.LockedAt != 0 { t.Fatal("expired delivery claim did not pause") }
	input.Enabled = true
	if _, err := SavePushChannel(1, input); err != nil { t.Fatal(err) }
	if _, err := loadPushChannelsForDelivery([]uint{channel.Id}); err != nil { t.Fatal(err) }
	if err := DB.First(row, row.Id).Error; err != nil { t.Fatal(err) }
	if row.Status != "pending" { t.Fatal("re-enabled channel delivery remained paused") }
}

func TestPushQueueCancellationLeavesRemainingDeliveriesPending(t *testing.T) {
	defer setupPushTestDB(t)()
	rows := []model.PushDelivery{
		{ChannelId: 999, UserId: 1, EventType: "device.online", EventKey: "first", Status: "pending"},
		{ChannelId: 999, UserId: 1, EventType: "device.online", EventKey: "second", Status: "pending"},
	}
	if err := DB.Create(&rows).Error; err != nil { t.Fatal(err) }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	const callback = "test:cancel_push_after_claim"
	if err := DB.Callback().Update().After("gorm:update").Register(callback, func(tx *gorm.DB) {
		if tx.Statement.Table == "push_deliveries" { cancel() }
	}); err != nil { t.Fatal(err) }
	defer DB.Callback().Update().Remove(callback)
	if _, err := processPushQueueContext(ctx, 10); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation: %v", err)
	}
	var saved []model.PushDelivery
	if err := DB.Order("id ASC").Find(&saved).Error; err != nil { t.Fatal(err) }
	if len(saved) != 1 || saved[0].Id != rows[1].Id || saved[0].Status != "pending" || saved[0].Attempts != 0 {
		t.Fatalf("unexpected queue after cancellation: %+v", saved)
	}
}
