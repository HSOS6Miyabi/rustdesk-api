package service

import (
	"github.com/lejianwen/rustdesk-api/v2/internal/logrange"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"sort"
	"sync"
	"strings"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var notificationDeliveryWake = make(chan struct{}, 1)
var notificationWorkerOnce sync.Once

func wakeNotificationDelivery() {
	select { case notificationDeliveryWake <- struct{}{}: default: }
}

var notificationEventNames = map[string]string{
	"login.failure": "登录异常",
	"deployment.changed": "设备登记许可变更",
	"session.disconnect_requested": "远程会话结束请求",
	"session.ended": "远程会话已结束",
	"audit.file": "文件传输记录",
}

func NotificationEventCatalog() []string {
	events := make([]string, 0, len(notificationEventNames))
	for name := range notificationEventNames { events = append(events, name) }
	sort.Strings(events)
	return events
}

func CurrentNotificationSettings() (*model.NotificationSetting, error) {
	record := &model.NotificationSetting{}
	if DB == nil {
		return &model.NotificationSetting{IdModel: model.IdModel{Id: 1}}, nil
	}
	err := DB.Where("id = ?", 1).First(record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &model.NotificationSetting{IdModel: model.IdModel{Id: 1}}, nil
	}
	return record, err
}

func SaveNotificationSettings(settings *model.NotificationSetting) error {
	if settings == nil { return errors.New("notification settings are required") }
	seen := map[string]bool{}
	recipients := make([]string, 0, 5)
	for _, part := range strings.FieldsFunc(settings.Recipients, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	}) {
		s := strings.ToLower(strings.TrimSpace(part))
		if s == "" { continue }
		addr, err := mail.ParseAddress(s)
		if err != nil || addr.Address != s || strings.ContainsAny(s, "\r\n") {
			return errors.New("notification email address is invalid")
		}
		if !seen[s] { seen[s] = true; recipients = append(recipients, s) }
	}
	if len(recipients) > 5 { return errors.New("no more than five notification recipients are supported") }
	seen = map[string]bool{}
	events := make([]string, 0, len(notificationEventNames))
	for _, part := range strings.FieldsFunc(settings.Events, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	}) {
		event := strings.TrimSpace(part)
		if event == "" { continue }
		if _, allowed := notificationEventNames[event]; !allowed {
			return fmt.Errorf("unsupported notification event %s", event)
		}
		if !seen[event] { seen[event] = true; events = append(events, event) }
	}
	if settings.Enabled && (len(recipients) == 0 || len(events) == 0) {
		return errors.New("enabled notifications require recipients and events")
	}
	sort.Strings(recipients)
	sort.Strings(events)
	settings.Recipients = strings.Join(recipients, ",")
	settings.Events = strings.Join(events, ",")
	settings.Id = 1
	err:=DB.Transaction(func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "id"}},
			DoUpdates: clause.AssignmentColumns([]string{"enabled", "recipients", "events", "updated_at"}),
		}).Create(settings).Error
	})
	if err==nil {invalidateAdministrativeNotificationActivity()}
	return err
}

func notificationReference(ref string) string {
	if ref == "" {
		salt := make([]byte, 16)
		if _, err := rand.Read(salt); err == nil { ref = hex.EncodeToString(salt) }
	}
	sum := sha256.Sum256([]byte(ref))
	return hex.EncodeToString(sum[:])
}

// QueueNotification writes an optional email to the delivery queue. It does
// not contact an SMTP server from within a user or device request.
func QueueNotification(event, reference, description string) error {
	label, supported := notificationEventNames[event]
	if !supported { return errors.New("unsupported notification event") }
	if DB == nil { return nil }
	config, err := notificationSettingsForEvent(event)
	if err != nil || config == nil { return err }
	description = utils.BoundedUTF8Text(description, 2000)
	now := time.Now().Unix()
	key := notificationReference(reference)
	rows := make([]model.NotificationDelivery, 0, 5)
	for _, recipient := range strings.Split(config.Recipients, ",") {
		if recipient == "" { continue }
		rows = append(rows, model.NotificationDelivery{
			EventType: event, EventKey: key, Recipient: recipient,
			Subject: "[RustDesk] " + label, Body: label + "\n\n" + description,
			Status: "pending", NextAttemptAt: now,
		})
	}
	if len(rows) == 0 { return nil }
	if err := DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error; err != nil {
		return err
	}
	wakeNotificationDelivery()
	return nil
}

// NotifyEvent records an active alert durably. Delivery to SMTP remains
// asynchronous, and the outbox survives process restarts.
func NotifyEvent(event, reference, description string) {
	if !hasAdministrativeNotification(event) { return }
	eventAdmission.RLock()
	defer eventAdmission.RUnlock()
	if eventAdmission.closed { return }
	if err := persistNotificationEvent(event, reference, description); err != nil {
		rejectedNotificationEvents.Add(1)
		if Logger != nil { Logger.WithError(err).Warn("cannot persist administrative notification") }
	}
}

func ListNotificationDeliveries(page, size uint,sort ...string) ([]model.NotificationDelivery, int64, error) {
 return ListNotificationDeliveriesInRange(page,size,logrange.Range{},sort...)
}

func ListNotificationDeliveriesInRange(page, size uint, bounds logrange.Range,sort ...string) ([]model.NotificationDelivery, int64, error) {
	if page == 0 { page = 1 }
	if size == 0 { size = 20 }
	if size > 100 { size = 100 }
	query := DB.Model(&model.NotificationDelivery{})
	var total int64
	query = ApplyLogDateRange(query, bounds)
	if err := query.Count(&total).Error; err != nil { return nil, 0, err }
	var rows []model.NotificationDelivery
	err := query.Order("id DESC").Scopes(Paginate(page, size),SortScope(sort...)).Find(&rows).Error
	return rows, total, err
}

func RetryNotification(id uint) error {
	if id == 0 { return errors.New("invalid notification ID") }
	r := DB.Model(&model.NotificationDelivery{}).
		Where("id = ? AND status = ?", id, "failed").
		Updates(map[string]interface{}{"status": "pending", "next_attempt_at": time.Now().Unix(), "attempts": 0, "last_error": ""})
	if r.Error != nil { return r.Error }
	if r.RowsAffected == 0 { return errors.New("delivery is not eligible for retry") }
	wakeNotificationDelivery()
	return nil
}

// ProcessNotificationQueue sends a bounded batch with an atomic database
// claim. Sending status expires after 60 seconds if a worker was interrupted.
func ProcessNotificationQueue(limit int) (int, error) {
	return processNotificationQueueContext(context.Background(), limit)
}

func processNotificationQueueContext(ctx context.Context, limit int) (int, error) {
	if err := ctx.Err(); err != nil { return 0, err }
	if DB == nil { return 0, nil }
	if limit < 1 || limit > 20 { limit = 10 }
	now := time.Now().Unix()
	var rows []model.NotificationDelivery
	err := DB.WithContext(ctx).Where("(status IN ? AND attempts < ? AND next_attempt_at <= ?) OR (status = ? AND locked_at < ?)",
		[]string{"pending", "retry"}, 3, now, "sending", now - 60).
		Order("id ASC").Limit(limit).Find(&rows).Error
	if err != nil { return 0, err }
	sent := 0
	for _, row := range rows {
		if err := ctx.Err(); err != nil { return sent, err }
		now = time.Now().Unix()
		claim := DB.Model(&model.NotificationDelivery{}).
			Where("id = ? AND status = ? AND attempts = ? AND locked_at = ?", row.Id, row.Status, row.Attempts, row.LockedAt).
			Updates(map[string]interface{}{"status":"sending", "locked_at":now})
		if claim.Error != nil { return sent, claim.Error }
		if claim.RowsAffected != 1 { continue }
		sendErr := SendMail(row.Recipient, row.Subject, row.Body, adminNoticePresentation(notificationEventNames[row.EventType], row.Subject, row.Body))
		values := map[string]interface{}{"attempts": row.Attempts+1, "locked_at":int64(0)}
		if sendErr == nil {
			values["status"] = "sent"
			values["sent_at"] = time.Now().Unix()
			values["last_error"] = ""
		} else {
			values["last_error"] = utils.BoundedUTF8Text(sendErr.Error(), 500)
			if row.Attempts+1 >= 3 { values["status"] = "failed" } else {
				values["status"] = "retry"
				values["next_attempt_at"] = time.Now().Unix() + int64(60*(row.Attempts+1))
			}
		}
		result := activeDeliveryClaim(&model.NotificationDelivery{}, row.Id, row.Attempts, now).Updates(values)
		if result.Error != nil { return sent, result.Error }
		if result.RowsAffected == 1 && sendErr == nil { sent++ }
	}
	return sent, nil
}

func StartNotificationWorker() {
	notificationWorkerOnce.Do(func() {
		launchServiceWorker(func(ctx context.Context) {
			startEventOutboxWorker(ctx, notificationOutboxWake, &model.NotificationEventOutbox{}, func(limit int) (int, error) {
				return processNotificationEventOutboxContext(ctx, limit)
			}, "administrative")
		})
		startAdministrativeMailScheduler(notificationDeliveryWake)
	})
}
