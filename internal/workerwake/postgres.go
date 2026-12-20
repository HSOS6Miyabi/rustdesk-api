package workerwake

import (
	"context"
	"errors"
	"net"
	"time"

	"github.com/jackc/pgx/v5"
)

type postgresListener struct{ conn *pgx.Conn }

var errListenConnect = errors.New("worker notification database connection failed")
var errListenArm = errors.New("worker notification subscriptions could not be armed")
var errListenWait = errors.New("worker notification connection interrupted")

// PostgreSQLConnector can be fed only the already-validated runtime Timescale
// DSN from the caller. It never logs the underlying error, which could carry
// connection details. Its one session is separate from the SQL query pool, so
// max_open_conns=1 cannot deadlock scheduler queries.
func PostgreSQLConnector(runtimeDSN string) func(context.Context) (ClockedListener, error) {
	return func(ctx context.Context) (ClockedListener, error) {
		cfg, err := pgx.ParseConfig(runtimeDSN)
		if err != nil {
			return nil, errListenConnect
		}
		// TCP kernel keepalives detect silent network loss without polling SQL;
		// the validated runtime DSN still owns TLS and the network/socket path.
		dial := net.Dialer{Timeout: 5 * time.Second, KeepAliveConfig: net.KeepAliveConfig{Enable: true, Idle: 15 * time.Second, Interval: 5 * time.Second, Count: 3}}
		cfg.DialFunc = dial.DialContext
		c, err := pgx.ConnectConfig(ctx, cfg)
		if err != nil {
			return nil, errListenConnect
		}
		return &postgresListener{conn: c}, nil
	}
}

func (p *postgresListener) Arm(ctx context.Context, names []string) error {
	tx, err := p.conn.Begin(ctx)
	if err != nil {
		return errListenArm
	}
	// runConnection closes the connection if setup fails or is canceled.
	defer tx.Rollback(ctx)
	for _, name := range names {
		if _, err := tx.Exec(ctx, "LISTEN "+pgx.Identifier{name}.Sanitize()); err != nil {
			return errListenArm
		}
	}
	if tx.Commit(ctx) != nil {
		return errListenArm
	}
	return nil
}

func (p *postgresListener) Wait(ctx context.Context) (string, string, error) {
	msg, err := p.conn.WaitForNotification(ctx)
	if err != nil {
		return "", "", errListenWait
	}
	return msg.Channel, msg.Payload, nil
}

func (p *postgresListener) Close(ctx context.Context) error { return p.conn.Close(ctx) }
