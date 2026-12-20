package main

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/lib/orm"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

func timescaleTestConfig(t *testing.T, variable, database string) config.Config {
	t.Helper()
	dsn := os.Getenv(variable)
	if dsn == "" {
		t.Skip("set " + variable + " to an isolated loopback fixture")
	}
	p, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid isolated fixture DSN")
	}
	ip := net.ParseIP(p.Host)
	if p.Database != database || ip == nil || !ip.IsLoopback() {
		t.Fatal("tests require their exact disposable database name and numeric loopback host")
	}
	return config.Config{
		Gorm: config.Gorm{Type: config.TypePostgresql, MaxOpenConns: 4, MaxIdleConns: 2},
		Postgresql: config.Postgresql{
			Host: p.Host, Port: strconv.Itoa(int(p.Port)), User: p.User, Password: p.Password,
			Dbname: p.Database, Sslmode: "disable", TimeZone: "UTC",
		},
	}
}

func requireDisposablePublicTables(t *testing.T, cfg config.Config, want int) {
	t.Helper()
	dsn, err := cfg.TimescaleDSN()
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("open isolated fixture")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var count int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM information_schema.tables WHERE table_schema='public' AND table_type='BASE TABLE'").Scan(&count); err != nil {
		t.Fatal("read isolated fixture tables")
	}
	if count != want {
		t.Fatalf("disposable fixture has %d public tables; expected %d", count, want)
	}
}

func TestRuntimeTimescaleGateRejectsPlainBeforeAnyWrite(t *testing.T) {
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_PLAIN_POSTGRES_DSN", "rustdesk_gate_plain")
	requireDisposablePublicTables(t, cfg, 0)
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	if db, err := openRuntimeDatabase(cfg, logger); db != nil || !errors.Is(err, orm.ErrTimescaleExtensionMissing) {
		t.Fatalf("plain PostgreSQL gate failed: %v", err)
	}
	requireDisposablePublicTables(t, cfg, 0)
	for _, dialect := range []string{config.TypeMysql, config.TypeSqlite, ""} {
		cfg.Gorm.Type = dialect
		if db, err := openRuntimeDatabase(cfg, logger); db != nil || !errors.Is(err, config.ErrTimescaleRequired) {
			t.Fatalf("obsolete driver %q was not rejected: %v", dialect, err)
		}
	}
	cfg.Gorm.Type = config.TypePostgresql
	requireDisposablePublicTables(t, cfg, 0)
}

func TestRuntimeTimescaleReplaysExistingAccountsSessionsAndACL(t *testing.T) {
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_TIMESCALE_DSN", "rustdesk_gate_timescale")
	requireDisposablePublicTables(t, cfg, 0)
	oldLogger := global.Logger
	global.Logger = logrus.New()
	global.Logger.SetOutput(io.Discard)
	t.Cleanup(func() { global.Logger = oldLogger })

	db, err := openRuntimeDatabase(cfg, global.Logger)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	must := func(result *gorm.DB) {
		t.Helper()
		if result.Error != nil {
			t.Fatal(result.Error)
		}
	}
	if err := db.AutoMigrate(databaseMigrationModels...); err != nil {
		t.Fatal(err)
	}
	user := model.User{IdModel: model.IdModel{Id: 503}, Username: "migration-fixture", Password: "synthetic-opaque-hash", GroupId: 31}
	must(db.Create(&user))
	must(db.Create(&model.Group{IdModel: model.IdModel{Id: 31}, Name: "fixture-group", Type: model.GroupTypeDefault}))
	must(db.Create(&model.UserToken{IdModel: model.IdModel{Id: 874}, UserId: 503, Token: "synthetic-session-marker", ExpiredAt: time.Now().Add(time.Hour).Unix()}))
	must(db.Create(&model.Peer{RowId: 615, Id: "fixture-device", Uuid: "fixture-uuid", UserId: 503, GroupId: 31}))
	must(db.Create(&model.GroupMembership{GroupId: 31, UserId: 503, GroupRole: model.GroupRoleAdmin}))
	must(db.Create(&model.AuditConn{IdModel: model.IdModel{Id: 481}, PeerId: "fixture-device", FromUserId: 503, ConnId: 29}))
	must(db.Create(&model.Version{Version: DatabaseVersion - 1}))
	must(db.Exec("ALTER TABLE users DROP COLUMN ldap_identity, DROP COLUMN legacy_login_name"))
	// Exact legacy text preimages; exercise the native application migrator.
	must(db.Exec("ALTER TABLE audit_conns ALTER COLUMN action DROP DEFAULT, ALTER COLUMN action TYPE text USING action::text"))
	must(db.Exec("UPDATE audit_conns SET action='close' WHERE id=481"))
	must(db.Exec("UPDATE audit_conns SET action='unrecognized legacy action' WHERE id=481"))
	if err := migrateRuntimeDatabase(db); err == nil { t.Fatal("invalid legacy action unexpectedly migrated") }
	var legacyAction string
	must(db.Raw("SELECT action FROM audit_conns WHERE id=481").Scan(&legacyAction))
	if legacyAction != "unrecognized legacy action" { t.Fatal("migration failure altered the historical value") }
	must(db.Exec("UPDATE audit_conns SET action='close' WHERE id=481"))
	must(db.Exec(`ALTER TABLE audit_conns ALTER COLUMN action TYPE text COLLATE "C" USING action::text`))
	if err:=migrateRuntimeDatabase(db);err==nil || !strings.Contains(err.Error(),"unsupported lexical collation"){t.Fatal("explicit action collation was not refused")}
	must(db.Raw("SELECT action FROM audit_conns WHERE id=481").Scan(&legacyAction))
	if legacyAction!="close"{t.Fatal("collation rejection changed action")}
	must(db.Exec(`ALTER TABLE audit_conns ALTER COLUMN action TYPE text COLLATE "default" USING action::text`))
	must(db.Exec("INSERT INTO audit_conns(id,peer_id,action) VALUES (482,'fixture-device','new'),(483,'fixture-device',''),(484,'fixture-device','new')"))
	must(db.Exec("INSERT INTO login_logs(id,user_id,ip) VALUES (501,503,'192.0.2.10'),(502,503,'2001:0DB8::1'),(503,503,''),(504,503,'legacy-label'),(505,503,NULL)"))

	must(db.Exec("SELECT pg_catalog.setval(pg_catalog.pg_get_serial_sequence('users','id'), 600)"))

	for pass := 0; pass < 2; pass++ {
		if err := migrateRuntimeDatabase(db); err != nil {
			t.Fatalf("migration pass %d: %v", pass+1, err)
		}
		var user model.User
		var token model.UserToken
		var peer model.Peer
		var membership model.GroupMembership
		var audit model.AuditConn
		var version model.Version
		var n int64
		must(db.Take(&user, 503))
		must(db.Take(&token, 874))
		must(db.Where("row_id = ?", 615).Take(&peer))
		must(db.Where("group_id = ? AND user_id = ?", 31, 503).Take(&membership))
		must(db.Take(&audit, 481))
		must(db.Order("version DESC").Take(&version))
		must(db.Model(&model.Version{}).Count(&n))
		if user.Username != "migration-fixture" || user.Password != "synthetic-opaque-hash" ||
			token.UserId != 503 || token.Token != "synthetic-session-marker" || peer.UserId != 503 ||
			peer.Uuid != "fixture-uuid" || membership.GroupRole != model.GroupRoleAdmin ||
			audit.ConnId != 29 || audit.FromUserId != 503 || version.Version != DatabaseVersion ||
			n != 2 || !db.Migrator().HasColumn(&model.User{}, "LDAPIdentity") {
			t.Fatal("historical account, session, devices, audit, ACL or migration replay changed unexpectedly")
		}
	}
	var cats []model.AuditConn
	must(db.Model(&model.AuditConn{}).Where("action = ?", int16(1)).Scopes(service.SortScope("action", "desc")).Find(&cats))
	if len(cats) != 1 || cats[0].Id != 481 || cats[0].Action != model.AuditActionClose {
		t.Fatal("numeric action lookup or original wire label changed")
	}
	for direction,want:=range map[string][]uint{"asc":{483,481,482,484},"desc":{482,484,481,483}}{
		var ids []uint
		must(db.Model(&model.AuditConn{}).Scopes(service.SortScope("action",direction)).Pluck("id",&ids))
		if len(ids)!=len(want){t.Fatal("missing actions")}
		for i:=range want{if ids[i]!=want[i]{t.Fatal("native action sort changed lexical order or stable tie-break")}}
	}
	var logs []model.LoginLog
	must(db.Model(&model.LoginLog{}).Scopes(service.SortScope("ip", "asc")).Find(&logs))
	if len(logs) != 5 || logs[0].Id != 503 || logs[1].Ip != "192.0.2.10" || logs[2].Ip != "2001:0DB8::1" || logs[3].Ip != "legacy-label" || logs[4].Id != 505 {
		t.Fatal("legacy IP display or lexical sort changed")
	}
	must(db.Create(&model.LoginLog{UserId:503, Ip:"192.0.2.11"}))
	var label string
	must(db.Raw("SELECT action FROM audit_conn_action_readable WHERE id=481").Scan(&label))
	if label != "close" { t.Fatal("incorrect read-only action label") }
	var writableViews int64
	must(db.Raw("SELECT count(*) FROM information_schema.views WHERE table_schema=current_schema() AND table_name='audit_conn_action_readable' AND is_updatable<>'NO'").Scan(&writableViews))
	if writableViews != 0 { t.Fatal("reporter projection is updatable") }
	if err:=db.Exec("UPDATE audit_conns SET action=9 WHERE id=481").Error;err==nil { t.Fatal("unknown action accepted") }
	newUser := model.User{Username: "fixture-next-id"}
	must(db.Create(&newUser))
	if newUser.Id != 601 {
		t.Fatalf("preserved sequence did not allocate 601: %d", newUser.Id)
	}
	if err := db.Create(&model.User{Username: "migration-fixture"}).Error; err == nil {
		t.Fatal("duplicate username no longer rejected")
	}
	if err := db.Create(&model.Peer{RowId: 615, Id: "another-fixture-device"}).Error; err == nil {
		t.Fatal("duplicate peer primary key no longer rejected")
	}
}

func TestRuntimeTimescaleConnectsThroughUnixSocket(t *testing.T) {
	socket := os.Getenv("RUSTDESK_TEST_TIMESCALE_UNIX_SOCKET")
	if socket == "" {
		t.Skip("set the isolated TimescaleDB Unix socket fixture")
	}
	if !strings.HasPrefix(socket, "/") || filepath.Base(filepath.Dir(socket)) != "rd-unix" {
		t.Fatal("refusing a socket outside the disposable runner fixture")
	}
	const port = 55432
	const database = "rustdesk_gate_unix"
	fixturePath := filepath.Join(socket, ".s.PGSQL."+strconv.Itoa(port))
	fi, err := os.Stat(fixturePath)
	if err != nil || fi.Mode()&os.ModeSocket == 0 {
		t.Fatal("the exact Unix socket fixture is missing")
	}

	// Reproduce the previous code: Go escapes a path placed in URL.Host,
	// and the pinned pgx driver rejects the resulting URL before dialing.
	legacy := url.URL{
		Scheme: "postgres", Host: net.JoinHostPort(socket, strconv.Itoa(port)),
		Path: "/" + database, User: url.UserPassword("rustdesk", "test-only-password"),
	}
	if _, err := pgx.ParseConfig(legacy.String()); err == nil {
		t.Fatal("expected the old socket URL to be rejected by pgx")
	}

	cfg := config.Config{
		Gorm: config.Gorm{Type: config.TypePostgresql, MaxOpenConns: 1, MaxIdleConns: 1},
		Postgresql: config.Postgresql{
			Host: socket, Port: strconv.Itoa(port), User: "rustdesk", Password: "test-only-password",
			Dbname: database, Sslmode: "disable", TimeZone: "UTC",
		},
	}
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	db, err := openRuntimeDatabase(cfg, logger)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var actualDB string
	var isUnix bool
	if err := conn.QueryRowContext(ctx, "SELECT current_database(), inet_client_addr() IS NULL").Scan(&actualDB, &isUnix); err != nil {
		t.Fatal(err)
	}
	if actualDB != database || !isUnix {
		t.Fatal("driver did not open the intended TimescaleDB over a Unix socket")
	}
	cfg.Postgresql.Host += ",127.0.0.1"
	if dsn, err := cfg.TimescaleDSN(); err == nil || dsn != "" {
		t.Fatal("a local socket configuration must not fan out to a TCP host")
	}
}
