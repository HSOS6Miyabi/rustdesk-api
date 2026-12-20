package orm

import (
	"context"
	"database/sql"
	"errors"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const TimescaleStartupTimeout = 5 * time.Second

const timescaleExtensionQuery = "SELECT EXISTS (SELECT 1 FROM pg_catalog.pg_extension WHERE extname = 'timescaledb')"

var ErrTimescaleExtensionMissing = errors.New("TimescaleDB is not enabled in the target database; have its operator provision the extension before starting RustDesk API")

var errTimescaleConnection = errors.New("could not verify the TimescaleDB connection; check the database address, database name, TLS, and privileges")

type PostgresqlConfig struct {
	Dsn          string
	MaxIdleConns int
	MaxOpenConns int
}

// VerifyTimescaleDB is read-only and checks this database, not a server-side
// list of extensions that merely happen to be available for installation.
// Do not surface driver errors: they can contain connection parameters.
func VerifyTimescaleDB(ctx context.Context, db *sql.DB) error {
	var installed bool
	if err := db.QueryRowContext(ctx, timescaleExtensionQuery).Scan(&installed); err != nil {
		return errTimescaleConnection
	}
	if !installed {
		return ErrTimescaleExtensionMissing
	}
	return nil
}

func OpenTimescaleDB(conf *PostgresqlConfig, logwriter logger.Writer) (*gorm.DB, error) {
	sqlDB, err := sql.Open("pgx", conf.Dsn)
	if err != nil {
		return nil, errTimescaleConnection
	}
	sqlDB.SetMaxOpenConns(conf.MaxOpenConns)
	sqlDB.SetMaxIdleConns(conf.MaxIdleConns)

	ctx, cancel := context.WithTimeout(context.Background(), TimescaleStartupTimeout)
	defer cancel()
	if err := VerifyTimescaleDB(ctx, sqlDB); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		DisableAutomaticPing:                    true, // The bounded extension query already connected.
		DisableForeignKeyConstraintWhenMigrating: true,
		Logger: logger.New(logwriter, logger.Config{
			SlowThreshold:        time.Second,
			LogLevel:             logger.Warn,
			ParameterizedQueries: true,
			Colorful:             true,
		}),
	})
	if err != nil {
		_ = sqlDB.Close()
		return nil, errTimescaleConnection
	}
	return db, nil
}
