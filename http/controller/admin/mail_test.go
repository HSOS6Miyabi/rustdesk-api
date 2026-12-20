package admin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/http/middleware"
	"github.com/lejianwen/rustdesk-api/v2/internal/mailtest"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Exercise the same method and request used by the SMTP settings panel,
// with an isolated principal and a real loopback SMTP receiver.
func TestAdminSMTPConsoleEntryPoint(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&model.SMTPSetting{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldServices := service.DB, service.AllService
	service.DB, service.AllService = db, &service.Service{UserService: &service.UserService{}}
	defer func() { service.DB, service.AllService = oldDB, oldServices }()
	port, received := mailtest.Listen(t)
	if _, err := service.SaveMailSettings(service.MailSettingsInput{
		Enabled: true, Host: "127.0.0.1", Port: port, Security: "none",
		SenderEmail: "team@example.test", SenderName: "自托管测试团队",
	}); err != nil {
		t.Fatal(err)
	}
	adminFlag := true
	actor := &model.User{IdModel: model.IdModel{Id: 1}, IsAdmin: &adminFlag, Status: model.COMMON_STATUS_ENABLE}
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("curUser", actor); c.Next() })
	router.POST("/api/admin/mail/test", middleware.AdminPrivilege(), (&Mail{}).Test)
	req := httptest.NewRequest(http.MethodPost, "/api/admin/mail/test", strings.NewReader(`{"to":"admin@example.test"}`))
	req.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"sent":true`) {
		t.Fatalf("console mail request did not succeed: HTTP %d", response.Code)
	}
	select {
	case wire := <-received:
		got := mailtest.Read(t, wire)
		if got.Subject != "RustDesk 邮件服务测试" || got.Plain != "RustDesk API 邮件服务已配置完成。" ||
			!strings.Contains(got.HTML, "自托管测试团队") || !strings.Contains(got.HTML, "邮件服务测试") {
			t.Fatal("the settings entry point did not deliver its branded HTML and text alternatives")
		}
	case <-time.After(4 * time.Second):
		t.Fatal("the SMTP settings test email was not received on loopback")
	}
}
