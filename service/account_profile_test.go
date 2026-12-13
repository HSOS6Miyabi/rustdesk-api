package service

import (
	"strconv"
	"strings"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/utils"
)

func TestProfileCompletionPreservesLegacyIdentityAndPassword(t *testing.T) {
	defer setupGroupDB(t)()
	old := Config
	Config = &config.Config{}
	defer func(){ Config = old }()
	us := &UserService{}
	hash, err := utils.EncryptPassword("legacy-password")
	if err != nil { t.Fatal(err) }
	user := &model.User{Username:"legacy@example.test", Email:"different@example.test", Password:hash, GroupId:1}
	if err := DB.Create(user).Error; err != nil { t.Fatal(err) }
	if !user.NeedsProfileCompletion() { t.Fatal("legacy email username was not detected") }
	if _, err := us.UpdateOwnProfile(user.Id, user.Username, ""); err == nil { t.Fatal("accepted email as permanent username") }
	saved, err := us.UpdateOwnProfile(user.Id, "Legacy", "")
	if err != nil || saved.Id != user.Id || saved.Username != "legacy" || saved.Nickname != "" || saved.Password != hash || saved.Email != user.Email || saved.NeedsProfileCompletion() { t.Fatalf("profile: %+v %v", saved, err) }
	for _, login := range []string{user.Username,user.Email,"legacy"} {
		if got := us.InfoByUsernamePassword(login, "legacy-password"); got.Id != user.Id { t.Fatalf("legacy login stopped working: %s",login) }
	}
	if _, err := us.UpdateOwnProfile(user.Id, "renamed", ""); err == nil { t.Fatal("established username changed") }
	if _, err := us.UpdateOwnProfile(user.Id, "legacy", "Real name"); err != nil { t.Fatal(err) }
	blank := &model.User{Email:"blank@example.test", Password:hash, GroupId:1}
	if err := DB.Create(blank).Error; err != nil { t.Fatal(err) }
	got := us.InfoByUsernamePassword(blank.Email, "legacy-password")
	if got.Id != blank.Id || got.Username == "" || !got.NeedsProfileCompletion() { t.Fatalf("legacy blank username login: %+v", got) }
}

func TestOAuthProfileRefreshUsesBoundIdentity(t *testing.T) {
	defer setupGroupDB(t)()
	old := Config
	Config = &config.Config{}
	defer func(){ Config = old }()
	if err := DB.AutoMigrate(&model.UserThird{}); err != nil { t.Fatal(err) }
	yes, no := true, false
	provider := &model.Oauth{Op:"profile-test",OauthType:model.OauthTypeOidc,AutoRegister:&yes}
	if err := DB.Create(provider).Error; err != nil { t.Fatal(err) }
	us := &UserService{}
	err, first := us.RegisterByOauth(&model.OauthUser{OpenId:"subject",Email:"user@example.test",VerifiedEmail:true},provider.Op)
	if err != nil || first == nil || first.Username == "" || !first.NeedsProfileCompletion() { t.Fatalf("registration: %+v %v", first, err) }
	if err := DB.Model(provider).Update("auto_register",no).Error; err != nil { t.Fatal(err) }
	err, second := us.RegisterByOauth(&model.OauthUser{OpenId:"subject",Username:"updated",Name:"Real name",Email:"updated@example.test",VerifiedEmail:true,Picture:"https://id.example.test/avatar.png"},provider.Op)
	if err != nil || second == nil || second.Id != first.Id || second.Username != "updated" || second.Nickname != "Real name" || second.Email != "updated@example.test" || second.Avatar!="https://id.example.test/avatar.png" { t.Fatalf("refresh: %+v %v",second,err) }
	occupied := &model.User{Username:"occupied",Email:"occupied@example.test"}
	if err := DB.Create(occupied).Error; err != nil { t.Fatal(err) }
	err, third := us.RegisterByOauth(&model.OauthUser{OpenId:"subject",Username:"occupied",Email:"occupied@example.test",VerifiedEmail:true},provider.Op)
	if err != nil || third == nil || third.Id != first.Id || third.Username != "updated" || third.Nickname != "Real name" || third.Email!="updated@example.test" { t.Fatalf("collision: %+v %v",third,err) }
}

func TestLDAPProfileRefreshKeepsExistingAccount(t *testing.T) {
	defer setupGroupDB(t)()
	cfg := &config.Ldap{Url:"ldaps://directory.example.test",BaseDn:"dc=example,dc=test"}
	svc := &LdapService{}
	old := &model.User{Username:"old-name",Nickname:"Old name",Email:"old@example.test",GroupId:1}
	if err := DB.Create(old).Error; err != nil { t.Fatal(err) }
	first, err := svc.mapToLocalUser(cfg,&LdapUser{Identity:"uuid:stable",Username:"old-name",DisplayName:"First name",Enabled:true})
	if err != nil || first == nil || first.Id != old.Id || first.Nickname != "First name" { t.Fatalf("initial LDAP sync: %+v %v", first, err) }
	second, err := svc.mapToLocalUser(cfg,&LdapUser{Identity:"uuid:stable",Username:"new-name",DisplayName:"Real name",Email:"new@example.test",Enabled:true})
	if err != nil || second == nil || second.Id != old.Id || second.Username != "new-name" || second.Nickname != "Real name" || second.Email != "new@example.test" { t.Fatalf("LDAP rename: %+v %v",second,err) }
	if _, err := svc.mapToLocalUser(cfg,&LdapUser{Identity:"uuid:different",Username:"new-name",Enabled:true}); err == nil { t.Fatal("mismatched LDAP identity reused account") }
}

func TestLDAPEmailOnlyAccountCanCompleteProfileAndSignInAgain(t *testing.T) {
	defer setupGroupDB(t)()
	previous := Config
	Config = &config.Config{}
	defer func(){ Config = previous }()
	cfg := &config.Ldap{Url:"ldaps://directory.example.test",BaseDn:"dc=example,dc=test"}
	svc := &LdapService{}
	profile := &LdapUser{Identity:"uuid:email-only",Email:"directory@example.test",Enabled:true}
	first,err := svc.mapToLocalUser(cfg,profile)
	if err != nil || first == nil || !first.NeedsProfileCompletion() { t.Fatalf("LDAP email-only account: %+v %v",first,err) }
	if _,err := (&UserService{}).UpdateOwnProfile(first.Id,"directory-user",""); err != nil { t.Fatal(err) }
	second,err := svc.mapToLocalUser(cfg,profile)
	if err != nil || second == nil || second.Id != first.Id || second.Username != "directory-user" || second.NeedsProfileCompletion() { t.Fatalf("LDAP login after completion: %+v %v",second,err) }
}

func TestExternalEmailRefreshPreservesVerificationAndUploadedAvatar(t *testing.T) {
	defer setupGroupDB(t)()
	old := Config
	Config = &config.Config{}
	defer func(){Config=old}()
	if err:=DB.AutoMigrate(&model.UserThird{},&model.EmailLoginSetting{},&model.EmailCodeChallenge{},&model.PasswordResetToken{},&model.TOTPLoginChallenge{});err!=nil{t.Fatal(err)}
	yes:=true
	provider:=&model.Oauth{Op:"email-profile",OauthType:model.OauthTypeOidc,AutoRegister:&yes}
	if err:=DB.Create(provider).Error;err!=nil{t.Fatal(err)}
	us:=&UserService{}
	err,user:=us.RegisterByOauth(&model.OauthUser{OpenId:"subject",Username:"member",Email:"old@example.test",VerifiedEmail:true},provider.Op)
	if err!=nil||user==nil{t.Fatalf("register: %v",err)}
	if err:=DB.Model(&model.EmailLoginSetting{}).Where("user_id = ?",user.Id).Update("enabled",true).Error;err!=nil{t.Fatal(err)}
	avatar:="/avatar/"+strconv.FormatUint(uint64(user.Id),10)+"/"+strings.Repeat("a",48)+".webp"
	if err:=DB.Model(user).Update("avatar",avatar).Error;err!=nil{t.Fatal(err)}
	err,updated:=us.RegisterByOauth(&model.OauthUser{OpenId:"subject",Username:"member",Email:"NEW@example.test",VerifiedEmail:true,Picture:"https://id.example.test/new.png"},provider.Op)
	if err!=nil||updated==nil||updated.Id!=user.Id||updated.Email!="new@example.test"||updated.Avatar!=avatar{t.Fatalf("profile refresh: %+v %v",updated,err)}
	if enabled,err:=EmailLoginEnabled(user.Id,updated.Email);err!=nil||!enabled{t.Fatalf("email login factor lost: %v %v",enabled,err)}
	err,updated=us.RegisterByOauth(&model.OauthUser{OpenId:"subject",Username:"member",Email:"unverified@example.test"},provider.Op)
	if err!=nil||updated.Email!="new@example.test"{t.Fatalf("unverified email was adopted: %+v %v",updated,err)}
	var binding model.UserThird
	if err:=DB.Where("op = ? AND open_id = ?",provider.Op,"subject").First(&binding).Error;err!=nil||binding.Email!="new@example.test"||!binding.VerifiedEmail{t.Fatalf("provider email was not synchronized: %+v %v",binding,err)}
}
