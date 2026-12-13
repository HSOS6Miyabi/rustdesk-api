package admin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestRegistrationHandlesFailedSessionCreation(t *testing.T) {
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
	// Leave the login log table unavailable to exercise session rollback.
	if err := db.AutoMigrate(&model.User{}, &model.UserToken{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldService, oldConfig, oldJWT := service.DB, service.AllService, service.Config, service.Jwt
	oldApp, oldValidator := global.Config.App, global.Validator.ValidStruct
	service.DB = db
	service.AllService = &service.Service{UserService: &service.UserService{}}
	service.Config, service.Jwt = nil, nil
	global.Config.App.Register = true
	global.Config.App.RegisterStatus = int(model.COMMON_STATUS_ENABLE)
	global.Validator.ValidStruct = func(*gin.Context, interface{}) []string { return nil }
	defer func() {
		service.DB, service.AllService, service.Config, service.Jwt = oldDB, oldService, oldConfig, oldJWT
		global.Config.App, global.Validator.ValidStruct = oldApp, oldValidator
	}()
	router := gin.New()
	router.POST("/register", (&User{}).Register)
	send := func(body string) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("unexpected HTTP status %d: %s", rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	if body := send(`{"username":"mismatch","password":"password-one","confirm_password":"password-two"}`); !strings.Contains(body, `"code":101`) {
		t.Fatalf("mismatched passwords accepted: %s", body)
	}
	if body := send(`{"username":"new-account","nickname":"Real name","password":"password-one","confirm_password":"password-one"}`); !strings.Contains(body, `"code":101`) {
		t.Fatalf("failed login returned success: %s", body)
	}
	var users []model.User
	if err := db.Find(&users).Error; err != nil || len(users) != 1 || users[0].Username != "new-account" || users[0].Nickname != "Real name" {
		t.Fatalf("unexpected registered accounts: %+v (%v)", users, err)
	}
	var count int64
	if err := db.Model(&model.UserToken{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("failed login left %d tokens: %v", count, err)
	}
}
