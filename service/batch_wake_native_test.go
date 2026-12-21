package service

// Test-only comparison of the existing PushDelivery batch INSERT and a
// transaction-scoped coalesced wake. Never invoke a delivery/provider worker.
import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

const batchFixtureDB = "rustdesk_gate_batch_wake"
const batchTopic = "rd_fixture_batch_delivery"

func batchMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func batchRows(seed, n int, due int64) []model.PushDelivery {
	rows := make([]model.PushDelivery, n)
	for i := range rows {
		rows[i] = model.PushDelivery{UserId: uint(i%20 + 1), ChannelId: uint(i + 1), EventType: "fixture", EventKey: fmt.Sprintf("fixture-%d-%d", seed, i), Title: "Synthetic", Body: "Ordinary synthetic delivery", Status: "pending", NextAttemptAt: due}
	}
	return rows
}

// Baseline is precisely the current batch enqueue; candidate retains its
// conflict handling and writes only one transaction-scoped wake if rows inserted.
func batchInsert(db *gorm.DB, rows []model.PushDelivery, notify bool) (int64, error) {
	if !notify {
		r := db.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&rows, 100)
		return r.RowsAffected, r.Error
	}
	var affected int64
	err := db.Transaction(func(tx *gorm.DB) error {
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&rows, 100)
		if result.Error != nil {
			return result.Error
		}
		affected = result.RowsAffected
		if affected > 0 {
			return tx.Exec("SELECT pg_notify(?, '')", batchTopic).Error
		}
		return nil
	})
	return affected, err
}
func batchListener(t *testing.T, dsn string) *pgx.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, e := pgx.Connect(ctx, dsn)
	batchMust(t, e)
	_, e = c.Exec(ctx, "LISTEN "+batchTopic)
	batchMust(t, e)
	return c
}
func batchReadCalls(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var n int64
	batchMust(t, db.Raw("SELECT COALESCE(sum(calls),0)::bigint FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND query ILIKE 'SELECT%FROM%push_deliveries%' AND query NOT ILIKE '%pg_stat_statements%'").Scan(&n).Error)
	return n
}
func batchCount(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var n int64
	batchMust(t, db.Model(&model.PushDelivery{}).Count(&n).Error)
	return n
}
func batchWatch(c *pgx.Conn, ctx context.Context, wake chan<- struct{}, done chan<- error) {
	for {
		n, e := c.WaitForNotification(ctx)
		if e != nil {
			done <- e
			return
		}
		if n.Channel == batchTopic && n.Payload == "" {
			select {
			case wake <- struct{}{}:
			default:
			}
		}
	}
}
func batchHalt(t *testing.T, c *pgx.Conn, cancel context.CancelFunc, done <-chan error) {
	t.Helper()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("listener did not stop")
	}
	_ = c.Close(context.Background())
}
func batchWait(t *testing.T, wake <-chan struct{}) {
	t.Helper()
	select {
	case <-wake:
	case <-time.After(5 * time.Second):
		t.Fatal("committed notification missing")
	}
}
func batchNoWake(t *testing.T, wake <-chan struct{}, d time.Duration) {
	t.Helper()
	select {
	case <-wake:
		t.Fatal("unexpected wake")
	case <-time.After(d):
	}
}
func batchReset(t *testing.T, db *gorm.DB) {
	t.Helper()
	batchMust(t, db.Exec("TRUNCATE TABLE public.push_deliveries RESTART IDENTITY").Error)
}

type batchStats struct {
	Calls    int64   `gorm:"column:calls"`
	ExecMS   float64 `gorm:"column:exec_ms"`
	WALBytes float64 `gorm:"column:wal_bytes"`
}

func batchReadStats(t *testing.T, db *gorm.DB) batchStats {
	t.Helper()
	var s batchStats
	batchMust(t, db.Raw("SELECT COALESCE(sum(calls),0)::bigint AS calls,COALESCE(sum(total_exec_time),0)::float8 AS exec_ms,COALESCE(sum(wal_bytes),0)::float8 AS wal_bytes FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database())").Scan(&s).Error)
	return s
}
func batchLSN(t *testing.T, db *gorm.DB) string {
	t.Helper()
	var s string
	batchMust(t, db.Raw("SELECT pg_current_wal_insert_lsn()::text").Scan(&s).Error)
	return s
}
func batchWAL(t *testing.T, db *gorm.DB, start, end string) float64 {
	t.Helper()
	var n float64
	batchMust(t, db.Raw("SELECT pg_wal_lsn_diff(?::pg_lsn,?::pg_lsn)::float8", end, start).Scan(&n).Error)
	return n
}
func batchP95(samples []float64) float64 {
	sort.Float64s(samples)
	return samples[(len(samples)*95+99)/100-1]
}

type batchArm struct {
	Samples  map[int][]float64
	Stats    batchStats
	TotalWAL float64
	Count    int64
}

func batchMeasure(t *testing.T, db *gorm.DB, notify bool) batchArm {
	t.Helper()
	batchReset(t, db)
	// identical warm-up, then reset the isolated fixture's statistics.
	for i := 0; i < 12; i++ {
		_, e := batchInsert(db, batchRows(100000+i, 10, time.Now().Unix()), notify)
		batchMust(t, e)
	}
	batchReset(t, db)
	batchMust(t, db.Exec("SELECT pg_stat_statements_reset()").Error)
	start := batchLSN(t, db)
	arm := batchArm{Samples: map[int][]float64{1: {}, 10: {}, 100: {}}}
	// Exactly 100 samples/class. Each tenth of each class is an exact duplicate
	// replay of the preceding transaction, using the model's existing unique key.
	for i := 0; i < 300; i++ {
		size := []int{1, 10, 100}[i%3]
		seed := i + 1
		duplicate := i/3%10 == 9
		if duplicate {
			seed -= 3
		}
		rows := batchRows(seed, size, 1710000000)
		before := time.Now()
		affected, e := batchInsert(db, rows, notify)
		elapsed := float64(time.Since(before)) / float64(time.Microsecond)
		batchMust(t, e)
		expected := int64(size)
		if duplicate {
			expected = 0
		}
		if affected != expected {
			t.Fatalf("duplicate contract affected=%d expected=%d", affected, expected)
		}
		arm.Count += affected
		arm.Samples[size] = append(arm.Samples[size], elapsed)
	}
	end := batchLSN(t, db)
	arm.Stats = batchReadStats(t, db)
	if arm.Stats.Calls < 300 || arm.Stats.ExecMS <= 0 || arm.Stats.WALBytes <= 0 {
		t.Fatal("PGSTAT data missing")
	}
	arm.TotalWAL = batchWAL(t, db, start, end)
	if batchCount(t, db) != arm.Count || arm.Count != 9990 {
		t.Fatalf("unexpected synthetic count=%d", arm.Count)
	}
	return arm
}
func TestNativeBatchCommitWakeComparison(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Skip("official isolated native fixture only")
	}
	dsn := os.Getenv("RUSTDESK_TEST_BATCH_WAKE_DSN")
	u, e := url.Parse(dsn)
	batchMust(t, e)
	if u.Scheme != "postgresql" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Path != "/"+batchFixtureDB || u.User == nil || u.User.Username() != "rustdesk" || u.RawQuery != "sslmode=disable" {
		t.Fatal("refusing nonfixture database")
	}
	if _, e = strconv.Atoi(u.Port()); e != nil {
		t.Fatal("invalid fixture port")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	batchMust(t, e)
	sqlDB, e := db.DB()
	batchMust(t, e)
	defer sqlDB.Close()
	var name, role, ext string
	var version, existing int
	batchMust(t, db.Raw("SELECT current_database(),current_user,current_setting('server_version_num')::integer,(SELECT extversion FROM pg_extension WHERE extname='timescaledb'),(SELECT count(*) FROM information_schema.tables WHERE table_schema='public' AND table_name='push_deliveries')").Row().Scan(&name, &role, &version, &ext, &existing))
	if name != batchFixtureDB || role != "rustdesk" || version < 180000 || version >= 190000 || ext != "2.29.1" || existing != 0 {
		t.Fatal("fresh pinned PG18 Timescale fixture required")
	}
	batchMust(t, db.AutoMigrate(&model.PushDelivery{}))
	old := DB
	DB = db
	defer func() { DB = old }()
	// Same real delivery deadline calculation. Subscribe before the snapshot,
	// then wait on the real local scheduler primitive with no database scan.
	listener := batchListener(t, dsn)
	ctx, cancel := context.WithCancel(context.Background())
	wake := make(chan struct{}, 1)
	done := make(chan error, 1)
	go batchWatch(listener, ctx, wake, done)
	delay, scheduled, e := scheduledDeliveryDelay(&model.PushDelivery{}, 5, 30)
	batchMust(t, e)
	if scheduled || delay != 0 {
		t.Fatal("fresh queue not empty")
	}
	before := batchReadCalls(t, db)
	if before < 2 {
		t.Fatal("specified read counter did not capture real deadline reads")
	}
	sleeping := make(chan bool, 1)
	go func() { sleeping <- waitForWorkContext(ctx, wake, delay, scheduled) }()
	select {
	case <-sleeping:
		t.Fatal("idle worker woke early")
	case <-time.After(5500 * time.Millisecond):
	}
	after := batchReadCalls(t, db)
	if before != after {
		t.Fatalf("idle specified reads %d -> %d", before, after)
	}
	batchHalt(t, listener, cancel, done)
	if <-sleeping {
		t.Fatal("canceled worker did not stop")
	}
	t.Log("BATCH_WAKE_IDLE_PASS 5.5s empty specified reads unchanged")
	// Real persisted future lease deadline, then an earlier transaction that
	// blocks before commit. Wake must be absent while uncommitted, visible after.
	future := batchRows(999, 1, time.Now().Unix()+120)
	future[0].Status = "sending"
	future[0].LockedAt = time.Now().Unix()
	_, e = batchInsert(db, future, false)
	batchMust(t, e)
	listener = batchListener(t, dsn)
	ctx, cancel = context.WithCancel(context.Background())
	wake = make(chan struct{}, 1)
	done = make(chan error, 1)
	go batchWatch(listener, ctx, wake, done)
	delay, scheduled, e = scheduledDeliveryDelay(&model.PushDelivery{}, 5, 30)
	batchMust(t, e)
	if !scheduled || delay < 25*time.Second || delay > 32*time.Second {
		t.Fatalf("unexpected lease deadline %v", delay)
	}
	before = batchReadCalls(t, db)
	sleeping = make(chan bool, 1)
	go func() { sleeping <- waitForWorkContext(ctx, wake, delay, scheduled) }()
	select {
	case <-sleeping:
		t.Fatal("future lease woke before deadline")
	case <-time.After(5500 * time.Millisecond):
	}
	if batchReadCalls(t, db) != before {
		t.Fatal("future lease introduced periodic reads")
	}
	t.Log("BATCH_WAKE_FUTURE_IDLE_PASS 5.5s future lease specified reads unchanged")
	writer, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	batchMust(t, e)
	writerDB, e := writer.DB()
	batchMust(t, e)
	writerDB.SetMaxOpenConns(1)
	ready := make(chan error, 1)
	release := make(chan struct{})
	committed := make(chan error, 1)
	go func() {
		e := writer.Transaction(func(tx *gorm.DB) error {
			rows := batchRows(1000, 100, time.Now().Unix())
			r := tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&rows, 100)
			if r.Error != nil {
				ready <- r.Error
				return r.Error
			}
			if r.RowsAffected != 100 {
				e := errors.New("late batch affected wrong count")
				ready <- e
				return e
			}
			e := tx.Exec("SELECT pg_notify(?, '')", batchTopic).Error
			ready <- e
			if e != nil {
				return e
			}
			<-release
			return nil
		})
		committed <- e
	}()
	batchMust(t, <-ready)
	select {
	case <-sleeping:
		close(release)
		t.Fatal("worker woke before transaction committed")
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	batchMust(t, <-committed)
	batchMust(t, writerDB.Close()) // no process-local publisher after commit
	select {
	case woke := <-sleeping:
		if !woke {
			t.Fatal("worker canceled rather than notified")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("committed wake did not interrupt future deadline")
	}
	delay, scheduled, e = scheduledDeliveryDelay(&model.PushDelivery{}, 5, 30)
	batchMust(t, e)
	if !scheduled || delay != 0 || batchCount(t, db) != 101 {
		t.Fatal("late commit not visible")
	}
	// Duplicate is a no-op, and rollback of a real insert plus notify sends no wake.
	affected, e := batchInsert(db, batchRows(1000, 100, time.Now().Unix()), true)
	batchMust(t, e)
	if affected != 0 {
		t.Fatal("duplicate inserted rows")
	}
	batchNoWake(t, wake, 200*time.Millisecond)
	sentinel := errors.New("synthetic rollback")
	e = db.Transaction(func(tx *gorm.DB) error {
		rows := batchRows(1001, 1, time.Now().Unix())
		r := tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&rows, 100)
		if r.Error != nil {
			return r.Error
		}
		if e := tx.Exec("SELECT pg_notify(?, '')", batchTopic).Error; e != nil {
			return e
		}
		return sentinel
	})
	if !errors.Is(e, sentinel) {
		t.Fatal("rollback did not occur")
	}
	if batchCount(t, db) != 101 {
		t.Fatal("rollback row retained")
	}
	batchNoWake(t, wake, 200*time.Millisecond)
	batchHalt(t, listener, cancel, done)
	// Commit while disconnected. No local publish is used. Re-arm first, then
	// authoritative deadline reconciliation must include the committed task.
	affected, e = batchInsert(db, batchRows(1002, 10, time.Now().Unix()), true)
	batchMust(t, e)
	if affected != 10 {
		t.Fatal("disconnected commit count")
	}
	listener = batchListener(t, dsn)
	ctx, cancel = context.WithCancel(context.Background())
	wake = make(chan struct{}, 1)
	done = make(chan error, 1)
	go batchWatch(listener, ctx, wake, done)
	delay, scheduled, e = scheduledDeliveryDelay(&model.PushDelivery{}, 5, 30)
	batchMust(t, e)
	if !scheduled || delay != 0 || batchCount(t, db) != 111 {
		t.Fatal("reconnect missed durable work")
	}
	t.Log("BATCH_WAKE_COMMIT_PASS late commit, future lease, duplicate/rollback no wake, reconnect snapshot")
	// Keep a real listener draining committed notifications in each arm.
	// No actual delivery worker or remote provider is invoked.
	// ABBA and BAAB: 90/90/90 unique transactions and duplicates per arm, same model.
	order := []bool{false, true, true, false, true, false, false, true}
	pooled := map[bool]map[int][]float64{false: {1: {}, 10: {}, 100: {}}, true: {1: {}, 10: {}, 100: {}}}
	totals := map[bool]batchStats{}
	wals := map[bool]float64{}
	for i, notify := range order {
		arm := batchMeasure(t, db, notify)
		for _, n := range []int{1, 10, 100} {
			pooled[notify][n] = append(pooled[notify][n], arm.Samples[n]...)
		}
		t0 := totals[notify]
		t0.Calls += arm.Stats.Calls
		t0.ExecMS += arm.Stats.ExecMS
		t0.WALBytes += arm.Stats.WALBytes
		totals[notify] = t0
		wals[notify] += arm.TotalWAL
		t.Logf("BATCH_WAKE_ARM %d notify=%t rows=%d p95_us=%.3f/%.3f/%.3f pg_calls=%d exec_ms=%.3f pg_wal=%.0f total_wal=%.0f", i+1, notify, arm.Count, batchP95(arm.Samples[1]), batchP95(arm.Samples[10]), batchP95(arm.Samples[100]), arm.Stats.Calls, arm.Stats.ExecMS, arm.Stats.WALBytes, arm.TotalWAL)
	}
	batchHalt(t, listener, cancel, done)
	for _, n := range []int{1, 10, 100} {
		a, b := batchP95(pooled[false][n]), batchP95(pooled[true][n])
		t.Logf("BATCH_WAKE_P95 n=%d baseline=%.3f candidate=%.3f delta_pct=%.3f", n, a, b, (b/a-1)*100)
		if b > a {
			t.Errorf("strict p95 regression at size=%d", n)
		}
	}
	a, b := totals[false], totals[true]
	t.Logf("BATCH_WAKE_TOTAL baseline_calls=%d candidate_calls=%d baseline_exec_ms=%.3f candidate_exec_ms=%.3f baseline_pg_wal=%.0f candidate_pg_wal=%.0f baseline_total_wal=%.0f candidate_total_wal=%.0f", a.Calls, b.Calls, a.ExecMS, b.ExecMS, a.WALBytes, b.WALBytes, wals[false], wals[true])
	if b.ExecMS > a.ExecMS || b.WALBytes > a.WALBytes || wals[true] > wals[false] {
		t.Error("strict cumulative PGSTAT/WAL cost regression")
	}
}
