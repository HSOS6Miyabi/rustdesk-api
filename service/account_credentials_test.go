package service

import (
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/utils"
	"gorm.io/gorm"
)

func TestLoginRejectsStalePasswordAuthentication(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.UserToken{},&model.LoginLog{}); err != nil { t.Fatal(err) }
	oldJWT,oldConfig := Jwt,Config
	Jwt,Config = nil,nil
	defer func(){Jwt,Config=oldJWT,oldConfig}()
	svc := &UserService{}
	u := &model.User{Username:"credential-race",Status:model.COMMON_STATUS_ENABLE,Password:"old-password"}
	if err := svc.Create(u); err != nil { t.Fatal(err) }
	stale := svc.InfoByUsernamePassword(u.Username,"old-password")
	if stale.Id != u.Id { t.Fatal("initial authentication failed") }
	if err := svc.UpdatePassword(u,"new-password"); err != nil { t.Fatal(err) }
	if login := svc.Login(stale,&model.LoginLog{Type:model.LoginLogTypeAccount}); login != nil {
		t.Fatal("authenticated password snapshot created a session after password reset")
	}
	current := svc.InfoByUsernamePassword(u.Username,"new-password")
	if login := svc.Login(current,&model.LoginLog{Type:model.LoginLogTypeAccount}); login == nil {
		t.Fatal("current credentials could not create a session")
	}
	var count int64
	if err := DB.Model(&model.UserToken{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("unexpected persisted session count: %d (%v)",count,err)
	}
}

func TestLegacyPasswordMigrationDoesNotOverwriteConcurrentReset(t *testing.T) {
	defer setupGroupDB(t)()
	legacy := utils.Md5("old-password"+"rustdesk-api")
	u := &model.User{Username:"legacy-race",Password:legacy,Status:model.COMMON_STATUS_ENABLE}
	if err := DB.Create(u).Error; err != nil { t.Fatal(err) }
	replacement,err := utils.EncryptPassword("new-password")
	if err != nil { t.Fatal(err) }
	// Inject a password change between legacy verification and the hash update.
	if err := DB.Callback().Update().Before("gorm:update").Register("test:concurrent_password_reset",func(tx *gorm.DB){
		if tx.Statement.Table != "users" { return }
		tx.Exec("UPDATE users SET password = ? WHERE id = ?",replacement,u.Id)
	}); err != nil { t.Fatal(err) }
	defer DB.Callback().Update().Remove("test:concurrent_password_reset")
	svc := &UserService{}
	if got := svc.InfoByUsernamePassword(u.Username,"old-password"); got.Id != 0 {
		t.Fatal("legacy password authentication succeeded after a concurrent reset")
	}
	if current := svc.InfoById(u.Id); current.Password != replacement {
		t.Fatal("legacy password migration overwrote a newer password")
	}
}
