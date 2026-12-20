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
	for _, dialect := range []string{"mysql", "sqlite", ""} {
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
	must(db.Create(&model.PushDelivery{IdModel:model.IdModel{Id:701},ChannelId:22,UserId:503,EventType:"fixture",EventKey:"push-fixture",Status:"failed",LastError:"opaque historical diagnostic"}))
	must(db.Create(&model.NotificationDelivery{IdModel:model.IdModel{Id:702},EventType:"fixture",EventKey:"smtp-fixture",Recipient:"fixture@example.test",Status:"failed",LastError:"opaque historical SMTP reply"}))
	must(db.Exec("ALTER TABLE push_deliveries DROP COLUMN last_error_code"))
	must(db.Exec("ALTER TABLE notification_deliveries DROP COLUMN last_error_code"))
	// This fixture deliberately starts before both v296 and v297.
	const legacySchemaVersion = 295
	must(db.Create(&model.Version{Version: legacySchemaVersion}))
	// Recreate the legacy text column exactly before seeding old installer rows.
	must(db.Exec("ALTER TABLE client_build_tasks DROP CONSTRAINT client_build_digest_valid, ALTER COLUMN sha256 TYPE varchar(64) USING encode(sha256, 'hex'), ALTER COLUMN sha256 SET NOT NULL"))
	legacy := strings.Repeat("A1", 32)
	must(db.Exec("INSERT INTO client_build_tasks(id,profile_id,requested_by,platform,version,config_snapshot,status,filename,sha256,bytes,error) VALUES (701,5,503,'windows','legacy','{}','ready','fixture.exe',?,512,''),(702,5,503,'windows','legacy','{}','pending','pending.exe','',0,''),(703,5,503,'windows','legacy','{}','ready','bad.exe','invalid',1,'')", legacy))
	if err := migrateRuntimeDatabase(db); err == nil || !strings.Contains(err.Error(), "checksum migration rejected 1 invalid historical row") {
		t.Fatalf("bad legacy checksum did not fail closed: %v", err)
	}
	var unchangedDigest, unchangedType string
	var unchangedVersion model.Version
	must(db.Raw("SELECT sha256 FROM client_build_tasks WHERE id=701").Scan(&unchangedDigest))
	must(db.Raw("SELECT pg_typeof(sha256)::text FROM client_build_tasks WHERE id=701").Scan(&unchangedType))
	must(db.Order("version DESC").Take(&unchangedVersion))
	if unchangedDigest != legacy || unchangedType != "character varying" || unchangedVersion.Version != legacySchemaVersion {
		t.Fatal("rejected historical digest migration changed rows, type or version")
	}
	must(db.Exec("DELETE FROM client_build_tasks WHERE id=703"))
	must(db.Exec("ALTER TABLE users DROP COLUMN ldap_identity, DROP COLUMN legacy_login_name"))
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
		var oldPackage, unfinished model.ClientBuildTask
		var digestType string
		must(db.Take(&oldPackage, 701))
		must(db.Take(&unfinished, 702))
		must(db.Raw("SELECT pg_typeof(sha256)::text FROM client_build_tasks WHERE id=701").Scan(&digestType))
		wire, err := oldPackage.Sha256.MarshalJSON()
		if err != nil || string(wire) != "\"" + strings.ToLower(legacy) + "\"" || digestType != "bytea" || len(unfinished.Sha256) != 0 || oldPackage.Filename != "fixture.exe" || oldPackage.Bytes != 512 || oldPackage.RequestedBy != 503 {
			t.Fatal("digest replay changed bytes, package metadata or hexadecimal HTTP representation")
		}
		if user.Username != "migration-fixture" || user.Password != "synthetic-opaque-hash" ||
			token.UserId != 503 || token.Token != "synthetic-session-marker" || peer.UserId != 503 ||
			peer.Uuid != "fixture-uuid" || membership.GroupRole != model.GroupRoleAdmin ||
			audit.ConnId != 29 || audit.FromUserId != 503 || version.Version != DatabaseVersion ||
			n != 2 || !db.Migrator().HasColumn(&model.User{}, "LDAPIdentity") {
			t.Fatal("historical account, session, devices, audit, ACL or migration replay changed unexpectedly")
		}
	}
	if err := db.Exec("UPDATE client_build_tasks SET sha256=decode('01','hex') WHERE id=701").Error; err == nil {
		t.Fatal("native schema accepted a malformed binary digest")
	}
	if err := db.Exec("UPDATE client_build_tasks SET status='ready' WHERE id=702").Error; err == nil {
		t.Fatal("native schema accepted a ready package without a digest")
	}
	var previous model.PushDelivery
	must(db.Take(&previous,701))
	if previous.LastErrorCode!=nil||previous.LastError!="opaque historical diagnostic"{t.Fatal("historical reason was guessed or altered")}
	must(db.Exec("UPDATE push_deliveries SET last_error_code=1 WHERE id=701"))
	must(db.Exec("UPDATE notification_deliveries SET last_error_code=7 WHERE id=702"))
	for _,c:=range []struct{view,want string;id int}{
		{"push_deliveries_reason_readable","dns",701},{"notification_deliveries_reason_readable","smtp_status",702},
	}{
		var label string
		must(db.Raw("SELECT reason FROM "+c.view+" WHERE id=?",c.id).Scan(&label))
		if label!=c.want{t.Fatal("incorrect reason from invoker view")}
		if err:=db.Exec("UPDATE "+c.view+" SET last_error_code=9 WHERE id=?",c.id).Error;err==nil{t.Fatal("reason view is writeable")}
	}
	if err:=db.Exec("UPDATE push_deliveries SET last_error_code=999 WHERE id=701").Error;err==nil{t.Fatal("unknown reason stored")}
	must(db.Exec("UPDATE push_deliveries SET last_error_code=NULL WHERE id=701"))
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
