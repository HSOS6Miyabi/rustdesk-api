package main

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/sirupsen/logrus"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func bootstrapFixture(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	before, cfg, log, localize := global.DB, global.Config, global.Logger, global.Localizer
	t.Cleanup(func() {
		global.DB, global.Config, global.Logger, global.Localizer = before, cfg, log, localize
		conn.Close()
	})
	global.DB, global.Config, global.Logger = db, config.Config{Gorm: config.Gorm{Type: config.TypeSqlite}}, logrus.New()
	global.Logger.SetOutput(io.Discard)
	global.Config.Gin.ResourcesPath = "../resources"
	global.Config.Lang = "en"
	global.InitI18n()
	return db
}

func TestFreshBootstrapRollsBackSchemaAndCanRetry(t *testing.T) {
	db := bootstrapFixture(t)
	interrupt := errors.New("second group interrupted")
	groups := 0
	if err := db.Callback().Create().Before("gorm:create").Register("fixture:interrupt", func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table == "groups" {
			groups++
			if groups == 2 {
				tx.AddError(interrupt)
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := DatabaseAutoUpdate(); !errors.Is(err, interrupt) {
		t.Fatalf("expected fixture interruption, got %v", err)
	}
	for _, table := range databaseMigrationModels {
		if db.Migrator().HasTable(table) {
			t.Fatalf("interrupted bootstrap left %T behind", table)
		}
	}
	if err := db.Callback().Create().Remove("fixture:interrupt"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := DatabaseAutoUpdate(); err != nil {
			t.Fatal(err)
		}
		for table, want := range map[string]int64{"versions": 1, "groups": 2, "users": 1} {
			var n int64
			if err := db.Table(table).Count(&n).Error; err != nil || n != want {
				t.Fatalf("%s: got %d, want %d (%v)", table, n, want, err)
			}
		}
	}
}

func TestBootstrapRequiresReliableHistoryOnExistingDatabase(t *testing.T) {
	for _, name := range []string{"missing versions table", "empty versions table"} {
		t.Run(name, func(t *testing.T) {
			db := bootstrapFixture(t)
			if err := db.AutoMigrate(&model.User{}); err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&model.User{Username: "existing-fixture"}).Error; err != nil {
				t.Fatal(err)
			}
			if name == "empty versions table" {
				if err := db.AutoMigrate(&model.Version{}); err != nil {
					t.Fatal(err)
				}
			}
			if err := DatabaseAutoUpdate(); err == nil || !strings.Contains(err.Error(), "migration history") {
				t.Fatalf("expected an actionable migration history error, got %v", err)
			}
			var users int64
			if err := db.Model(&model.User{}).Count(&users).Error; err != nil || users != 1 {
				t.Fatalf("existing user count changed: %d %v", users, err)
			}
			if db.Migrator().HasTable(&model.Group{}) {
				t.Fatal("unexpected schema changes")
			}
		})
	}
}
