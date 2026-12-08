package service

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/lejianwen/rustdesk-api/v2/model"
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
