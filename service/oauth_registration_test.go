package service

import (
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/lejianwen/rustdesk-api/v2/model"
)

func TestOAuthRegistrationIdentityAndRollback(t *testing.T) {
	defer setupGroupDB(t)()
	oldConfig := Config
	Config = &config.Config{}
	defer func(){ Config = oldConfig }()
	if err := DB.AutoMigrate(&model.UserThird{}); err != nil { t.Fatal(err) }
	yes := true
	if err := DB.Create(&model.Oauth{Op:"identity", OauthType:model.OauthTypeOidc, AutoRegister:&yes}).Error; err != nil { t.Fatal(err) }
	existing := &model.User{Username:"existing", Email:"verified@example.test", Status:model.COMMON_STATUS_ENABLE}
	if err := DB.Create(existing).Error; err != nil { t.Fatal(err) }
	us := &UserService{}
	err, unverified := us.RegisterByOauth(&model.OauthUser{OpenId:"unverified", Username:"new", Email:existing.Email}, "identity")
	if err != nil || unverified.Id == existing.Id || unverified.Email != "" { t.Fatalf("unverified registration: %v %+v",err,unverified) }
	err, verified := us.RegisterByOauth(&model.OauthUser{OpenId:"verified", Username:"verified", Email:existing.Email, VerifiedEmail:true}, "identity")
	if err != nil || verified.Id != existing.Id { t.Fatalf("verified registration: %v %+v",err,verified) }
	if err := AllService.OauthService.BindOauthUser(unverified.Id, &model.OauthUser{OpenId:"verified"}, "identity"); err == nil { t.Fatal("duplicate identity accepted") }
	if err := AllService.OauthService.BindOauthUser(existing.Id, &model.OauthUser{OpenId:"other"}, "identity"); err == nil { t.Fatal("duplicate provider binding accepted") }
	if err := DB.Exec("CREATE TRIGGER reject_oauth_insert BEFORE INSERT ON user_thirds BEGIN SELECT RAISE(ABORT, 'binding failed'); END").Error; err != nil { t.Fatal(err) }
	err, failed := us.RegisterByOauth(&model.OauthUser{OpenId:"failed", Username:"rollback-user"}, "identity")
	if err == nil || failed != nil { t.Fatalf("failed binding returned user: %v %+v",err,failed) }
	var count int64
	if err := DB.Model(&model.User{}).Where("username = ?", "rollback-user").Count(&count).Error; err != nil || count != 0 { t.Fatalf("orphan account: %d %v",count,err) }
}
