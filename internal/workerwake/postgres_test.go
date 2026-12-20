package workerwake

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestNativeNotificationsCommitRollbackAndReconnect(t *testing.T) {
	dsn := os.Getenv("RUSTDESK_TEST_NOTIFY_DSN")
	if dsn == "" {
		t.Skip("disposable TimescaleDB notification DSN not configured")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil || (cfg.Host != "127.0.0.1" && cfg.Host != "::1") || cfg.Database != "rustdesk_gate_notify" {
		t.Fatal("notification fixture requires an exact disposable loopback database")
	}
	for _, f := range cfg.Fallbacks {
		if f.Host != cfg.Host || f.Port != cfg.Port {
			t.Fatal("notification fixture disallows remote fallback")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	writer, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal("fixture connection failed")
	}
	defer writer.Close(ctx)
	var extension bool
	if err := writer.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_catalog.pg_extension WHERE extname='timescaledb')").Scan(&extension); err != nil || !extension {
		t.Fatal("TimescaleDB fixture not enabled")
	}
	f := NewFanout()
	discover := make(chan uint32, 4)
	done := make(chan struct{})
	go func() {
		defer close(done)
		Run(ctx, f, func(ctx context.Context) (ClockedListener, error) {
			l, err := PostgreSQLConnector(dsn)(ctx)
			if err == nil {
				discover <- l.(*postgresListener).conn.PgConn().PID()
			}
			return l, err
		})
	}()
	defer func() { cancel(); event(t, done) }()
	pid := <-discover
	for i := range f.topics {
		event(t, f.Wake(Topic(i)))
	}
	tx, err := writer.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "SELECT pg_catalog.pg_notify('rd_wake_installer', '')"); err != nil {
		t.Fatal(err)
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Exec(ctx, "SELECT pg_catalog.pg_notify('rd_wake_email_delivery', '')"); err != nil {
		t.Fatal(err)
	}
	event(t, f.Wake(EmailDelivery))
	select {
	case <-f.Wake(Installer):
		t.Fatal("rolled-back wake leaked")
	default:
	}
	if _, err := writer.Exec(ctx, "SELECT pg_catalog.pg_notify('rd_wake_installer', '')"); err != nil {
		t.Fatal(err)
	}
	event(t, f.Wake(Installer))
	var terminated bool
	if err := writer.QueryRow(ctx, "SELECT pg_catalog.pg_terminate_backend($1)", int32(pid)).Scan(&terminated); err != nil || !terminated {
		t.Fatal("failed to disrupt only this test listener")
	}
	if next := <-discover; next == pid {
		t.Fatal("listener reused terminated session")
	}
	for i := range f.topics {
		event(t, f.Wake(Topic(i)))
	}
}
