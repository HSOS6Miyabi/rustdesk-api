package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/utils"
	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

var pushOutboxWake = make(chan struct{}, 1)
var notificationOutboxWake = make(chan struct{}, 1)
var rejectedPushEvents atomic.Int64
var rejectedNotificationEvents atomic.Int64

// RejectedEventCounts reports events that could not be written to the durable
// event table. Callers can observe database failures without silent loss.
func RejectedEventCounts() (push, notifications int64) {
	return rejectedPushEvents.Load(), rejectedNotificationEvents.Load()
}

func wakePushOutbox() {
	select { case pushOutboxWake <- struct{}{}: default: }
}

func wakeNotificationOutbox() {
	select { case notificationOutboxWake <- struct{}{}: default: }
}

// persistPushEventRow can be called inside the same transaction that changes
// device presence, keeping the state transition and its event together.
func persistPushEventRow(tx *gorm.DB, event PushEvent) (*model.PushEventOutbox, error) {
	if tx == nil { return nil, errors.New("database is unavailable") }
	encoded, err := json.Marshal(event)
	if err != nil { return nil, err }
	record := &model.PushEventOutbox{Payload: string(encoded)}
	if err := tx.Create(record).Error; err != nil { return nil, err }
	return record, nil
}

func persistPushEvent(event PushEvent) error {
	if DB == nil { return errors.New("database is unavailable") }
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := persistPushEventRow(DB.WithContext(ctx), event); err != nil {
		return err
	}
	wakePushOutbox()
	return nil
}

func persistNotificationEvent(event, reference, description string) error {
	if DB == nil { return errors.New("database is unavailable") }
	reference = utils.BoundedUTF8Text(reference, 512)
	description = utils.BoundedUTF8Text(description, 2000)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := DB.WithContext(ctx).Create(&model.NotificationEventOutbox{
		Event: event, Reference: reference, Description: description,
	}).Error; err != nil { return err }
	wakeNotificationOutbox()
	return nil
}

// ProcessPushEventOutbox is idempotent because delivery rows have a unique
// channel/event key. A crash between creating deliveries and deleting the
// outbox record can safely cause the record to be processed again.
// Single API instances use the event-driven processing path. Shared workers
// are optional and claim events before generating delivery records.
func sharedEventWorkersEnabled() bool {
	return config.RuntimeBool("runtime.shared-event-workers")
}

func claimOutboxRow(table interface{}, id uint) (string, bool, error) {
    owner := uuid.NewString()
    now := time.Now().Unix()
    result := DB.Model(table).
        Where("id = ? AND lease_until <= ? AND next_attempt_at <= ? AND status IN ?",
            id, now, now, []string{"pending", "retry"}).
        Updates(map[string]interface{}{
            "lease_until": now+60,
            "lease_owner": owner,
        })
    if result.Error != nil { return "", false, result.Error }
    return owner, result.RowsAffected == 1, nil
}

func releaseOutboxRow(table interface{}, id uint, owner string) error {
    return DB.Model(table).Where("id = ? AND lease_owner = ?",id,owner).
        Updates(map[string]interface{}{"lease_until": int64(0),"lease_owner":""}).Error
}

func deleteProcessedOutboxRow(table interface{}, id uint, owner string) error {
    query := DB.Where("id = ?",id)
    if owner != "" { query = query.Where("lease_owner = ?",owner) }
    return query.Delete(table).Error
}

func ProcessPushEventOutbox(limit int) (int, error) {
	return processPushEventOutboxContext(context.Background(), limit)
}

func processPushEventOutboxContext(ctx context.Context, limit int) (int, error) {
	if err := ctx.Err(); err != nil { return 0, err }
	if DB == nil { return 0, nil }
	if limit <= 0 || limit > 100 { limit = 20 }
	shared := sharedEventWorkersEnabled()
	query := DB.WithContext(ctx).Where("status IN ? AND next_attempt_at <= ?", []string{"pending", "retry"}, time.Now().Unix()).Order("id ASC").Limit(limit)
	if shared { query = query.Where("lease_until <= ?", time.Now().Unix()) }
	var rows []model.PushEventOutbox
	if err := query.Find(&rows).Error; err != nil { return 0, err }
	processed := 0
	var processErr error
	var firstErr error
	for _, row := range rows {
		if err := ctx.Err(); err != nil { return processed, err }
        owner := ""
		if shared {
			var claimed bool
			owner, claimed, processErr = claimOutboxRow(&model.PushEventOutbox{}, row.Id)
			if processErr != nil { return processed, processErr }
			if !claimed { continue }
		}
		var event PushEvent
		processErr = json.Unmarshal([]byte(row.Payload), &event)
		permanent := processErr != nil
		if processErr == nil {
			if event.Reference == "" { event.Reference = fmt.Sprintf("outbox:%d", row.Id) }
			processErr = processPushEvent(event)
		}
		if processErr != nil {
			if firstErr == nil { firstErr = processErr }
			if err := recordOutboxFailure(&model.PushEventOutbox{}, row.Id, row.Attempts, processErr, owner, permanent); err != nil { return processed, err }
			continue
		}
		if err:=deleteProcessedOutboxRow(&model.PushEventOutbox{}, row.Id, owner);err!=nil{return processed,err}
        processed++
	}
	return processed, firstErr
}

func ProcessNotificationEventOutbox(limit int) (int, error) {
	return processNotificationEventOutboxContext(context.Background(), limit)
}

func processNotificationEventOutboxContext(ctx context.Context, limit int) (int, error) {
	if err := ctx.Err(); err != nil { return 0, err }
	if DB == nil { return 0, nil }
	if limit <= 0 || limit > 100 { limit = 20 }
	shared := sharedEventWorkersEnabled()
	query := DB.WithContext(ctx).Where("status IN ? AND next_attempt_at <= ?", []string{"pending", "retry"}, time.Now().Unix()).Order("id ASC").Limit(limit)
	if shared { query = query.Where("lease_until <= ?", time.Now().Unix()) }
	var rows []model.NotificationEventOutbox
	if err := query.Find(&rows).Error; err != nil { return 0, err }
	processed := 0
	var processErr error
	var firstErr error
	for _, row := range rows {
		if err := ctx.Err(); err != nil { return processed, err }
        owner := ""
		if shared {
			var claimed bool
			owner, claimed, processErr = claimOutboxRow(&model.NotificationEventOutbox{}, row.Id)
			if processErr != nil { return processed, processErr }
			if !claimed { continue }
		}
		_, supported := notificationEventNames[row.Event]
		reference := row.Reference
		if reference == "" { reference = fmt.Sprintf("notification-outbox:%d", row.Id) }
		processErr = QueueNotification(row.Event, reference, row.Description)
		if processErr != nil {
			if firstErr == nil { firstErr = processErr }
			if err := recordOutboxFailure(&model.NotificationEventOutbox{}, row.Id, row.Attempts, processErr, owner, !supported); err != nil { return processed, err }
			continue
		}
		if err:=deleteProcessedOutboxRow(&model.NotificationEventOutbox{}, row.Id, owner);err!=nil{return processed,err}
        processed++
	}
	return processed, firstErr
}

func startEventOutboxWorker(ctx context.Context, wake <-chan struct{}, table interface{},
	process func(int) (int, error), name string) {
	for {
		if ctx.Err() != nil { return }
		count, err := process(20)
		if ctx.Err() != nil { return }
		if err != nil {
			if Logger != nil { Logger.WithError(err).Warn(name+" event persistence failed") }
			if !waitForWorkContext(ctx, wake, 10*time.Second, true) { return }
			continue
		}
		if count == 20 { continue }
		delay, scheduled, err := nextOutboxDelay(table)
		if err != nil {
			if Logger != nil { Logger.WithError(err).Warn(name+" outbox scheduling failed") }
			if !waitForWorkContext(ctx, wake, 10*time.Second, true) { return }
			continue
		}
		if sharedEventWorkersEnabled() && (!scheduled || delay > 5*time.Second) {
			delay, scheduled = 5*time.Second, true
		}
		if !waitForWorkContext(ctx, wake, delay, scheduled) { return }
	}
}
