package service

import (
	"context"
	"encoding/base64"
	"errors"
	"net/url"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Test-only PostgreSQL fixture. No worker is started, no artifact is downloaded,
// no published file is fabricated, and only synthetic model rows are used.
func TestSharedClientBuildNotifyNative(t *testing.T) {
	dsn := os.Getenv("RUSTDESK_TEST_BUILDER_NOTIFY_DSN")
	if dsn == "" {
		t.Skip("isolated native fixture only")
	}
	u, e := url.Parse(dsn)
	if e != nil || u.Scheme != "postgres" || u.Hostname() != "127.0.0.1" || u.Path != "/rustdesk_gate_builder_notify" || u.User == nil || u.User.Username() != "rustdesk" || u.RawQuery != "sslmode=disable" {
		t.Fatal("fixture loopback database guard")
	}
	port, e := strconv.Atoi(u.Port())
	if e != nil || port < 1 || port > 65535 {
		t.Fatal("fixture port guard")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal("fixture connect failed")
	}
	sqlDB, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	defer sqlDB.Close()
	old := DB
	DB = db
	defer func() { DB = old }()
	var name string
	if e = db.Raw("SELECT current_database()").Scan(&name).Error; e != nil || name != "rustdesk_gate_builder_notify" {
		t.Fatal("fixture database verification failed")
	}
	var extensions int64
	if e = db.Raw("SELECT count(*) FROM pg_extension WHERE extname IN ('timescaledb','pg_stat_statements')").Scan(&extensions).Error; e != nil || extensions != 2 {
		t.Fatal("missing fixture extensions")
	}
	var existing int64
	if e = db.Raw("SELECT count(*) FROM information_schema.tables WHERE table_schema='public' AND table_name IN ('client_build_tasks','client_build_profiles')").Scan(&existing).Error; e != nil || existing != 0 {
		t.Fatal("fixture requires fresh empty database")
	}
	if e = db.AutoMigrate(&model.ClientBuildTask{}, &model.ClientBuildProfile{}); e != nil {
		t.Fatal(e)
	}
	must := func(q string, args ...interface{}) {
		t.Helper()
		if e := db.Exec(q, args...).Error; e != nil {
			t.Fatal(e)
		}
	}
	// Candidate code exists only inside this isolated fixture.
	must(`CREATE FUNCTION fixture_builder_notify() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
   IF NEW.status='pending' THEN
     IF TG_OP='INSERT' THEN
       PERFORM pg_notify('fixture_builder_wake','');
     ELSIF OLD.status IS DISTINCT FROM NEW.status THEN
       PERFORM pg_notify('fixture_builder_wake','');
     END IF;
   END IF;
   RETURN NEW;
 END $$`)
	must("CREATE TRIGGER fixture_builder_notify AFTER INSERT OR UPDATE OF status ON client_build_tasks FOR EACH ROW EXECUTE FUNCTION fixture_builder_notify()")
	profile := &model.ClientBuildProfile{Name: "synthetic fixture", Platform: "linux-x64", Version: "1.5.3", Host: "synthetic.example.test", PublicKey: base64.StdEncoding.EncodeToString(make([]byte, 32))}
	if e = SaveClientBuildProfile(profile); e != nil {
		t.Fatal(e)
	}
	// A committed task from before either LISTEN must be found by initial snapshot.
	pre, e := QueueClientBuild(profile.Id, 1)
	if e != nil {
		t.Fatal(e)
	}
	listen := func() *pgx.Conn {
		t.Helper()
		c, e := pgx.Connect(ctx, dsn)
		if e != nil {
			t.Fatal("fixture listener connection failed")
		}
		if _, e = c.Exec(ctx, "LISTEN fixture_builder_wake"); e != nil {
			c.Close(ctx)
			t.Fatal(e)
		}
		return c
	}
	l1, l2 := listen(), listen()
	defer func() {
		l1.Close(context.Background())
		if l2 != nil {
			l2.Close(context.Background())
		}
	}()
	wait := func(c *pgx.Conn) {
		t.Helper()
		w, stop := context.WithTimeout(ctx, 3*time.Second)
		defer stop()
		n, e := c.WaitForNotification(w)
		if e != nil || n.Channel != "fixture_builder_wake" || n.Payload != "" {
			t.Fatalf("fixed notification missing or unexpected: %v", e)
		}
	}
	quiet := func(c *pgx.Conn, d time.Duration) error {
		w, stop := context.WithTimeout(ctx, d)
		defer stop()
		n, e := c.WaitForNotification(w)
		if e == nil || n != nil || !errors.Is(e, context.DeadlineExceeded) {
			return errors.New("unexpected notification or listener failure")
		}
		if c.IsClosed() {
			return errors.New("listener closed during bounded observation")
		}
		return nil
	}
	quietBoth := func(d time.Duration) {
		t.Helper()
		for _, c := range []*pgx.Conn{l1, l2} {
			if e := quiet(c, d); e != nil {
				t.Fatal(e)
			}
		}
	}
	snapshot := func(id uint) string {
		t.Helper()
		var row model.ClientBuildTask
		if e := db.First(&row, id).Error; e != nil {
			t.Fatal(e)
		}
		return row.Status
	}
	if snapshot(pre.Id) != "pending" {
		t.Fatal("initial snapshot lost pre-LISTEN commit")
	}
	quietBoth(150 * time.Millisecond)
	// The listener must observe neither speculative writes nor rolled-back writes.
	newTask := func() *model.ClientBuildTask {
		return &model.ClientBuildTask{ProfileID: profile.Id, RequestedBy: 1, Platform: "linux-x64", Version: "1.5.3", ConfigSnapshot: "{}", Status: "pending", Filename: "synthetic.zip"}
	}
	rolled := newTask()
	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	if e = tx.Create(rolled).Error; e != nil {
		tx.Rollback()
		t.Fatal(e)
	}
	quietBoth(150 * time.Millisecond)
	if e = tx.Rollback().Error; e != nil {
		t.Fatal(e)
	}
	quietBoth(150 * time.Millisecond)
	var count int64
	if e = db.Model(&model.ClientBuildTask{}).Where("id = ?", rolled.Id).Count(&count).Error; e != nil || count != 0 {
		t.Fatal("rollback left a task")
	}
	// Real transaction emits only after commit to both independent sessions.
	pending := newTask()
	tx = db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	if e = tx.Create(pending).Error; e != nil {
		tx.Rollback()
		t.Fatal(e)
	}
	quietBoth(150 * time.Millisecond)
	if e = tx.Commit().Error; e != nil {
		t.Fatal(e)
	}
	wait(l1)
	wait(l2)
	if snapshot(pending.Id) != "pending" {
		t.Fatal("committed task absent")
	}
	// Both independent database sessions make the same legitimate conditional claim.
	// It is only a synthetic claim, not a real build or artifact publication.
	c1, e := pgx.Connect(ctx, dsn)
	if e != nil {
		t.Fatal("fixture writer connection failed")
	}
	defer c1.Close(context.Background())
	c2, e := pgx.Connect(ctx, dsn)
	if e != nil {
		t.Fatal("fixture writer connection failed")
	}
	defer c2.Close(context.Background())
	var wg sync.WaitGroup
	wg.Add(2)
	results := make(chan int64, 2)
	errs := make(chan error, 2)
	for _, c := range []*pgx.Conn{c1, c2} {
		go func(c *pgx.Conn) {
			defer wg.Done()
			tag, e := c.Exec(ctx, "UPDATE client_build_tasks SET status='building',started_at=$1 WHERE id=$2 AND status='pending'", time.Now().Unix(), pending.Id)
			if e != nil {
				errs <- e
				return
			}
			results <- tag.RowsAffected()
		}(c)
	}
	wg.Wait()
	close(results)
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}
	var claims int64
	for n := range results {
		claims += n
	}
	if claims != 1 || snapshot(pending.Id) != "building" {
		t.Fatalf("expected one normal claim, got %d", claims)
	}
	quietBoth(150 * time.Millisecond)
	must("UPDATE client_build_tasks SET updated_at=now() WHERE id=?", pending.Id)
	quietBoth(150 * time.Millisecond)
	// Existing stale recovery and retry remain unchanged and are exercised directly.
	must("UPDATE client_build_tasks SET updated_at=? WHERE id=?", time.Now().Add(-11*time.Minute), pending.Id)
	if e = RecoverInterruptedClientBuilds(time.Now().Unix()); e != nil {
		t.Fatal(e)
	}
	if snapshot(pending.Id) != "failed" {
		t.Fatal("stale claim not marked failed")
	}
	quietBoth(150 * time.Millisecond)
	if e = RetryClientBuild(pending.Id); e != nil {
		t.Fatal(e)
	}
	wait(l1)
	wait(l2)
	if snapshot(pending.Id) != "pending" {
		t.Fatal("explicit manual retry absent")
	}
	// A listener misses a commit during disconnect; re-subscribe then snapshot.
	if e = l2.Close(ctx); e != nil {
		t.Fatal(e)
	}
	l2 = nil
	missed, e := QueueClientBuild(profile.Id, 1)
	if e != nil {
		t.Fatal(e)
	}
	wait(l1)
	l2 = listen()
	if snapshot(missed.Id) != "pending" {
		t.Fatal("reconnect snapshot missed task")
	}
	quietBoth(150 * time.Millisecond)
	// Coalesced notification is only a wake; all three committed rows are found.
	var burst []uint
	if e = db.Transaction(func(tx *gorm.DB) error {
		for i := 0; i < 3; i++ {
			j := newTask()
			if e := tx.Create(j).Error; e != nil {
				return e
			}
			burst = append(burst, j.Id)
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	wait(l1)
	wait(l2)
	quietBoth(150 * time.Millisecond)
	for _, id := range burst {
		if snapshot(id) != "pending" {
			t.Fatal("coalesced notification omitted durable row")
		}
	}
	// Bring the synthetic queue to a terminal state without any fake ready artifacts.
	must("UPDATE client_build_tasks SET status='failed' WHERE status IN ('pending','building')")
	quietBoth(150 * time.Millisecond)
	t.Setenv("RUSTDESK_API_SHARED_EVENT_WORKERS", "0")
	t.Setenv("RUSTDESK_API_MULTI_INSTANCE_CACHE", "1")
	readCalls := func() int64 {
		t.Helper()
		var n int64
		if e := db.Raw("SELECT COALESCE(sum(calls),0) FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND query ILIKE '%client_build_tasks%' AND query NOT ILIKE '%pg_stat_statements%' AND query ILIKE 'SELECT%'").Scan(&n).Error; e != nil {
			t.Fatal(e)
		}
		return n
	}
	must("SELECT pg_stat_statements_reset()")
	if delay, scheduled, e := nextClientBuildDelay(); e != nil || !scheduled || delay != sharedDatabaseRefresh {
		t.Fatalf("existing shared idle deadline: %v %v %v", delay, scheduled, e)
	}
	if n := readCalls(); n != 2 {
		t.Fatalf("existing deadline probe expected 2 SELECT, got %d", n)
	}
	must("SELECT pg_stat_statements_reset()")
	var idleWG sync.WaitGroup
	idleWG.Add(2)
	idleErr := make(chan error, 2)
	for _, c := range []*pgx.Conn{l1, l2} {
		go func(c *pgx.Conn) {
			defer idleWG.Done()
			if e := quiet(c, 5600*time.Millisecond); e != nil {
				idleErr <- e
			}
		}(c)
	}
	idleWG.Wait()
	close(idleErr)
	for e := range idleErr {
		t.Fatal(e)
	}
	if n := readCalls(); n != 0 {
		t.Fatalf("idle fixture listener unexpectedly issued task SELECT: %d", n)
	}
	t.Log("actual PostgreSQL: pre-LISTEN/commit/rollback/reconnect snapshots, one concurrent claim, heartbeat/failed quiet, explicit retry and three coalesced rows preserved")
	t.Log("PGSTAT 5.6s actual dual listener idle task SELECT=0; existing shared scheduler deadline probe=2 SELECT, 5s")
}
