package main

import (
	"io"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/sirupsen/logrus"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Exercise the startup path with a disposable database. A late failure must
// roll back the earlier provider changes as well as the version checkpoint.
func TestLegacyMigrationRetriesAfterFailure(t *testing.T) {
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
	oldDB, oldConfig, oldLogger := global.DB, global.Config, global.Logger
	global.DB, global.Config, global.Logger = db, config.Config{Gorm: config.Gorm{Type: config.TypeSqlite}}, logrus.New()
	global.Logger.SetOutput(io.Discard)
	defer func() { global.DB, global.Config, global.Logger = oldDB, oldConfig, oldLogger }()

	if err := db.AutoMigrate(databaseMigrationModels...); err != nil {
		t.Fatal(err)
	}
	user := &model.User{Username: "upgrade-fixture", Email: "before@example.invalid"}
	provider := &model.Oauth{Op: "google"}
	if err := db.Create(&model.Version{Version: 244}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(user).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(provider).Error; err != nil {
		t.Fatal(err)
	}
	link := &model.UserThird{UserId: user.Id, ThirdType: "google", OauthUser: model.OauthUser{OpenId: "after@example.invalid"}}
	if err := db.Create(link).Error; err != nil {
		t.Fatal(err)
	}

	check := func(wantVersion uint, wantCount int64, wantType, wantIssuer, wantEmail string) {
		t.Helper()
		var latest model.Version
		var count int64
		var account model.User
		var oauth model.Oauth
		var third model.UserThird
		if err := db.Last(&latest).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Model(&model.Version{}).Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if latest.Version != wantVersion || count != wantCount {
			t.Fatalf("version %d (%d records), want %d (%d records)", latest.Version, count, wantVersion, wantCount)
		}
		if err := db.First(&oauth, provider.Id).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.First(&third, link.Id).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.First(&account, user.Id).Error; err != nil {
			t.Fatal(err)
		}
		if oauth.OauthType != wantType || oauth.Issuer != wantIssuer || third.OauthType != wantType || third.Op != wantType || account.Email != wantEmail {
			t.Fatalf("unexpected migration state: provider=%q issuer=%q linked=%q op=%q email=%q", oauth.OauthType, oauth.Issuer, third.OauthType, third.Op, account.Email)
		}
	}
	for _, operation := range []string{"UPDATE OF email ON users", "INSERT ON versions"} {
		if err := db.Exec("CREATE TRIGGER interrupt_upgrade BEFORE " + operation + " BEGIN SELECT RAISE(ABORT, 'fixture interruption'); END").Error; err != nil {
			t.Fatal(err)
		}
		if err := DatabaseAutoUpdate(); err == nil {
			t.Fatalf("startup ignored failed %s", operation)
		}
		check(244, 1, "", "", user.Email)
		if err := db.Exec("DROP TRIGGER interrupt_upgrade").Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := DatabaseAutoUpdate(); err != nil {
		t.Fatal(err)
	}
	check(DatabaseVersion, 2, "google", model.IssuerGoogle, link.OpenId)
	const edited = "edited@example.invalid"
	if err := db.Model(user).Update("email", edited).Error; err != nil {
		t.Fatal(err)
	}
	if err := DatabaseAutoUpdate(); err != nil {
		t.Fatal(err)
	}
	check(DatabaseVersion, 2, "google", model.IssuerGoogle, edited)
}
