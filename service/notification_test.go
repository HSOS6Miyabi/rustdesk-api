package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"

	"github.com/lejianwen/rustdesk-api/v2/internal/mailtest"
)

func TestNotificationSettingsQueueAndSMTPDelivery(t *testing.T) {
	cleanup := setupGroupDB(t)
	defer cleanup()
	if err := DB.AutoMigrate(&model.SMTPSetting{}, &model.NotificationSetting{}, &model.NotificationDelivery{}); err != nil { t.Fatal(err) }
	if err := SaveNotificationSettings(&model.NotificationSetting{
		Enabled: true, Recipients: "invalid-email", Events: "deployment.changed",
	}); err == nil { t.Fatal("invalid notification email was accepted") }
	if err := SaveNotificationSettings(&model.NotificationSetting{
		Enabled: true, Recipients: "staff@example.test", Events: "not-a-real-event",
	}); err == nil { t.Fatal("unknown notification event was accepted") }

	setting := &model.NotificationSetting{
		Enabled: true, Recipients: "team@example.test,TEAM@example.test",
		Events: "deployment.changed,session.ended",
	}
	if err := SaveNotificationSettings(setting); err != nil { t.Fatal(err) }
	current, err := CurrentNotificationSettings()
	if err != nil || current.Recipients != "team@example.test" {
		t.Fatalf("recipient normalization was not saved: %+v %v", current, err)
	}
	if err := QueueNotification("login.failure", "login1", "no delivery"); err != nil { t.Fatal(err) }
	if err := QueueNotification("deployment.changed", "deploy-1", "部署已批准"); err != nil { t.Fatal(err) }
	if err := QueueNotification("deployment.changed", "deploy-1", "重复部署事件"); err != nil { t.Fatal(err) }
	if err := QueueNotification("session.ended", "session-1", "会话已结束"); err != nil { t.Fatal(err) }
	var rows []model.NotificationDelivery
	if err := DB.Order("id").Find(&rows).Error; err != nil { t.Fatal(err) }
	if len(rows) != 2 || rows[0].Status != "pending" || rows[1].Status != "pending" {
		t.Fatalf("unexpected notification queue: %+v", rows)
	}
	port, delivered := startMockSMTP(t)
	if _, err := SaveMailSettings(MailSettingsInput{
		Enabled: true, Host: "127.0.0.1", Port: port, Security: "none",
		SenderEmail: "rustdesk@example.test",
	}); err != nil { t.Fatal(err) }
	processed, err := ProcessNotificationQueue(1)
	if err != nil || processed != 1 { t.Fatalf("SMTP delivery failed: %d %v", processed, err) }
	select {
	case body := <-delivered:
		captured := mailtest.Read(t,body)
		if !strings.Contains(captured.Plain, "部署已批准") || !strings.Contains(body, "team@example.test") ||
			!strings.Contains(captured.HTML,"管理员通知") || !strings.Contains(captured.HTML,"部署已批准") ||
			captured.Subject != rows[0].Subject {
			t.Fatalf("notification content is invalid: %s", body)
		}
	case <-time.After(3*time.Second):
		t.Fatal("notification was not delivered")
	}
	var first model.NotificationDelivery
	if err := DB.First(&first, rows[0].Id).Error; err != nil { t.Fatal(err) }
	if first.Status != "sent" || first.Attempts != 1 || first.SentAt == 0 {
		t.Fatalf("delivery result was not recorded: %+v", first)
	}
	if err := SaveNotificationSettings(&model.NotificationSetting{
		Enabled: false, Recipients: "team@example.test",
		Events: "deployment.changed,session.ended",
	}); err != nil { t.Fatal(err) }
	if err := QueueNotification("deployment.changed","deploy-2","after disable"); err != nil { t.Fatal(err) }
	var count int64
	if err := DB.Model(&model.NotificationDelivery{}).Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("disabled notifications produced new messages: %d %v", count, err)
	}
}

func TestNotificationFailureAndManualRetry(t *testing.T) {
	cleanup := setupGroupDB(t)
	defer cleanup()
	if err := DB.AutoMigrate(&model.SMTPSetting{}, &model.NotificationSetting{}, &model.NotificationDelivery{}); err != nil { t.Fatal(err) }
	if err := SaveNotificationSettings(&model.NotificationSetting{
		Enabled: true, Recipients: "owner@example.test", Events: "login.failure",
	}); err != nil { t.Fatal(err) }
	if err := QueueNotification("login.failure", "bad-login", "来源 IP：192.0.2.12"); err != nil { t.Fatal(err) }
	var row model.NotificationDelivery
	if err := DB.First(&row).Error; err != nil { t.Fatal(err) }
	for attempt:=0;attempt<3;attempt++{
		if err:=DB.Model(&model.NotificationDelivery{}).Where("id = ?",row.Id).
			Update("next_attempt_at",time.Now().Unix()-1).Error;err!=nil{t.Fatal(err)}
		if _,err:=ProcessNotificationQueue(1);err!=nil{t.Fatal(err)}
		if err:=DB.First(&row,row.Id).Error;err!=nil{t.Fatal(err)}
	}
	if row.Status!="failed"||row.Attempts!=3||row.LastError=="" {
		t.Fatalf("failed SMTP delivery is not visible: %+v",row)
	}
	if err:=RetryNotification(row.Id);err!=nil{t.Fatal(err)}
	if err:=DB.First(&row,row.Id).Error;err!=nil{t.Fatal(err)}
	if row.Status!="pending"||row.Attempts!=0 {t.Fatalf("manual retry did not reset status: %+v",row)}
	if err:=RetryNotification(row.Id);err==nil{t.Fatal("pending delivery was retried twice")}
}

func TestNotificationOutboxReplayDeduplicatesAnonymousEvents(t *testing.T) {
	defer setupGroupDB(t)()
	t.Setenv("RUSTDESK_API_SHARED_EVENT_WORKERS", "0")
	if err := DB.AutoMigrate(&model.NotificationSetting{}, &model.NotificationDelivery{}, &model.NotificationEventOutbox{}); err != nil { t.Fatal(err) }
	if err := SaveNotificationSettings(&model.NotificationSetting{
		Enabled: true, Recipients: "one@example.test,two@example.test", Events: "login.failure",
	}); err != nil { t.Fatal(err) }
	if err := persistNotificationEvent("login.failure", "", "first event"); err != nil { t.Fatal(err) }
	const callback = "test:interrupt_notification_outbox_delete"
	if err := DB.Callback().Delete().Before("gorm:delete").Register(callback, func(tx *gorm.DB) {
		if tx.Statement.Table == "notification_event_outboxes" { tx.AddError(errors.New("interrupted outbox removal")) }
	}); err != nil { t.Fatal(err) }
	_, err := ProcessNotificationEventOutbox(1)
	DB.Callback().Delete().Remove(callback)
	if err == nil { t.Fatal("outbox removal interruption was ignored") }
	if processed, err := ProcessNotificationEventOutbox(1); err != nil || processed != 1 {
		t.Fatalf("outbox replay: %d %v", processed, err)
	}
	var count int64
	if err := DB.Model(&model.NotificationDelivery{}).Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("outbox replay changed recipient count: %d %v", count, err)
	}
	if err := persistNotificationEvent("login.failure", "", "second event"); err != nil { t.Fatal(err) }
	if processed, err := ProcessNotificationEventOutbox(1); err != nil || processed != 1 {
		t.Fatalf("distinct event: %d %v", processed, err)
	}
	if err := DB.Model(&model.NotificationDelivery{}).Count(&count).Error; err != nil || count != 4 {
		t.Fatalf("distinct anonymous event was not delivered separately: %d %v", count, err)
	}
}

func TestNotificationRecipientBatchIsAtomic(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.NotificationSetting{}, &model.NotificationDelivery{}); err != nil { t.Fatal(err) }
	if err := SaveNotificationSettings(&model.NotificationSetting{
		Enabled: true, Recipients: "one@example.test,two@example.test", Events: "login.failure",
	}); err != nil { t.Fatal(err) }
	if err := DB.Exec("CREATE TRIGGER reject_second_recipient BEFORE INSERT ON notification_deliveries WHEN NEW.recipient = 'two@example.test' BEGIN SELECT RAISE(ABORT, 'cannot insert'); END").Error; err != nil { t.Fatal(err) }
	if err := QueueNotification("login.failure", "batch-event", "message"); err == nil { t.Fatal("recipient insert error ignored") }
	var count int64
	if err := DB.Model(&model.NotificationDelivery{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("partial recipient batch: %d %v", count, err)
	}
	if err := DB.Exec("DROP TRIGGER reject_second_recipient").Error; err != nil { t.Fatal(err) }
	if err := QueueNotification("login.failure", "batch-event", "message"); err != nil { t.Fatal(err) }
	if err := DB.Model(&model.NotificationDelivery{}).Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("recipient batch: %d %v", count, err)
	}
}

func TestNotificationDeliveryCancellationStopsBetweenTasks(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.SMTPSetting{}, &model.NotificationDelivery{}); err != nil { t.Fatal(err) }
	rows := []model.NotificationDelivery{
		{EventType: "login.failure", EventKey: "first", Recipient: "one@example.test", Status: "pending"},
		{EventType: "login.failure", EventKey: "second", Recipient: "two@example.test", Status: "pending"},
	}
	if err := DB.Create(&rows).Error; err != nil { t.Fatal(err) }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	const callback = "test:cancel_notification_after_claim"
	if err := DB.Callback().Update().After("gorm:update").Register(callback, func(tx *gorm.DB) {
		if tx.Statement.Table == "notification_deliveries" { cancel() }
	}); err != nil { t.Fatal(err) }
	defer DB.Callback().Update().Remove(callback)
	if _, err := processNotificationQueueContext(ctx, 10); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation: %v", err)
	}
	var saved []model.NotificationDelivery
	if err := DB.Order("id ASC").Find(&saved).Error; err != nil { t.Fatal(err) }
	if len(saved) != 2 || saved[0].Status != "retry" || saved[0].Attempts != 1 ||
		saved[1].Status != "pending" || saved[1].Attempts != 0 {
		t.Fatalf("unexpected delivery states: %+v", saved)
	}
}
