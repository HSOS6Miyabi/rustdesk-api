package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/lib/logger"
	"github.com/lejianwen/rustdesk-api/v2/lib/orm"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestHTTPAuditRemainsDurableWhenDiagnosticStdoutIsStalled(t *testing.T) {
	const flag = "RUSTDESK_SYNTHETIC_STALLED_DIAGNOSTIC_CHILD"
	if os.Getenv(flag) != "1" {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		defer w.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHTTPAuditRemainsDurableWhenDiagnosticStdoutIsStalled$")
		child.Env = append(os.Environ(), flag+"=1", "RUSTDESK_SYNTHETIC_DIAG_DIR="+t.TempDir())
		child.Stdout, child.Stderr = w, os.Stderr
		if err := child.Run(); err != nil {
			t.Fatalf("HTTP worker blocked, failed native shutdown, or lost audit rows: %v", err)
		}
		return
	}
	global.Logger = logger.New(&logger.Config{Level: "debug", Path: filepath.Join(os.Getenv("RUSTDESK_SYNTHETIC_DIAG_DIR"), "diagnostics.log")})
	// A real pipe read side remains unread by the parent. Flood only synthetic
	// diagnostics to force queue backpressure before serving HTTP.
	for i := 0; i < 512; i++ {
		global.Logger.Debug(strings.Repeat("synthetic test line ", 200))
	}
	dsn := os.Getenv("RUSTDESK_TEST_DIAG_TIMESCALE_DSN")
	var db *gorm.DB
	var err error
	if dsn == "" {
		db, err = gorm.Open(sqlite.Open("file:stalled_audit_fixture?mode=memory&cache=shared"), &gorm.Config{})
	} else {
		cfg, parseErr := pgx.ParseConfig(dsn)
		if parseErr != nil || cfg.Host != "127.0.0.1" || cfg.Database != "rustdesk_gate_diagnostic" || len(cfg.Fallbacks) != 0 {
			t.Fatal("blocked-diagnostics fixture requires exact isolated loopback TimescaleDB")
		}
		db, err = orm.OpenTimescaleDB(&orm.PostgresqlConfig{Dsn: dsn, MaxOpenConns: 2, MaxIdleConns: 2}, global.Logger)
	}
	if err != nil {
		t.Fatal("failed to open isolated diagnostic fixture")
	}
	if dsn != "" {
		var count int
		if err := db.Raw("SELECT count(*) FROM information_schema.tables WHERE table_schema='public' AND table_type='BASE TABLE'").Scan(&count).Error; err != nil || count != 0 {
			t.Fatal("blocked-diagnostics native fixture must be empty")
		}
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&model.AuditOperation{}); err != nil {
		t.Fatal(err)
	}
	service.DB = db
	service.AllService = &service.Service{UserService: &service.UserService{}}
	gin.SetMode(gin.TestMode)
	g := gin.New()
	g.Use(Logger(), func(c *gin.Context) {
		c.Set("curUser", &model.User{IdModel: model.IdModel{Id: 47}, Username: "synthetic-audit-user"})
		c.Next()
	}, RecordOperations())
	g.POST("/synthetic", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"code": 0}) })
	server := httptest.NewServer(g)
	client := server.Client()
	client.Timeout = time.Second
	for i := 0; i < 16; i++ {
		res, err := client.Post(server.URL+"/synthetic", "application/json", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatal(res.Status)
		}
	}
	server.Close()
	var n int64
	if err := db.Model(&model.AuditOperation{}).Where("user_id = ? AND success = ?", 47, true).Count(&n).Error; err != nil || n != 16 {
		t.Fatalf("durable audit parity failed: count=%d err=%v", n, err)
	}
	shutdownBound := 100 * time.Millisecond
	if dsn != "" {
		shutdownBound = logger.ShutdownTimeout
	}
	closeCtx, cancelClose := context.WithTimeout(context.Background(), shutdownBound)
	defer cancelClose()
	if err := logger.Shutdown(closeCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("fixture did not demonstrate stuck stdout: %v", err)
	}
	// Skip test harness stdout report to emulate cmd's real process termination
	// against a permanently unread sink. Audit and the timeout were checked.
	os.Exit(0)
}
