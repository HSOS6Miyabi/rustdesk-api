package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/http/controller/admin"
	"github.com/lejianwen/rustdesk-api/v2/http/middleware"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

func TestRuntimeTimescaleOperationAuditLifecycle(t *testing.T) {
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_TIMESCALE_OPERATION_AUDIT_DSN", "rustdesk_gate_operation_audit")
	requireDisposablePublicTables(t, cfg, 0)
	cfg.Postgresql.TimeZone = "UTC"
	log := logrus.New()
	log.SetOutput(io.Discard)
	db, err := openRuntimeDatabase(cfg, log)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(err)
	conn, err := db.DB()
	must(err)
	defer conn.Close()
	conn.SetMaxOpenConns(4)
	var dbname string
	var version, extensions int
	var absent bool
	must(db.Raw("SELECT current_database(), current_setting('server_version_num')::integer,(SELECT count(*) FROM pg_extension WHERE extname IN ('timescaledb','pg_stat_statements')),to_regclass('public.tags') IS NULL AND to_regclass('public.audit_operations') IS NULL").Row().Scan(&dbname, &version, &extensions, &absent))
	if dbname != "rustdesk_gate_operation_audit" || version < 180000 || version >= 190000 || extensions != 2 || !absent {
		t.Fatal("exact fresh PG18 fixture is required")
	}
	var statCount int64
	must(db.Raw("SELECT count(*) FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database())").Row().Scan(&statCount))
	must(db.AutoMigrate(&model.Tag{}, &model.AuditOperation{}))
	must(db.Exec("CREATE INDEX idx_audit_operations_created_at ON public.audit_operations(created_at)").Error)
	oldDB, oldSvc, oldMode := service.DB, service.AllService, gin.Mode()
	defer func() { service.DB, service.AllService = oldDB, oldSvc; gin.SetMode(oldMode) }()
	service.DB, service.AllService = db, &service.Service{UserService: &service.UserService{}, TagService: &service.TagService{}, AuditService: &service.AuditService{}}
	gin.SetMode(gin.TestMode)

	// No listener, no real account or authentication path. Only a normal
	// synthetic, already-authenticated personal tag creation calls the real
	// service and the current operation-audit middleware.
	user := &model.User{IdModel: model.IdModel{Id: 79}, Username: "fixture-tag-owner"}
	router := gin.New()
	must(router.SetTrustedProxies(nil))
	router.POST("/fixture/tag", func(c *gin.Context) { c.Set("curUser", user); c.Next() }, middleware.RecordOperations(), func(c *gin.Context) {
		if err := service.AllService.TagService.Create(&model.Tag{UserId: user.Id, Name: "normal-baseline", Color: 1}); err != nil {
			response.Error(c, "fixture tag create failed")
			return
		}
		response.Success(c, nil)
	})
	router.GET("/fixture/audit", (&admin.AuditManagement{}).Operations)

	// A test-only gate around the real audit INSERT simulates a normal slow DB
	// write. This characterizes handler occupancy, not network client latency.
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	gateTimedOut := make(chan struct{}, 1)
	must(db.Callback().Create().Before("gorm:create").Register("fixture:operation_audit_latency", func(tx *gorm.DB) {
		if tx.Statement.Table != "audit_operations" {
			return
		}
		close(entered)
		select {
		case <-release:
		case <-time.After(5 * time.Second):
			gateTimedOut <- struct{}{}
		}
	}))
	rec := httptest.NewRecorder()
	go func() { defer close(done); router.ServeHTTP(rec, httptest.NewRequest("POST", "/fixture/tag", nil)) }()
	defer func() { unblock(); <-done }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("ordinary audit insert was not reached")
	}
	select {
	case <-done:
		t.Fatal("handler completed before synchronous audit insert")
	default:
	}
	var committed int64
	must(db.Model(&model.Tag{}).Where("user_id=? AND name=?", user.Id, "normal-baseline").Count(&committed).Error)
	if committed != 1 {
		t.Fatal("normal business commit should precede current audit middleware")
	}
	// Release only the test gate; it must finish without losing the actual row.
	unblock()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("normal handler did not finish after releasing audit sink")
	}
	select {
	case <-gateTimedOut:
		t.Fatal("fixture gate timed out")
	default:
	}
	must(db.Callback().Create().Remove("fixture:operation_audit_latency"))
	var result struct {
		Code int `json:"code"`
	}
	must(json.Unmarshal(rec.Body.Bytes(), &result))
	if rec.Code != 200 || result.Code != 0 {
		t.Fatal("ordinary mutation response changed")
	}
	var baseline model.AuditOperation
	must(db.Where("user_id=? AND path=?", user.Id, "/fixture/tag").First(&baseline).Error)
	if !baseline.Success || baseline.HttpStatus != 200 || baseline.Method != "POST" {
		t.Fatal("normal operation audit semantics changed")
	}

	// Candidate transaction pattern only, not a change to application handlers.
	// Insert the already required success record within the same transaction as
	// the normal business write. No extra durable queue is needed for the
	// canonical record; later diagnostic/projection work can be asynchronous.
	// Non-transactional operations and rejected attempts need a separate durable
	// outcome policy before any production endpoint can adopt this pattern.
	writeBoth := func(name, path string, rollback bool) error {
		return db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&model.Tag{UserId: user.Id, Name: name, Color: 1}).Error; err != nil {
				return err
			}
			row := model.AuditOperation{UserId: user.Id, Account: user.Username, Method: "POST", Path: path, HttpStatus: 200, Success: true}
			row.CreatedAt = baseline.CreatedAt
			row.UpdatedAt = baseline.UpdatedAt
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
			if rollback {
				return errors.New("ordinary fixture transaction rollback")
			}
			return nil
		})
	}
	must(writeBoth("normal-atomic", "/fixture/atomic-tag", false))
	if err := writeBoth("normal-rollback", "/fixture/rolled-back-tag", true); err == nil {
		t.Fatal("ordinary transaction rollback did not occur")
	}
	var tags, audits int64
	must(db.Model(&model.Tag{}).Where("user_id=?", user.Id).Count(&tags).Error)
	must(db.Model(&model.AuditOperation{}).Where("user_id=?", user.Id).Count(&audits).Error)
	if tags != 2 || audits != 2 {
		t.Fatalf("durable normal commit/rollback invariant: tags=%d audit=%d", tags, audits)
	}
	var rolled int64
	must(db.Model(&model.Tag{}).Where("user_id=? AND name=?", user.Id, "normal-rollback").Count(&rolled).Error)
	if rolled != 0 {
		t.Fatal("rolled-back fixture business record persisted")
	}

	day := time.Time(baseline.CreatedAt).Format("2006-01-02")
	view := httptest.NewRecorder()
	router.ServeHTTP(view, httptest.NewRequest("GET", "/fixture/audit?user_id=79&method=POST&from_date="+day+"&to_date="+day+"&sort_by=id&sort_dir=desc&page=1&page_size=10", nil))
	var listed struct {
		Code int `json:"code"`
		Data struct {
			Total int                    `json:"total"`
			List  []model.AuditOperation `json:"list"`
		} `json:"data"`
	}
	must(json.Unmarshal(view.Body.Bytes(), &listed))
	if view.Code != 200 || listed.Code != 0 || listed.Data.Total != 2 || len(listed.Data.List) != 2 || listed.Data.List[0].Path != "/fixture/atomic-tag" || listed.Data.List[1].Path != "/fixture/tag" {
		t.Fatal("ordinary operation date/user/method list changed")
	}
	t.Log("verified current synchronous ordinary audit handler, committed normal tag; candidate transaction preserves two accepted durable records and rolls back both unaccepted records; real date/user/method list exact")
}
