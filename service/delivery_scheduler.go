package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

const sharedDatabaseRefresh = 5 * time.Second

func sharedDatabaseWorkersEnabled() bool {
	return sharedEventWorkersEnabled() || config.RuntimeBool("runtime.multi-instance-cache")
}

// Remote database changes cannot wake a process-local channel. Limit the
// sleep interval only in shared-database deployments.
func sharedDatabaseDeadline(delay time.Duration, scheduled bool) (time.Duration, bool) {
	if sharedDatabaseWorkersEnabled() && (!scheduled || delay > sharedDatabaseRefresh) {
		return sharedDatabaseRefresh, true
	}
	return delay, scheduled
}

// activeDeliveryClaim prevents a worker from changing a delivery after its lease
// has expired and another worker has claimed the row.
func activeDeliveryClaim(table interface{}, id uint, attempts int, lockedAt int64) *gorm.DB {
	return DB.Model(table).Where("id = ? AND status = ? AND attempts = ? AND locked_at = ?", id, "sending", attempts, lockedAt)
}

// scheduledDeliveryDelay reads the earliest task deadline. There is no
// periodic database scan while the queue is empty.
func scheduledDeliveryDelay(table interface{}, attempts int, leaseSeconds int64) (time.Duration, bool, error) {
	if DB == nil { return 0, false, errors.New("database is not initialized") }
	var pending struct {
		Due *int64 `gorm:"column:due"`
	}
	if err := DB.Model(table).
		Select("MIN(next_attempt_at) AS due").
		Where("status IN ? AND attempts < ?", []string{"pending", "retry"}, attempts).
		Scan(&pending).Error; err != nil {
		return 0, false, err
	}
	var sending struct {
		Due *int64 `gorm:"column:due"`
	}
	if err := DB.Model(table).
		Select("MIN(locked_at) AS due").
		Where("status = ?", "sending").
		Scan(&sending).Error; err != nil {
		return 0, false, err
	}
	if pending.Due == nil && sending.Due == nil { return 0, false, nil }
	var deadline int64
	if pending.Due != nil { deadline = *pending.Due }
	if sending.Due != nil {
		recoveryTime := *sending.Due + leaseSeconds + 1
		if pending.Due == nil || recoveryTime < deadline {
			deadline = recoveryTime
		}
	}
	delay := time.Until(time.Unix(deadline, 0))
	if delay < 0 { delay = 0 }
	return delay, true, nil
}

// A timer only runs when a persisted task has a known deadline. New messages
// interrupt it through the wake channel.
func waitForWork(wake <-chan struct{}, due time.Duration, hasDeadline bool) {
	waitForWorkContext(context.Background(), wake, due, hasDeadline)
}

// The scheduler restores persisted jobs at startup and after interruption.
// Single-instance wakeups follow task inserts and retry deadlines; shared
// deployments also recheck the database periodically.
func runDeliveryScheduler(ctx context.Context, wake <-chan struct{}, table interface{},
	maxAttempts int, leaseSeconds int64, process func(int) (int, error), category string) {
	for {
		if ctx.Err() != nil { return }
		_, processErr := process(10)
		if ctx.Err() != nil { return }
		if processErr != nil {
			if Logger != nil { Logger.WithError(processErr).Warn(fmt.Sprintf("%s delivery error", category)) }
			if !waitForWorkContext(ctx, wake, 10*time.Second, true) { return }
			continue
		}
		delay, pending, err := scheduledDeliveryDelay(table, maxAttempts, leaseSeconds)
		if err != nil {
			if Logger != nil { Logger.WithError(err).Warn(fmt.Sprintf("%s scheduling error", category)) }
			if !waitForWorkContext(ctx, wake, 10*time.Second, true) { return }
			continue
		}
		delay, pending = sharedDatabaseDeadline(delay, pending)
		if !waitForWorkContext(ctx, wake, delay, pending) { return }
	}
}

func startPersonalDeliverySchedulers() {
	for i := 0; i < 2; i++ {
		launchServiceWorker(func(ctx context.Context) {
			runDeliveryScheduler(ctx, pushDeliveryWake, &model.PushDelivery{},
				pushMaxAttempts, pushDeliveryLeaseSeconds, func(limit int) (int, error) {
					return processPushQueueContext(ctx, limit)
				}, "push")
		})
	}
}

func startAdministrativeMailScheduler(wake <-chan struct{}) {
	launchServiceWorker(func(ctx context.Context) {
		runDeliveryScheduler(ctx, wake, &model.NotificationDelivery{},
			3, 60, func(limit int) (int, error) {
				return processNotificationQueueContext(ctx, limit)
			}, "administrative email")
	})
}

