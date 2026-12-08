package service

import (
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/utils"
)

func TestAdministratorPasswordResetIsAtomic(t *testing.T) {
	defer setupGroupDB(t)()
	users := seedGroups(t)
	account := users["other"]
	if err := DB.AutoMigrate(&model.UserToken{}); err != nil {
		t.Fatal(err)
	}
	if err := DB.Model(account).Update("password", "original-hash").Error; err != nil {
		t.Fatal(err)
	}
	account.Password = "original-hash"
	tokens := []model.UserToken{
		{UserId: account.Id, Token: "old-session"},
		{UserId: users["contact"].Id, Token: "unrelated-session"},
	}
	if err := DB.Create(&tokens).Error; err != nil {
		t.Fatal(err)
	}
	if err := DB.Exec("CREATE TRIGGER reject_session_delete BEFORE DELETE ON user_tokens BEGIN SELECT RAISE(ABORT, 'session deletion failed'); END").Error; err != nil {
		t.Fatal(err)
	}
	svc := &UserService{}
	if err := svc.UpdatePassword(account, "replacement-password"); err == nil {
		t.Fatal("password reset succeeded despite failed session revocation")
	}
	current := svc.InfoById(account.Id)
	if current.Password != "original-hash" || account.Password != "original-hash" {
		t.Fatal("failed reset changed the password")
	}
	var count int64
	if err := DB.Model(&model.UserToken{}).Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("failed reset changed sessions: %d (%v)", count, err)
	}
	if err := DB.Exec("DROP TRIGGER reject_session_delete").Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdatePassword(account, "replacement-password"); err != nil {
		t.Fatal(err)
	}
	current = svc.InfoById(account.Id)
	if ok, _, err := utils.VerifyPassword(current.Password, "replacement-password"); err != nil || !ok {
		t.Fatalf("new password does not verify: %v", err)
	}
	var remaining []model.UserToken
	if err := DB.Find(&remaining).Error; err != nil || len(remaining) != 1 || remaining[0].Token != "unrelated-session" {
		t.Fatalf("unexpected remaining sessions: %+v (%v)", remaining, err)
	}
}
