package service

import (
	"context"
	"errors"

	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/lejianwen/rustdesk-api/v2/internal/workerwake"
	"gorm.io/gorm"
)

func sharedDatabaseWorkersEnabled() bool {
	return sharedEventWorkersEnabled() || config.RuntimeBool("runtime.multi-instance-cache")
}

func StartSharedDatabaseWake(cfg *config.Config) error {
	if !sharedDatabaseWorkersEnabled() {
		return nil
	}
	dsn, err := cfg.TimescaleDSN()
	if err != nil {
		return errors.New("worker notification database configuration is not valid")
	}
	launchServiceWorker(func(ctx context.Context) {
		workerwake.RunDispatch(ctx, func(t workerwake.Topic) {
			switch t {
			case workerwake.Installer:
				wakeClientBuildWorker()
			case workerwake.PushDelivery:
				wakePushDelivery()
			case workerwake.EmailDelivery:
				wakeNotificationDelivery()
			case workerwake.Presence:
				wakePushPresence()
			case workerwake.Sessions:
				wakeSessionMaintenance()
			case workerwake.PushEvents:
				wakePushOutbox()
			case workerwake.EmailEvents:
				wakeNotificationOutbox()
			}
		}, workerwake.PostgreSQLConnector(dsn))
	})
	return nil
}

// Only constants are SQL identifiers and payload is empty. Notifications are
// hints delivered at commit; persistent rows/deadlines remain authoritative.
// Active heartbeat timestamp updates are intentionally not triggers.
func InstallSharedDatabaseWakeSchema(tx *gorm.DB) error {
	if tx.Dialector.Name() != "postgres" {
		return nil
	}
	if err := tx.Exec(`CREATE OR REPLACE FUNCTION rd_notify_worker() RETURNS trigger
 LANGUAGE plpgsql AS $fn$ BEGIN
    PERFORM pg_catalog.pg_notify(TG_ARGV[0], '');
    RETURN NULL;
 END; $fn$`).Error; err != nil {
		return err
	}
	type wakeRule struct{ table, channel, updateCols, eligible, movesEarlier string }
	rules := []wakeRule{
		{"client_build_tasks", "rd_wake_installer", "status", "NEW.status='pending'", "OLD.status IS DISTINCT FROM NEW.status"},
		{"push_deliveries", "rd_wake_push_delivery", "status, next_attempt_at", "NEW.status IN ('pending','retry')", "OLD.status IS DISTINCT FROM NEW.status OR NEW.next_attempt_at < OLD.next_attempt_at"},
		{"notification_deliveries", "rd_wake_email_delivery", "status, next_attempt_at", "NEW.status IN ('pending','retry')", "OLD.status IS DISTINCT FROM NEW.status OR NEW.next_attempt_at < OLD.next_attempt_at"},
		{"push_presences", "rd_wake_presence", "online", "NEW.online", "NEW.online IS DISTINCT FROM OLD.online"},
		{"device_active_connections", "rd_wake_sessions", "", "TRUE", ""},
		{"device_disconnect_requests", "rd_wake_sessions", "status, expires_at", "NEW.status IN ('pending','delivered')", "OLD.status IS DISTINCT FROM NEW.status OR NEW.expires_at < OLD.expires_at"},
		{"push_event_outboxes", "rd_wake_push_events", "status, next_attempt_at, lease_until", "NEW.status IN ('pending','retry')", "OLD.status IS DISTINCT FROM NEW.status OR NEW.next_attempt_at < OLD.next_attempt_at OR NEW.lease_until < OLD.lease_until"},
		{"notification_event_outboxes", "rd_wake_email_events", "status, next_attempt_at, lease_until", "NEW.status IN ('pending','retry')", "OLD.status IS DISTINCT FROM NEW.status OR NEW.next_attempt_at < OLD.next_attempt_at OR NEW.lease_until < OLD.lease_until"},
	}
	for _, r := range rules {
		invoke := " EXECUTE FUNCTION rd_notify_worker('" + r.channel + "')"
		insert := "CREATE OR REPLACE TRIGGER rd_worker_insert AFTER INSERT ON " + r.table + " FOR EACH ROW WHEN (" + r.eligible + ")" + invoke
		if err := tx.Exec(insert).Error; err != nil {
			return err
		}
		if r.updateCols == "" {
			continue
		}
		update := "CREATE OR REPLACE TRIGGER rd_worker_update AFTER UPDATE OF " + r.updateCols + " ON " + r.table + " FOR EACH ROW WHEN ((" + r.eligible + ") AND (" + r.movesEarlier + "))" + invoke
		if err := tx.Exec(update).Error; err != nil {
			return err
		}
	}
	return nil
}
