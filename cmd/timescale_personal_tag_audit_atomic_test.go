package main

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/controller/admin"
	"github.com/lejianwen/rustdesk-api/v2/http/controller/admin/my"
	"github.com/lejianwen/rustdesk-api/v2/http/middleware"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/lejianwen/rustdesk-api/v2/utils"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

func TestRuntimeTimescalePersonalTagAuditAtomic(t *testing.T) {
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_TIMESCALE_TAG_AUDIT_DSN", "rustdesk_gate_tag_audit")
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
	var name string
	var version, extensions int
	var absent bool
	must(db.Raw("SELECT current_database(),current_setting('server_version_num')::integer,(SELECT count(*) FROM pg_extension WHERE extname IN ('timescaledb','pg_stat_statements')),to_regclass('public.tags') IS NULL AND to_regclass('public.audit_operations') IS NULL").Row().Scan(&name, &version, &extensions, &absent))
	if name != "rustdesk_gate_tag_audit" || version < 180000 || version >= 190000 || extensions != 2 || !absent {
		t.Fatal("fresh exact PG18 fixture required")
	}
	var statCount int64
	must(db.Raw("SELECT count(*) FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database())").Row().Scan(&statCount))
	must(db.AutoMigrate(&model.Tag{}, &model.AuditOperation{}, &model.User{}))
	must(db.Exec("CREATE INDEX idx_audit_operations_created_at ON public.audit_operations(created_at)").Error)
	// A deterministic, ordinary database rejection of one synthetic success
	// INSERT. The same account's normal failed-outcome audit remains allowed.
	must(db.Exec("ALTER TABLE public.audit_operations ADD CONSTRAINT fixture_success_write_rejection CHECK (NOT (success AND account='fixture-tag-rollback'))").Error)
	okOwner := &model.User{IdModel: model.IdModel{Id: 81}, Username: "fixture-tag-normal", Status: model.COMMON_STATUS_ENABLE}
	rollbackOwner := &model.User{IdModel: model.IdModel{Id: 82}, Username: "fixture-tag-rollback", Status: model.COMMON_STATUS_ENABLE}
	must(db.Create(okOwner).Error)
	must(db.Create(rollbackOwner).Error)
	oldDB, oldSvc, oldSvcLog := service.DB, service.AllService, service.Logger
	oldCfg, oldLog, oldValidator, oldLocalizer, oldMode := global.Config, global.Logger, global.Validator, global.Localizer, gin.Mode()
	defer func() {
		service.DB, service.AllService, service.Logger = oldDB, oldSvc, oldSvcLog
		global.Config, global.Logger, global.Validator, global.Localizer = oldCfg, oldLog, oldValidator, oldLocalizer
		gin.SetMode(oldMode)
	}()
	service.DB, service.Logger = db, log
	service.AllService = &service.Service{UserService: &service.UserService{}, TagService: &service.TagService{}, AuditService: &service.AuditService{}}
	global.Config = cfg
	global.Config.Lang = "en"
	global.Config.Gin.ResourcesPath = "../resources"
	global.Logger = log
	global.ApiInitValidator()
	global.InitI18n()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	must(router.SetTrustedProxies(nil))
	// Fixture-only existing authenticated synthetic user context, no listener.
	// The application's real form validation, owner assignment and tag route
	// execute unchanged except for the specifically opted-in transaction.
	current := okOwner
	ctx := func(c *gin.Context) { c.Set("curUser", current); c.Next() }
	router.POST(service.PersonalTagCreateAuditPath, ctx, middleware.RecordOperations(), (&my.Tag{}).Create)
	router.POST("/fixture/unconverted-tag", ctx, middleware.RecordOperations(), func(c *gin.Context) {
		if err := service.AllService.TagService.Create(&model.Tag{UserId: current.Id, Name: "unconverted-normal", Color: 2}); err != nil {
			response.Error(c, "fixture ordinary create failed")
			return
		}
		response.Success(c, nil)
	})
	router.GET("/fixture/operations", (&admin.AuditManagement{}).Operations)

	// Observe the actual GORM connection pool of both writes inside the
	// explicit transaction. No extra SQL is introduced by instrumentation.
	var tagPool, auditPool []gorm.ConnPool
	must(db.Callback().Create().Before("gorm:create").Register("fixture:personal_tag_audit_tx", func(tx *gorm.DB) {
		switch tx.Statement.Table {
		case "tags":
			tagPool = append(tagPool, tx.Statement.ConnPool)
		case "audit_operations":
			auditPool = append(auditPool, tx.Statement.ConnPool)
		}
	}))
	defer db.Callback().Create().Remove("fixture:personal_tag_audit_tx")
	userAgent := strings.Repeat("\u666e\u901a", 120)
	wantAgent := utils.BoundedUTF8Text(userAgent, 255)
	post := func(path, body string) int {
		t.Helper()
		tagPool = nil
		auditPool = nil
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", userAgent)
		req.RemoteAddr = "192.0.2.99:12345"
		router.ServeHTTP(rec, req)
		var envelope struct {
			Code int `json:"code"`
		}
		must(json.Unmarshal(rec.Body.Bytes(), &envelope))
		if rec.Code != 200 {
			t.Fatal("normal response envelope status changed")
		}
		return envelope.Code
	}
	start := time.Now().UTC()
	if code := post(service.PersonalTagCreateAuditPath+"?fixture_note=ordinary", "{\"name\":\"normal-canonical\",\"color\":1}"); code != 0 {
		t.Fatal("ordinary tag creation failed")
	}
	if len(tagPool) != 1 || len(auditPool) != 1 || tagPool[0] == nil || tagPool[0] != auditPool[0] {
		t.Fatal("ordinary accepted business and audit must use one transaction and one audit INSERT")
	}
	if _, ok := tagPool[0].(gorm.TxCommitter); !ok {
		t.Fatal("ordinary writes were not inside a transaction")
	}
	current = rollbackOwner
	if code := post(service.PersonalTagCreateAuditPath, "{\"name\":\"normal-rollback\",\"color\":1}"); code == 0 {
		t.Fatal("ordinary DB rejection was acknowledged as success")
	}
	if len(tagPool) != 1 || len(auditPool) != 2 || tagPool[0] != auditPool[0] || tagPool[0] == auditPool[1] {
		t.Fatal("ordinary failed transaction did not attempt separate rejected-outcome record")
	}
	current = okOwner
	if code := post(service.PersonalTagCreateAuditPath, "{\"name\":\"\"}"); code == 0 {
		t.Fatal("normal validation rejection changed")
	}
	if len(tagPool) != 0 || len(auditPool) != 1 {
		t.Fatal("normal validation rejection audit changed")
	}
	if code := post("/fixture/unconverted-tag", "{}"); code != 0 {
		t.Fatal("non-adopted normal route changed")
	}
	if len(tagPool) != 1 || len(auditPool) != 1 || tagPool[0] == auditPool[0] {
		t.Fatal("non-adopted route no longer follows existing audit path")
	}
	end := time.Now().UTC()

	var tags []model.Tag
	must(db.Order("id ASC").Find(&tags).Error)
	if len(tags) != 2 || tags[0].Name != "normal-canonical" || tags[0].UserId != okOwner.Id || tags[1].Name != "unconverted-normal" || tags[1].UserId != okOwner.Id {
		t.Fatal("accepted normal tags or rollback semantics changed")
	}
	var rows []model.AuditOperation
	must(db.Order("id ASC").Find(&rows).Error)
	if len(rows) != 4 {
		t.Fatalf("expected exactly four final audit outcomes, got %d", len(rows))
	}
	wantUsers := []uint{okOwner.Id, rollbackOwner.Id, okOwner.Id, okOwner.Id}
	wantAccounts := []string{okOwner.Username, rollbackOwner.Username, okOwner.Username, okOwner.Username}
	wantSuccess := []bool{true, false, false, true}
	for i, r := range rows {
		path := service.PersonalTagCreateAuditPath
		if i == 3 {
			path = "/fixture/unconverted-tag"
		}
		at := time.Time(r.CreatedAt)
		if r.UserId != wantUsers[i] || r.Account != wantAccounts[i] || r.Success != wantSuccess[i] || r.Method != "POST" || r.Path != path || r.UserAgent != wantAgent || r.ClientIp != "192.0.2.99" || r.HttpStatus != 200 || at.Before(start.Add(-time.Second)) || at.After(end.Add(time.Second)) {
			t.Fatalf("ordinary audit metadata/outcome/owner/time mismatch at row %d", i)
		}
	}
	from := time.Time(rows[0].CreatedAt).Format("2006-01-02")
	to := time.Time(rows[3].CreatedAt).Format("2006-01-02")
	list := httptest.NewRecorder()
	router.ServeHTTP(list, httptest.NewRequest("GET", "/fixture/operations?user_id=81&method=POST&from_date="+from+"&to_date="+to+"&sort_by=id&sort_dir=desc&page=1&page_size=20", nil))
	var env struct {
		Code int `json:"code"`
		Data struct {
			Total int                    `json:"total"`
			List  []model.AuditOperation `json:"list"`
		} `json:"data"`
	}
	must(json.Unmarshal(list.Body.Bytes(), &env))
	if list.Code != 200 || env.Code != 0 || env.Data.Total != 3 || len(env.Data.List) != 3 || env.Data.List[0].Id != rows[3].Id || env.Data.List[1].Id != rows[2].Id || env.Data.List[2].Id != rows[0].Id {
		t.Fatal("real date/user/method audit list changed")
	}
	// Cross-product fixture: export the exact canonical outcomes written above,
	// using the real ordinary administrator CSV handler and a synthetic recorder.
	// Operation exports support date and exclusive ID filters, not user/action
	// filters from the separate operations list. No production auth is altered.
	router.GET("/fixture/operations-export", (&admin.AuditManagement{}).Export)
	export := func(fromDate, toDate, cursor string) [][]string {
		t.Helper()
		rec := httptest.NewRecorder()
		path := "/fixture/operations-export?kind=audit_operation&from_date=" + fromDate + "&to_date=" + toDate
		if cursor != "" {
			path += "&from_id=" + cursor
		}
		router.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") {
			t.Fatal("ordinary operation export did not return CSV")
		}
		csvRows, err := csv.NewReader(rec.Body).ReadAll()
		must(err)
		header := []string{"id", "user_id", "account", "method", "path", "client_ip", "user_agent", "http_status", "success", "created_at"}
		if len(csvRows) == 0 || !reflect.DeepEqual(csvRows[0], header) {
			t.Fatal("ordinary operation export columns changed")
		}
		return csvRows[1:]
	}
	checkExport := func(got [][]string, indexes ...int) {
		t.Helper()
		if len(got) != len(indexes) {
			t.Fatalf("operation export count: got %d, want %d", len(got), len(indexes))
		}
		for n, i := range indexes {
			record, want := got[n], rows[i]
			if record[0] != strconv.FormatUint(uint64(want.Id), 10) ||
				record[1] != strconv.FormatUint(uint64(want.UserId), 10) ||
				record[2] != want.Account || record[3] != want.Method || record[4] != want.Path ||
				record[6] != want.UserAgent || record[7] != strconv.Itoa(want.HttpStatus) ||
				record[8] != strconv.FormatBool(want.Success) ||
				!strings.HasPrefix(record[9], time.Time(want.CreatedAt).Format("2006-01-02")) {
				t.Fatalf("canonical audit export outcome mismatch at position %d", n)
			}
		}
	}
	firstCSV := export(from, to, "")
	checkExport(firstCSV, 3, 2, 1, 0)
	checkExport(export(from, to, strconv.FormatUint(uint64(rows[2].Id), 10)), 1, 0)
	checkExport(export(from, to, strconv.FormatUint(uint64(rows[0].Id), 10)))
	previousDay := time.Time(rows[0].CreatedAt).AddDate(0, 0, -1).Format("2006-01-02")
	checkExport(export(previousDay, previousDay, ""))
	if repeatedCSV := export(from, to, ""); !reflect.DeepEqual(repeatedCSV, firstCSV) {
		t.Fatal("repeated ordinary export changed canonical outcomes")
	}
	var finalCount, finalSuccess int64
	must(db.Model(&model.AuditOperation{}).Count(&finalCount).Error)
	must(db.Model(&model.AuditOperation{}).Where("success = ?", true).Count(&finalSuccess).Error)
	if finalCount != 4 || finalSuccess != 2 {
		t.Fatal("ordinary export duplicated or lost canonical audit records")
	}
	t.Log("combined ordinary tag audit -> CSV: four exact canonical outcomes; exclusive middle cursor 2, final 0, outside date 0, repeat unchanged; exactly two successful and two failed rows")
	t.Log("normal accepted route: same GORM transaction and one canonical audit INSERT; DB rejection rolled back tag and persisted one rejection; validation and non-adopted route preserved; four exact metadata outcomes")
}
