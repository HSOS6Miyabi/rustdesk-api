package admin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/lejianwen/rustdesk-api/v2/global"
	clientapi "github.com/lejianwen/rustdesk-api/v2/http/controller/api"
	"github.com/lejianwen/rustdesk-api/v2/http/middleware"
	"github.com/lejianwen/rustdesk-api/v2/lib/cache"
	"github.com/lejianwen/rustdesk-api/v2/lib/jwt"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	log "github.com/sirupsen/logrus"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type webAuthTestServer struct {
	router       *gin.Engine
	db           *gorm.DB
	user         *model.User
	browserToken string
}

func newWebAuthTestServer(t *testing.T) *webAuthTestServer {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+url.QueryEscape(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { conn.Close() })
	if err := db.AutoMigrate(&model.User{}, &model.Peer{}, &model.UserToken{}, &model.LoginLog{}, &model.UserThird{}, &model.Oauth{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldService, oldConfig, oldJWT, oldLogger := service.DB, service.AllService, service.Config, service.Jwt, service.Logger
	oldGlobalConfig, oldGlobalLogger, oldCache, oldLocalizer := global.Config, global.Logger, global.Cache, global.Localizer
	t.Cleanup(func() {
		service.DB, service.AllService, service.Config, service.Jwt, service.Logger = oldDB, oldService, oldConfig, oldJWT, oldLogger
		global.Config, global.Logger, global.Cache, global.Localizer = oldGlobalConfig, oldGlobalLogger, oldCache, oldLocalizer
	})
	conf := &config.Config{}
	conf.App.WebSso = true
	conf.Rustdesk.ApiServer = "https://api.example.test"
	conf.Gin.ResourcesPath = "../../../resources"
	conf.Lang = "en"
	logger := log.New()
	logger.SetOutput(io.Discard)
	service.New(conf, db, logger, jwt.NewJwt("", 0), nil)
	service.AllService.UserService = &service.UserService{}
	service.AllService.PeerService = &service.PeerService{}
	service.AllService.OauthService = &service.OauthService{}
	global.Config, global.Logger = *conf, logger
	store := cache.NewMemoryCache(1024 * 1024)
	global.Cache = store
	t.Cleanup(func() { store.Close() })
	global.InitI18n()
	user := &model.User{Username: "authorization-user", Status: model.COMMON_STATUS_ENABLE}
	if err := db.Create(user).Error; err != nil {
		t.Fatal(err)
	}
	session := service.AllService.UserService.Login(user, &model.LoginLog{UserId: user.Id, Client: model.LoginLogClientWebAdmin})
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	native, console := &clientapi.Oauth{}, &Oauth{}
	engine.POST("/api/oidc/auth", native.OidcAuth)
	engine.GET("/api/oidc/auth-query", native.OidcAuthQuery)
	engine.GET("/api/admin/oidc/auth-query", (&Login{}).OidcAuthQuery)
	authenticated := engine.Group("/api/admin/oauth", middleware.BackendUserAuth())
	authenticated.GET("/info", console.Info)
	authenticated.POST("/confirm", console.Confirm)
	authenticated.POST("/cancel", console.Cancel)
	authenticated.POST("/bindConfirm", console.BindConfirm)
	return &webAuthTestServer{engine, db, user, session.Token}
}

func (s *webAuthTestServer) send(t *testing.T, method, target string, body interface{}, browser bool) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, target, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if browser {
		req.Header.Set("api-token", s.browserToken)
	}
	rec := httptest.NewRecorder()
	s.router.ServeHTTP(rec, req)
	return rec
}

func (s *webAuthTestServer) start(t *testing.T) (string, string) {
	t.Helper()
	rec := s.send(t, "POST", "/api/oidc/auth", gin.H{
		"op": "webauth", "id": "587932164", "uuid": "native-device-uuid",
		"deviceInfo": gin.H{"name": "Office Workstation", "os": "Windows", "type": "desktop"},
	}, false)
	var result struct {
		Code string `json:"code"`
		URL  string `json:"url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Code == "" {
		t.Fatalf("start authorization: %d %s: %v", rec.Code, rec.Body.String(), err)
	}
	if result.URL != "https://api.example.test/_admin/#/oauth/"+result.Code {
		t.Fatalf("unexpected authorization URL: %s", result.URL)
	}
	return result.Code, "/api/oidc/auth-query?code=" + url.QueryEscape(result.Code) + "&id=587932164&uuid=native-device-uuid"
}

func requireWebAuthResponse(t *testing.T, rec *httptest.ResponseRecorder, expected int) map[string]interface{} {
	t.Helper()
	var body map[string]interface{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || body["code"] != float64(expected) {
		t.Fatalf("unexpected response: %d %s", rec.Code, rec.Body.String())
	}
	return body
}

func TestWebAuthNativeClientReceivesIndependentSession(t *testing.T) {
	s := newWebAuthTestServer(t)
	code, poll := s.start(t)
	waiting := s.send(t, "GET", poll, nil, false)
	if !strings.Contains(waiting.Body.String(), "No authed oidc is found") {
		t.Fatal(waiting.Body.String())
	}
	requireWebAuthResponse(t, s.send(t, "POST", "/api/admin/oauth/confirm", gin.H{"code": code}, false), 403)
	requireWebAuthResponse(t, s.send(t, "GET", "/api/admin/oauth/info?code="+code, nil, true), 0)
	requireWebAuthResponse(t, s.send(t, "GET", "/api/admin/oidc/auth-query?code="+code, nil, false), 101)
	requireWebAuthResponse(t, s.send(t, "POST", "/api/admin/oauth/confirm", gin.H{"code": code}, true), 0)
	requireWebAuthResponse(t, s.send(t, "POST", "/api/admin/oauth/confirm", gin.H{"code": code}, true), 101)
	wrong := s.send(t, "GET", strings.Replace(poll, "native-device-uuid", "another-device", 1), nil, false)
	if wrong.Code != http.StatusBadRequest {
		t.Fatal("another client received the authorization")
	}
	result := s.send(t, "GET", poll, nil, false)
	var login struct {
		Token string `json:"access_token"`
		Type  string `json:"type"`
		User  struct {
			Name string `json:"name"`
		} `json:"user"`
	}
	if err := json.Unmarshal(result.Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}
	if result.Code != http.StatusOK || login.Token == "" || login.Token == s.browserToken || login.Type != "access_token" || login.User.Name != s.user.Username {
		t.Fatalf("client login response: %d %s", result.Code, result.Body.String())
	}
	var token model.UserToken
	if err := s.db.Where("token = ?", login.Token).First(&token).Error; err != nil {
		t.Fatal(err)
	}
	if token.UserId != s.user.Id || token.DeviceId != "587932164" || token.DeviceUuid != "native-device-uuid" {
		t.Fatalf("incorrect native session: %+v", token)
	}
	if replay := s.send(t, "GET", poll, nil, false); replay.Code != http.StatusBadRequest {
		t.Fatal("authorization was reused")
	}
	var count int64
	s.db.Model(&model.UserToken{}).Count(&count)
	if count != 2 {
		t.Fatalf("expected browser and native sessions, got %d", count)
	}
}

func TestWebAuthCancellationAndExpiration(t *testing.T) {
	s := newWebAuthTestServer(t)
	code, poll := s.start(t)
	requireWebAuthResponse(t, s.send(t, "POST", "/api/admin/oauth/cancel", gin.H{"code": code}, true), 0)
	requireWebAuthResponse(t, s.send(t, "POST", "/api/admin/oauth/confirm", gin.H{"code": code}, true), 101)
	if rec := s.send(t, "GET", poll, nil, false); rec.Code != http.StatusBadRequest {
		t.Fatal(rec.Body.String())
	}
	code, _ = s.start(t)
	pending := service.AllService.OauthService.GetOauthCache(code)
	if err := service.AllService.OauthService.SetOauthCache(code, pending, 1); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	requireWebAuthResponse(t, s.send(t, "POST", "/api/admin/oauth/confirm", gin.H{"code": code}, true), 101)
}

func TestWebAuthRejectsDifferentAuthorizationActions(t *testing.T) {
	s := newWebAuthTestServer(t)
	for index, pending := range []*service.OauthCacheItem{
		{Action: service.OauthActionTypeBind, Op: model.OauthTypeWebauth},
		{Action: service.OauthActionTypeLogin, Op: "company"},
		{Action: service.OauthActionTypeLogin, Op: model.OauthTypeWebauth, UserId: s.user.Id},
	} {
		code := fmt.Sprintf("UnexpectedAction%04d", index)
		if err := service.AllService.OauthService.SetOauthCache(code, pending, 300); err != nil {
			t.Fatal(err)
		}
		requireWebAuthResponse(t, s.send(t, "POST", "/api/admin/oauth/confirm", gin.H{"code": code}, true), 101)
		requireWebAuthResponse(t, s.send(t, "POST", "/api/admin/oauth/bindConfirm", gin.H{"code": code}, true), 101)
	}
}

func TestWebAuthInfoOmitsProtocolSecrets(t *testing.T) {
	s := newWebAuthTestServer(t)
	code, _ := s.start(t)
	pending := service.AllService.OauthService.GetOauthCache(code)
	pending.Verifier = "private-pkce-verifier"
	pending.Nonce = "private-oidc-nonce"
	pending.OpenId = "private-provider-identifier"
	if err := service.AllService.OauthService.SetOauthCache(code, pending, 0); err != nil {
		t.Fatal(err)
	}
	result := s.send(t, "GET", "/api/admin/oauth/info?code="+code, nil, true)
	requireWebAuthResponse(t, result, 0)
	for _, forbidden := range []string{"verifier", "nonce", "open_id", "uuid", "private-"} {
		if strings.Contains(result.Body.String(), forbidden) {
			t.Fatalf("authorization metadata contains %s", forbidden)
		}
	}
}

func TestWebAuthDisabledUserCannotReceiveSession(t *testing.T) {
	s := newWebAuthTestServer(t)
	code, poll := s.start(t)
	requireWebAuthResponse(t, s.send(t, "POST", "/api/admin/oauth/confirm", gin.H{"code": code}, true), 0)
	if err := s.db.Model(s.user).Update("status", 0).Error; err != nil {
		t.Fatal(err)
	}
	if rec := s.send(t, "GET", poll, nil, false); rec.Code != http.StatusBadRequest {
		t.Fatal(rec.Body.String())
	}
}


// A disabled WebAuth option must also reject direct API requests.
func TestWebAuthDisabledRejectsAuthorization(t *testing.T) {
    s := newWebAuthTestServer(t)
    service.Config.App.WebSso = false
    global.Config.App.WebSso = false
    rec := s.send(t, "POST", "/api/oidc/auth", gin.H{"op":"webauth","id":"123456","uuid":"device-uuid"}, false)
    if rec.Code == http.StatusOK { t.Fatal(rec.Body.String()) }
}
