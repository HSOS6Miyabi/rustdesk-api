package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/http/controller/admin"
	myadmin "github.com/lejianwen/rustdesk-api/v2/http/controller/admin/my"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/model/custom_types"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

func TestRuntimeTimescaleLogListReadFailure(t *testing.T) {
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_TIMESCALE_LOG_READ_DSN", "rustdesk_gate_log_read_failure")
	requireDisposablePublicTables(t, cfg, 0)
	cfg.Postgresql.TimeZone = "Pacific/Auckland"
	log := logrus.New()
	log.SetOutput(io.Discard)
	db, e := openRuntimeDatabase(cfg, log)
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(e)
	conn, e := db.DB()
	must(e)
	defer conn.Close()
	must(db.AutoMigrate(&model.User{}, &model.Peer{}, &model.AuditConn{}, &model.AuditFile{}, &model.LoginLog{}))
	owner := &model.User{Username: "fixture-owner", Status: 1}
	other := &model.User{Username: "fixture-other", Status: 1}
	must(db.Create(owner).Error)
	must(db.Create(other).Error)
	rows := []struct {
		id      uint
		date    string
		peer    string
		user    uint
		deleted uint
	}{
		{11, "2026-12-15 00:00:00", "fixture-target", owner.Id, 0},
		{12, "2026-12-15 23:59:59", "fixture-target", owner.Id, 0},
		{13, "2026-12-15 12:00:00", "fixture-other", other.Id, 0},
		{14, "2026-12-14 23:59:59", "fixture-target", owner.Id, 0},
		{15, "2026-12-16 00:00:00", "fixture-target", owner.Id, 0},
		{16, "2026-12-15 11:00:00", "fixture-other", owner.Id, model.IsDeletedYes},
	}
	for _, row := range rows {
		at, e := time.Parse("2006-01-02 15:04:05", row.date)
		must(e)
		tm := model.TimeModel{CreatedAt: custom_types.AutoTime(at), UpdatedAt: custom_types.AutoTime(at)}
		must(db.Create(&model.AuditConn{IdModel: model.IdModel{Id: row.id}, TimeModel: tm, PeerId: row.peer, FromPeer: "fixture-source", ConnId: int64(row.id), FromUserId: row.user}).Error)
		must(db.Create(&model.AuditFile{IdModel: model.IdModel{Id: row.id}, TimeModel: tm, PeerId: row.peer, FromPeer: "fixture-source", ConnId: int64(row.id), FromUserId: row.user, Path: "synthetic.txt"}).Error)
		must(db.Create(&model.LoginLog{IdModel: model.IdModel{Id: row.id}, TimeModel: tm, UserId: row.user, IsDeleted: row.deleted, Client: "webadmin"}).Error)
	}
	oldDB, oldSvc, oldMode := service.DB, service.AllService, gin.Mode()
	defer func() { service.DB, service.AllService = oldDB, oldSvc; gin.SetMode(oldMode) }()
	service.DB, service.AllService = db, &service.Service{AuditService: &service.AuditService{}, LoginLogService: &service.LoginLogService{}, UserService: &service.UserService{}}
	gin.SetMode(gin.TestMode)
	// In-process recorder only, using the established authorized synthetic user
	// handler boundary. No network listener and no change to authentication.
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("curUser", owner); c.Next() })
	router.GET("/fixture/conn", (&admin.Audit{}).ConnList)
	router.GET("/fixture/file", (&admin.Audit{}).FileList)
	router.GET("/fixture/login", (&admin.LoginLog{}).List)
	router.GET("/fixture/mylogin", (&myadmin.LoginLog{}).List)
	type reply struct {
		Code    int
		Message string
		Data    *struct {
			Total    int64
			Page     int64
			PageSize int64 `json:"page_size"`
			List     []struct {
				ID        uint   `json:"id"`
				UserID    uint   `json:"user_id"`
				CreatedAt string `json:"created_at"`
			}
		}
	}
	request := func(endpoint string, q url.Values) reply {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("GET", endpoint+"?"+q.Encode(), nil))
		if rec.Code != 200 {
			t.Fatalf("ordinary handler returned unexpected transport status %d", rec.Code)
		}
		var v reply
		if e := json.Unmarshal(rec.Body.Bytes(), &v); e != nil {
			t.Fatal(e)
		}
		return v
	}
	// Inject an ordinary database read failure at the actual GORM count or
	// record query boundary. Never drop data, alter schema, or touch real logs.
	var failTable, failStage string
	injected := 0
	must(db.Callback().Query().Before("gorm:query").Register("fixture:log-read-failure", func(tx *gorm.DB) {
		if tx.Statement.Table != failTable {
			return
		}
		_, count := tx.Statement.Dest.(*int64)
		if (count && failStage == "count") || (!count && failStage == "find") {
			injected++
			tx.AddError(errors.New("synthetic private database diagnostic"))
		}
	}))
	defer db.Callback().Query().Remove("fixture:log-read-failure")
	for _, c := range []struct {
		endpoint, table string
		total           int64
		defaultID       uint
		filter          string
	}{
		{"/fixture/conn", "audit_conns", 2, 12, "peer_id"},
		{"/fixture/file", "audit_files", 2, 12, "peer_id"},
		{"/fixture/login", "login_logs", 3, 16, "user_id"},
		{"/fixture/mylogin", "login_logs", 2, 12, ""},
	} {
		t.Run(c.endpoint, func(t *testing.T) {
			q := url.Values{"from_date": {"2026-12-15"}, "to_date": {"2026-12-15"}, "page": {"2"}, "page_size": {"1"}, "sort_by": {"id"}, "sort_dir": {"asc"}}
			if c.filter == "peer_id" {
				q.Set(c.filter, "fixture-target")
			} else if c.filter == "user_id" {
				q.Set(c.filter, strconv.FormatUint(uint64(owner.Id), 10))
			}
			v := request(c.endpoint, q)
			if v.Code != 0 || v.Data == nil || v.Data.Total != c.total || v.Data.Page != 2 || v.Data.PageSize != 1 || len(v.Data.List) != 1 || v.Data.List[0].ID != 12 || !strings.HasPrefix(v.Data.List[0].CreatedAt, "2026-12-15") {
				t.Fatalf("ordinary date/sort/page success changed: %+v", v)
			}
			if c.table == "login_logs" && v.Data.List[0].UserID != owner.Id {
				t.Fatal("owner filter result changed")
			}
			q.Set("page", "1")
			q.Del("sort_by")
			q.Del("sort_dir")
			v = request(c.endpoint, q)
			if v.Code != 0 || v.Data == nil || len(v.Data.List) != 1 || v.Data.List[0].ID != c.defaultID {
				t.Fatalf("default newest order changed: %+v", v)
			}
			q.Set("from_date", "2026-12-18")
			q.Set("to_date", "2026-12-18")
			v = request(c.endpoint, q)
			if v.Code != 0 || v.Data == nil || v.Data.Total != 0 || len(v.Data.List) != 0 {
				t.Fatalf("ordinary truly empty result changed: %+v", v)
			}
			q.Set("from_date", "2026-12-15")
			q.Set("to_date", "2026-12-15")
			for _, phase := range []string{"count", "find"} {
				before := injected
				failTable, failStage = c.table, phase
				v = request(c.endpoint, q)
				failTable, failStage = "", ""
				if injected != before+1 {
					t.Fatalf("fixture did not inject %s exactly once", phase)
				}
				if v.Code == 0 || v.Data != nil || v.Message != "读取日志失败，请重试" {
					t.Fatalf("read failure is not safe explicit result: %+v", v)
				}
			}
			// The next legitimate query after a transient failure still succeeds.
			v = request(c.endpoint, q)
			if v.Code != 0 || v.Data == nil || v.Data.Total != c.total {
				t.Fatal("ordinary recovery failed")
			}
			t.Log("stored day boundaries, stable requested/default ordering, page and owner retained; actual Count/Find errors explicit; true empty and recovery success")
		})
	}
	for _, endpoint := range []string{"/fixture/conn", "/fixture/file"} {
		failTable, failStage = "peers", "find"
		before := injected
		v := request(endpoint, url.Values{"from_date": {"2026-12-15"}, "to_date": {"2026-12-15"}, "page": {"1"}, "page_size": {"1"}})
		failTable, failStage = "", ""
		if injected != before+1 || v.Code == 0 || v.Data != nil || v.Message != "读取日志失败，请重试" {
			t.Fatal("read enrichment failure not generic")
		}
	}
}
