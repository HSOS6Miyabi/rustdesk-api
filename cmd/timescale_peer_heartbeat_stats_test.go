package main

// Native normal-flow heartbeat/write-amplification fixture. No listener,
// real accounts, production DSN, actual device credentials or query text.
import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/lejianwen/rustdesk-api/v2/global"
	routeapi "github.com/lejianwen/rustdesk-api/v2/http/controller/api"
	requestapi "github.com/lejianwen/rustdesk-api/v2/http/request/api"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type hbNativeCounts struct {
	selectCalls, selectRows, updateCalls, updateRows int64
}

type hbNativeGate struct {
	ready    chan struct{}
	arrived  atomic.Int32
	timedOut atomic.Bool
}

type hbNativeCounter struct {
	active                                           atomic.Bool
	selectCalls, selectRows, updateCalls, updateRows atomic.Int64
	gate                                             atomic.Pointer[hbNativeGate]
}

func hbNativeMust(t *testing.T, what string, err error) {
	t.Helper()
	// Never print connection strings, query text or credentials on failure.
	if err != nil {
		t.Fatalf("%s failed (%T)", what, err)
	}
}

func (c *hbNativeCounter) install(t *testing.T, db *gorm.DB) {
	t.Helper()
	hbNativeMust(t, "register select counter", db.Callback().Query().After("gorm:query").
		Register("fixture:peer_heartbeat_select", func(tx *gorm.DB) {
			if !c.active.Load() || tx.Statement == nil || tx.Statement.Table != "peers" {
				return
			}
			c.selectCalls.Add(1)
			c.selectRows.Add(tx.RowsAffected)
			if gate := c.gate.Load(); gate != nil {
				// Only the two ordinary initial SELECTs in the overlap lane
				// are synchronized, after results have already been read.
				// Timeout keeps a regression from deadlocking the fixture.
				arrived := gate.arrived.Add(1)
				if arrived == 2 {
					close(gate.ready)
				}
				if arrived <= 2 {
					timer := time.NewTimer(5 * time.Second)
					defer timer.Stop()
					select {
					case <-gate.ready:
					case <-timer.C:
						gate.timedOut.Store(true)
					}
				}
			}
		}))
	hbNativeMust(t, "register update counter", db.Callback().Update().After("gorm:update").
		Register("fixture:peer_heartbeat_update", func(tx *gorm.DB) {
			if !c.active.Load() || tx.Statement == nil || tx.Statement.Table != "peers" {
				return
			}
			c.updateCalls.Add(1)
			c.updateRows.Add(tx.RowsAffected)
		}))
}

func (c *hbNativeCounter) reset() {
	c.selectCalls.Store(0)
	c.selectRows.Store(0)
	c.updateCalls.Store(0)
	c.updateRows.Store(0)
}
func (c *hbNativeCounter) counts() hbNativeCounts {
	return hbNativeCounts{c.selectCalls.Load(), c.selectRows.Load(), c.updateCalls.Load(), c.updateRows.Load()}
}

type hbNativeStat struct {
	calls, rows, hits, reads, wal, walRecords int64
	execMS                                    float64
}

func hbNativePGStats(t *testing.T, db *gorm.DB, verb string) (s hbNativeStat) {
	t.Helper()
	// Scope to the disposable DB and peers SELECT/UPDATE aggregates.
	// The query string is used solely as an internal filter; it is
	// never selected, stored or printed. No global statistics reset.
	hbNativeMust(t, "read fixture PGSTAT aggregate", db.Raw(
		"SELECT COALESCE(sum(calls),0)::bigint,COALESCE(sum(rows),0)::bigint,COALESCE(sum(shared_blks_hit),0)::bigint,COALESCE(sum(shared_blks_read),0)::bigint,COALESCE(sum(wal_bytes),0)::bigint,COALESCE(sum(wal_records),0)::bigint,COALESCE(sum(total_exec_time),0) FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND query LIKE ? AND lower(ltrim(query)) LIKE ? AND query NOT LIKE '%pg_stat_statements%'",
		"%\"peers\"%", verb+"%",
	).Row().Scan(&s.calls, &s.rows, &s.hits, &s.reads, &s.wal, &s.walRecords, &s.execMS))
	return
}
func hbNativeDelta(a, b hbNativeStat) hbNativeStat {
	return hbNativeStat{b.calls - a.calls, b.rows - a.rows, b.hits - a.hits, b.reads - a.reads, b.wal - a.wal, b.walRecords - a.walRecords, b.execMS - a.execMS}
}

func hbNativeMeasure(t *testing.T, db *gorm.DB, c *hbNativeCounter, label string, want hbNativeCounts, action func() error) {
	t.Helper()
	rs0 := hbNativePGStats(t, db, "select")
	us0 := hbNativePGStats(t, db, "update")
	c.reset()
	c.active.Store(true)
	start := time.Now()
	err := action()
	elapsed := time.Since(start)
	c.active.Store(false)
	hbNativeMust(t, label, err)
	got := c.counts()
	if got != want {
		t.Fatalf("%s GORM calls/rows got %+v want %+v", label, got, want)
	}
	r := hbNativeDelta(rs0, hbNativePGStats(t, db, "select"))
	u := hbNativeDelta(us0, hbNativePGStats(t, db, "update"))
	if r.calls != want.selectCalls || r.rows != want.selectRows || u.calls != want.updateCalls || u.rows != want.updateRows {
		t.Fatalf("%s PGSTAT calls/rows differ: select %d/%d update %d/%d want select %d/%d update %d/%d",
			label, r.calls, r.rows, u.calls, u.rows, want.selectCalls, want.selectRows, want.updateCalls, want.updateRows)
	}
	if want.updateRows > 0 && u.wal <= 0 {
		t.Fatalf("%s updated logged fixture rows but no UPDATE WAL observed", label)
	}
	// SELECT FOR UPDATE can generate WAL even when no UPDATE statement
	// is issued. Keep its WAL distinct; do not promise zero total WAL.
	t.Logf("%s wall_ms=%.3f select calls=%d rows=%d exec_ms=%.3f hits=%d reads=%d WAL_bytes=%d WAL_records=%d; update calls=%d rows=%d exec_ms=%.3f hits=%d reads=%d WAL_bytes=%d WAL_records=%d",
		label, float64(elapsed.Nanoseconds())/1e6, r.calls, r.rows, r.execMS, r.hits, r.reads, r.wal, r.walRecords, u.calls, u.rows, u.execMS, u.hits, u.reads, u.wal, u.walRecords)
}

func hbNativeSend(router http.Handler, path string, form interface{}) error {
	body, err := json.Marshal(form)
	if err != nil {
		return fmt.Errorf("fixture encode failed")
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "192.0.2.42:12345" // documentation-only synthetic client
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		return fmt.Errorf("fixture HTTP status %d", w.Code)
	}
	if path == "/api/heartbeat" {
		var result map[string]json.RawMessage
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result == nil || len(result) != 0 {
			return fmt.Errorf("idle unconfigured heartbeat response changed")
		}
	} else if path == "/api/sysinfo" && w.Body.String() != "SYSINFO_UPDATED" {
		return fmt.Errorf("ordinary inventory response changed")
	}
	return nil
}

func hbNativeHeartbeat(router http.Handler, p model.Peer) error {
	return hbNativeSend(router, "/api/heartbeat", requestapi.PeerInfoInHeartbeat{Id: p.Id, Uuid: p.Uuid, Ver: 10501, Conns: []int32{}})
}

func hbNativeInventory(p model.Peer) requestapi.PeerForm {
	return requestapi.PeerForm{Id: p.Id, Uuid: p.Uuid, Cpu: p.Cpu, Hostname: p.Hostname, Memory: p.Memory, Os: p.Os, Username: p.Username, Version: p.Version}
}

func hbNativeSeed(t *testing.T, db *gorm.DB, label string, owner uint, last int64) model.Peer {
	t.Helper()
	p := model.Peer{
		Id:     "normal-peer-" + label,
		Uuid:   base64.StdEncoding.EncodeToString([]byte("synthetic-peer-" + label)),
		UserId: owner, Cpu: "fixture-cpu", Hostname: "fixture-host", Memory: "4GiB",
		Os: "fixture-os", Username: "fixture-user", Version: "fixture-v1",
		LastOnlineTime: last, LastOnlineIp: "192.0.2.1",
	}
	hbNativeMust(t, "create synthetic peer", db.Create(&p).Error)
	return p
}

func hbNativeReload(t *testing.T, db *gorm.DB, p model.Peer) model.Peer {
	t.Helper()
	var got model.Peer
	hbNativeMust(t, "read fixture row after measurement", db.Where("row_id = ?", p.RowId).Take(&got).Error)
	if got.RowId != p.RowId || got.Id != p.Id || got.Uuid != p.Uuid || got.UserId != p.UserId ||
		got.Cpu != p.Cpu || got.Hostname != p.Hostname || got.Memory != p.Memory || got.Os != p.Os ||
		got.Username != p.Username || got.Alias != p.Alias || got.Note != p.Note || got.GroupId != p.GroupId {
		t.Fatal("fixture peer identity, ownership or unrelated inventory changed")
	}
	return got
}

func TestRuntimeTimescaleHeartbeatPeerCallsRowsAndWAL(t *testing.T) {
	// The existing helper rejects anything but the exact named disposable
	// database on a numeric loopback address before any connection/write.
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_TIMESCALE_HEARTBEAT_DSN", "rustdesk_gate_heartbeat_peer")
	requireDisposablePublicTables(t, cfg, 0)
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	db, err := openRuntimeDatabase(cfg, logger)
	hbNativeMust(t, "open native fixture", err)
	conn, err := db.DB()
	hbNativeMust(t, "fixture database handle", err)
	defer conn.Close()
	var name string
	var version, extensions int
	var absent bool
	hbNativeMust(t, "verify native fixture before DDL", db.Raw(
		"SELECT current_database(),current_setting('server_version_num')::integer,(SELECT count(*) FROM pg_extension WHERE extname IN ('timescaledb','pg_stat_statements')), to_regclass('public.peers') IS NULL AND to_regclass('public.users') IS NULL",
	).Row().Scan(&name, &version, &extensions, &absent))
	if name != "rustdesk_gate_heartbeat_peer" || version < 180000 || version >= 190000 || extensions != 2 || !absent {
		t.Fatal("require the exact fresh PG18 TimescaleDB fixture with PGSTAT")
	}
	_ = hbNativePGStats(t, db, "select") // require pg_stat_statements preload before writing

	// Normal unconfigured individual device heartbeat: empty policy targets,
	// sessions and subscriptions. No worker start and no external services.
	hbNativeMust(t, "migrate only fixture models", db.AutoMigrate(
		&model.User{}, &model.Peer{},
		&model.DevicePolicy{}, &model.DevicePolicyAssignment{}, &model.DevicePolicyUserAssignment{}, &model.DevicePolicyGroupAssignment{},
		&model.DeviceActiveConnection{}, &model.DeviceDisconnectRequest{}, &model.PushChannel{},
	))
	user := model.User{Username: "fixture-peer-owner", Status: model.COMMON_STATUS_ENABLE}
	hbNativeMust(t, "create fixture owner", db.Create(&user).Error)
	t.Setenv("RUSTDESK_API_SHARED_EVENT_WORKERS", "false")
	t.Setenv("RUSTDESK_API_MULTI_INSTANCE_CACHE", "false")
	if config.RuntimeBool("runtime.shared-event-workers") || config.RuntimeBool("runtime.multi-instance-cache") {
		t.Fatal("normal-flow fixture requires shared workers disabled")
	}
	oldDB, oldSvc, oldLogger, oldCfg, oldJWT, oldLock := service.DB, service.AllService, service.Logger, service.Config, service.Jwt, service.Lock
	oldGlobal, oldMode := global.Config, gin.Mode()
	defer func() {
		service.DB, service.AllService, service.Logger, service.Config, service.Jwt, service.Lock = oldDB, oldSvc, oldLogger, oldCfg, oldJWT, oldLock
		global.Config = oldGlobal
		gin.SetMode(oldMode)
	}()
	service.New(&cfg, db, logger, nil, nil)
	service.AllService.PeerService = &service.PeerService{}
	global.Config = cfg
	gin.SetMode(gin.TestMode)
	router := gin.New()
	hbNativeMust(t, "fixture trusted proxy configuration", router.SetTrustedProxies(nil))
	router.POST("/api/heartbeat", (&routeapi.Index{}).Heartbeat)
	router.POST("/api/sysinfo", (&routeapi.Peer{}).SysInfo)

	counter := &hbNativeCounter{}
	counter.install(t, db)
	defer func() {
		counter.active.Store(false)
		counter.gate.Store(nil)
		_ = db.Callback().Query().Remove("fixture:peer_heartbeat_select")
		_ = db.Callback().Update().Remove("fixture:peer_heartbeat_update")
	}()

	// Fresh lane uses normal current-time registrations, not future times.
	// No artificial wait or change to the production 30-second limiter.
	const n = 12
	freshAt := time.Now().Unix()
	fresh := make([]model.Peer, 0, n)
	for i := 0; i < n; i++ {
		fresh = append(fresh, hbNativeSeed(t, db, fmt.Sprintf("fresh-%02d", i), user.Id, freshAt))
	}
	if time.Now().Unix()-freshAt >= 20 {
		t.Fatal("fresh fixture setup exceeded the intended window")
	}
	hbNativeMeasure(t, db, counter, "fresh-heartbeats", hbNativeCounts{n, n, 0, 0}, func() error {
		for _, p := range fresh {
			if err := hbNativeHeartbeat(router, p); err != nil {
				return err
			}
		}
		return nil
	})
	if time.Now().Unix()-freshAt >= 30 {
		t.Fatal("fresh fixture measurement exceeded heartbeat gate")
	}
	for _, p := range fresh {
		got := hbNativeReload(t, db, p)
		if got.LastOnlineTime != p.LastOnlineTime || got.LastOnlineIp != p.LastOnlineIp || got.Version != p.Version {
			t.Fatal("fresh heartbeat changed persisted fixture row")
		}
	}

	due := make([]model.Peer, 0, n)
	for i := 0; i < n; i++ {
		due = append(due, hbNativeSeed(t, db, fmt.Sprintf("due-%02d", i), user.Id, time.Now().Unix()-60))
	}
	lo := time.Now().Unix()
	hbNativeMeasure(t, db, counter, "due-heartbeats", hbNativeCounts{n, n, n, n}, func() error {
		for _, p := range due {
			if err := hbNativeHeartbeat(router, p); err != nil {
				return err
			}
		}
		return nil
	})
	hi := time.Now().Unix()
	for _, p := range due {
		got := hbNativeReload(t, db, p)
		if got.LastOnlineTime < lo || got.LastOnlineTime > hi || got.LastOnlineIp != "192.0.2.42" || got.Version != p.Version {
			t.Fatal("due heartbeat did not persist expected current fixture observation")
		}
	}

	// Two matching, ordinary reports from the same synthetic device, with
	// both initial reads observed before either update. The conditional
	// UPDATE must affect exactly one row, not merely report one call.
	p := hbNativeSeed(t, db, "overlap", user.Id, time.Now().Unix()-60)
	gate := &hbNativeGate{ready: make(chan struct{})}
	counter.gate.Store(gate)
	lo = time.Now().Unix()
	hbNativeMeasure(t, db, counter, "overlap-heartbeats", hbNativeCounts{2, 2, 2, 1}, func() error {
		var result [2]error
		var wg sync.WaitGroup
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func(i int) { defer wg.Done(); result[i] = hbNativeHeartbeat(router, p) }(i)
		}
		wg.Wait()
		if gate.timedOut.Load() || gate.arrived.Load() != 2 {
			return fmt.Errorf("fixture read gate did not observe two reads")
		}
		for _, err := range result {
			if err != nil {
				return err
			}
		}
		return nil
	})
	counter.gate.Store(nil)
	hi = time.Now().Unix()
	if hi-lo >= 30 {
		t.Fatal("overlap exceeded the intended single observation window")
	}
	got := hbNativeReload(t, db, p)
	if got.LastOnlineTime < lo || got.LastOnlineTime > hi || got.LastOnlineIp != "192.0.2.42" || got.Version != p.Version {
		t.Fatal("overlap fixture liveness state changed unexpectedly")
	}

	// Inventory checks use the same existing registered owner and profile.
	// An unchanged report, including an omitted optional field, must not
	// issue an UPDATE. One actual version change must issue exactly one.
	inv := hbNativeSeed(t, db, "inventory", user.Id, time.Now().Unix()-5)
	same := hbNativeInventory(inv)
	hbNativeMeasure(t, db, counter, "unchanged-sysinfo", hbNativeCounts{1, 1, 0, 0}, func() error {
		return hbNativeSend(router, "/api/sysinfo", same)
	})
	partial := same
	partial.Hostname = ""
	hbNativeMeasure(t, db, counter, "omitted-field-sysinfo", hbNativeCounts{1, 1, 0, 0}, func() error {
		return hbNativeSend(router, "/api/sysinfo", partial)
	})
	got = hbNativeReload(t, db, inv)
	if got.Version != inv.Version || got.LastOnlineTime != inv.LastOnlineTime || got.LastOnlineIp != inv.LastOnlineIp {
		t.Fatal("unchanged inventory changed fixture state")
	}
	changed := same
	changed.Version = "fixture-v2"
	hbNativeMeasure(t, db, counter, "changed-sysinfo", hbNativeCounts{1, 1, 1, 1}, func() error {
		return hbNativeSend(router, "/api/sysinfo", changed)
	})
	got = hbNativeReload(t, db, inv)
	if got.Version != changed.Version || got.LastOnlineTime != inv.LastOnlineTime || got.LastOnlineIp != inv.LastOnlineIp {
		t.Fatal("changed inventory did not preserve non-inventory liveness state")
	}
}
