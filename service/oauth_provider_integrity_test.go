package service

import (
	"errors"
	"reflect"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

func TestOAuthProviderIdentityLifecycle(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.UserThird{}); err != nil { t.Fatal(err) }
	users := seedGroups(t)
	s := &OauthService{}
	first := &model.Oauth{Op:" company ",OauthType:" oidc ",Issuer:" https://id.example.test ",ClientId:"app"}
	second := &model.Oauth{Op:"other",OauthType:"oidc",Issuer:"https://other.example.test",ClientId:"app"}
	if err:=s.Create(first);err!=nil{t.Fatal(err)}
	if first.Op!="company"||first.Issuer!="https://id.example.test"||first.OauthType!="oidc"{t.Fatalf("provider was not normalized: %+v",first)}
	if err:=s.Create(second);err!=nil{t.Fatal(err)}
	if err:=s.Create(&model.Oauth{Op:"company",OauthType:"oidc"});err==nil{t.Fatal("duplicate provider was created")}
	if err:=s.Create(&model.Oauth{Op:"webauth",OauthType:"oidc"});err==nil{t.Fatal("reserved identifier was accepted")}
	if err:=s.Create(&model.Oauth{Op:"bad",OauthType:"oidc",PkceMethod:"invalid"});err==nil{t.Fatal("invalid PKCE method accepted")}
	changed:=*second
	changed.Op=first.Op
	if err:=s.Update(&changed);err==nil{t.Fatal("duplicate provider identifier was accepted")}
	if err:=s.BindOauthUser(users["member"].Id,&model.OauthUser{OpenId:"subject"},first.Op);err!=nil{t.Fatal(err)}
	if err:=s.BindOauthUser(users["other"].Id,&model.OauthUser{OpenId:"other-subject"},second.Op);err!=nil{t.Fatal(err)}
	for _, change:=range []func(*model.Oauth){
		func(p *model.Oauth){p.Op="renamed"},
		func(p *model.Oauth){p.Issuer="https://changed.example.test"},
		func(p *model.Oauth){p.ClientId="changed"},
		func(p *model.Oauth){p.OauthType="github"},
	}{
		changed=*first
		change(&changed)
		if err:=s.Update(&changed);err==nil{t.Fatal("bound provider identity was changed")}
	}
	first.DisplayName="New label"
	first.ClientSecret="rotated secret"
	if err:=s.Update(first);err!=nil{t.Fatal(err)}
	if s.InfoByOp("company").DisplayName!="New label"{t.Fatal("label change was not saved")}
	if err:=s.Delete(first);err!=nil{t.Fatal(err)}
	if s.InfoByOp("company").Id!=0||s.UserThirdInfo("company","subject").Id!=0{t.Fatal("deleted provider or binding survived")}
	if s.UserThirdInfo("other","other-subject").Id==0{t.Fatal("unrelated binding was removed")}
	if err:=s.Delete(first);err==nil{t.Fatal("deleted provider was deleted again")}
}

func TestOAuthProviderAmbiguityAndRollback(t *testing.T){
	defer setupGroupDB(t)()
	if err:=DB.AutoMigrate(&model.UserThird{});err!=nil{t.Fatal(err)}
	s:=&OauthService{}
	row:=&model.Oauth{Op:"company",OauthType:"oidc"}
	if err:=DB.Create(row).Error;err!=nil{t.Fatal(err)}
	if err:=DB.Create(&model.UserThird{UserId:1,Op:"company",OauthUser:model.OauthUser{OpenId:"subject"}}).Error;err!=nil{t.Fatal(err)}
	duplicate:=&model.Oauth{Op:"company",OauthType:"oidc"}
	if err:=DB.Create(duplicate).Error;err!=nil{t.Fatal(err)}
	if s.InfoByOp("company").Id!=0||s.IsOauthProviderExist("company"){t.Fatal("ambiguous provider was resolved")}
	if err,_,_,_:=s.GetOauthConfig("company");err==nil{t.Fatal("ambiguous provider was accepted for authentication")}
	if err:=s.Delete(row);err==nil{t.Fatal("ambiguous binding was deleted")}
	if err:=DB.Delete(duplicate).Error;err!=nil{t.Fatal(err)}
	name:="test:oauth_provider_delete_failure"
	if err:=DB.Callback().Delete().Before("gorm:delete").Register(name,func(tx *gorm.DB){
		if tx.Statement.Table=="oauths"{tx.AddError(errors.New("injected provider delete failure"))}
	});err!=nil{t.Fatal(err)}
	defer DB.Callback().Delete().Remove(name)
	if err:=s.Delete(row);err==nil{t.Fatal("delete failure was ignored")}
	if s.InfoByOp("company").Id==0||s.UserThirdInfo("company","subject").Id==0{t.Fatal("failed provider deletion removed data")}
}

func TestOAuthProviderListAndScopes(t *testing.T){
	defer setupGroupDB(t)()
	s:=&OauthService{}
	for _,op:=range []string{"z","a"}{
		if err:=s.Create(&model.Oauth{Op:op,OauthType:"oidc"});err!=nil{t.Fatal(err)}
	}
	list,err:=s.ListWithError(0,1,nil,"op","asc")
	if err!=nil||list.Total!=2||list.Page!=1||list.PageSize!=1||len(list.Oauths)!=1||list.Oauths[0].Op!="a"{t.Fatalf("wrong page: %+v %v",list,err)}
	if got:=s.constructScopes(" openid, profile,openid, ,email ");!reflect.DeepEqual(got,[]string{"openid","profile","email"}){t.Fatalf("wrong scopes: %v",got)}
	if got:=s.constructScopes(", ,");!reflect.DeepEqual(got,[]string{"openid","profile","email"}){t.Fatalf("wrong default scopes: %v",got)}
	if err:=DB.Migrator().DropTable(&model.Oauth{});err!=nil{t.Fatal(err)}
	if _,err:=s.ListWithError(1,10,nil);err==nil{t.Fatal("database failure was ignored")}
}

func TestOAuthPendingStateRejectsProviderChanges(t *testing.T){
	defer setupGroupDB(t)()
	if err:=DB.AutoMigrate(&model.UserThird{});err!=nil{t.Fatal(err)}
	users:=seedGroups(t)
	s:=&OauthService{}
	enabled:=true
	p:=&model.Oauth{Op:"company",OauthType:"oidc",Issuer:"https://id.example.test",ClientId:"app",ClientSecret:"secret",AutoRegister:&enabled}
	if err:=s.Create(p);err!=nil{t.Fatal(err)}
	state:=&OauthCacheItem{Op:p.Op,ProviderFingerprint:oauthProviderFingerprint(s.InfoByOp(p.Op))}
	if err:=s.ValidateProviderState(state);err!=nil{t.Fatal(err)}
	p.DisplayName="Changed label"
	if err:=s.Update(p);err!=nil{t.Fatal(err)}
	if err:=s.ValidateProviderState(state);err!=nil{t.Fatal("display name changed provider identity",err)}
	p.ClientSecret="new secret"
	if err:=s.Update(p);err!=nil{t.Fatal(err)}
	if err:=s.ValidateProviderState(state);err==nil{t.Fatal("old authorization accepted after credential change")}
	if err:=s.BindOauthUser(users["member"].Id,&model.OauthUser{OpenId:"old-subject"},p.Op,state.ProviderFingerprint);err==nil{t.Fatal("stale authorization could bind a new identity")}
	err,user:=(&UserService{}).RegisterByOauth(&model.OauthUser{OpenId:"old-subject",Username:"old-user"},p.Op,state.ProviderFingerprint)
	if err==nil||user!=nil{t.Fatal("stale authorization registered a user")}
	state.ProviderFingerprint=oauthProviderFingerprint(s.InfoByOp(p.Op))
	if err:=s.Delete(p);err!=nil{t.Fatal(err)}
	replacement:=&model.Oauth{Op:p.Op,OauthType:p.OauthType,Issuer:p.Issuer,ClientId:p.ClientId,ClientSecret:p.ClientSecret}
	if err:=s.Create(replacement);err!=nil{t.Fatal(err)}
	if err:=s.ValidateProviderState(state);err==nil{t.Fatal("old authorization survived provider replacement")}
}
