package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/http/controller/admin"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

func TestRuntimeTimescaleConsoleAvatarPolicy(t *testing.T) {
	cfg := timescaleTestConfig(t, "RUSTDESK_TEST_TIMESCALE_AVATAR_POLICY_DSN", "rustdesk_gate_avatar_policy")
	requireDisposablePublicTables(t, cfg, 0)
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
	must(db.AutoMigrate(&model.SystemSettingOverride{}, &model.SystemSettingRevision{}, &model.SystemSettingHistory{}))
	must(db.Create(&model.SystemSettingRevision{ID: 1, Version: 1}).Error)
	previousDB := service.DB
	service.DB = db
	defer func() { service.DB = previousDB }()
	if service.ConsoleAvatarPolicy() != "none" {
		t.Fatal("default policy is not optional")
	}
	for i, value := range []string{"recommend", "required", "none"} {
		must(service.SaveSettingChanges(1, service.SettingsRevisionInput{DatabaseVersion: int64(i + 1), Changes: []service.SettingsChange{{Key: "admin.avatar-policy", Enabled: true, Value: &value}}}))
		if got := service.ConsoleAvatarPolicy(); got != value {
			t.Fatalf("stored policy not immediately read: %q", got)
		}
		var row model.SystemSettingOverride
		must(db.Where("key = ?", "admin.avatar-policy").Take(&row).Error)
		if !row.Enabled || row.Value != value {
			t.Fatal("durable record mismatch")
		}
	}
	bad := "invalid"
	if service.SaveSettingChanges(1, service.SettingsRevisionInput{DatabaseVersion: 4, Changes: []service.SettingsChange{{Key: "admin.avatar-policy", Enabled: true, Value: &bad}}}) == nil {
		t.Fatal("invalid preference saved")
	}
	value := "required"
	if err := service.SaveSettingChanges(1, service.SettingsRevisionInput{DatabaseVersion: 1, Changes: []service.SettingsChange{{Key: "admin.avatar-policy", Enabled: true, Value: &value}}}); !errors.Is(err, service.ErrSettingsConflict) {
		t.Fatalf("stale revision not rejected: %v", err)
	}
	if service.ConsoleAvatarPolicy() != "none" {
		t.Fatal("failed update changed preference")
	}
	must(service.SaveSettingChanges(1, service.SettingsRevisionInput{DatabaseVersion: 4, Changes: []service.SettingsChange{{Key: "admin.avatar-policy", Enabled: true, Value: &value}}}))
	// A real fresh DB connection sees the same committed setting, without a process restart.
	second, e := openRuntimeDatabase(cfg, log)
	must(e)
	secondConn, e := second.DB()
	must(e)
	defer secondConn.Close()
	service.DB = second
	if service.ConsoleAvatarPolicy() != "required" {
		t.Fatal("reopened connection lost preference")
	}
	// Anonymous presentation config remains optional and never imposes login or access.
	r := gin.New()
	r.GET("/config/admin", (&admin.Config{}).AdminConfig)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/config/admin?avatar_policy=1", nil))
	var response struct {
		Code int `json:"code"`
		Data struct {
			AvatarPolicy string `json:"avatar_policy"`
		} `json:"data"`
	}
	must(json.Unmarshal(w.Body.Bytes(), &response))
	if w.Code != 200 || response.Code != 0 || response.Data.AvatarPolicy != "none" {
		t.Fatal("anonymous config response changed authentication semantics")
	}
	// While required is genuinely durable, an unavailable DB read is unknown,
	// not a confirmed optional preference. Removing the synthetic callback
	// recovers the real required value without a restart or policy mutation.
	const failure = "fixture:avatar_policy_read_failure"
	must(second.Callback().Query().Before("gorm:query").Register(failure, func(tx *gorm.DB) { tx.AddError(errors.New("synthetic unavailable")) }))
	if service.ConsoleAvatarPolicy() != "" {
		t.Fatal("unavailable preference was misreported as a known value")
	}
	must(second.Callback().Query().Remove(failure))
	if service.ConsoleAvatarPolicy() != "required" {
		t.Fatal("real required preference did not recover after read failure")
	}
	must(service.ResetSettingChanges(1, service.SettingsRevisionInput{DatabaseVersion: 5, Changes: []service.SettingsChange{{Key: "admin.avatar-policy"}}}))
	if service.ConsoleAvatarPolicy() != "none" {
		t.Fatal("reset did not restore default")
	}
	var history int64
	must(db.Model(&model.SystemSettingHistory{}).Where("setting_key = ?", "admin.avatar-policy").Count(&history).Error)
	if history != 5 {
		t.Fatalf("unexpected committed history: %d", history)
	}
	t.Log("native avatar policy: default, three modes, rejected invalid/stale save, reopen, anonymous config, reset and read failure passed")
}
