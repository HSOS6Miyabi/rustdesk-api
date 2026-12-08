package service

import (
	"fmt"
	"strings"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

func TestPasskeyRegistrationCommitChecks(t *testing.T){
	defer setupGroupDB(t)()
	if err:=DB.AutoMigrate(&model.UserPasskey{},&model.UserPasskeyHandle{});err!=nil{t.Fatal(err)}
	users:=seedGroups(t)
	user:=users["member"]
	handle,err:=passkeyHandleForUser(user.Id,true)
	if err!=nil{t.Fatal(err)}
	newRecord:=func(id string)*model.UserPasskey{
		return &model.UserPasskey{UserId:user.Id,CredentialID:id,CredentialDigest:passkeyDigest(id),CredentialJSON:"{}",RPID:"desk.example.test",Name:id}
	}
	if err:=savePasskeyRegistration(newRecord("wrong-handle"),[]byte("another account"));err==nil{t.Fatal("incorrect account handle accepted")}
	if err:=savePasskeyRegistration(newRecord("first"),handle);err!=nil{t.Fatal(err)}
	if err:=savePasskeyRegistration(newRecord("first"),handle);err==nil{t.Fatal("duplicate credential accepted")}
	for i:=1;i<maxPasskeysPerAccount;i++{
		if err:=savePasskeyRegistration(newRecord(fmt.Sprintf("credential-%d",i)),handle);err!=nil{t.Fatal(err)}
	}
	if err:=savePasskeyRegistration(newRecord("overflow"),handle);err==nil||!strings.Contains(err.Error(),"25"){t.Fatalf("registration limit not enforced: %v",err)}
	var count int64
	if err:=DB.Model(&model.UserPasskey{}).Where("user_id = ?",user.Id).Count(&count).Error;err!=nil||count!=maxPasskeysPerAccount{t.Fatalf("wrong credential count: %d %v",count,err)}
	if err:=DB.Where("user_id = ?",user.Id).Delete(&model.UserPasskey{}).Error;err!=nil{t.Fatal(err)}
	if err:=DB.Model(user).Update("status",model.COMMON_STATUS_DISABLED).Error;err!=nil{t.Fatal(err)}
	if err:=savePasskeyRegistration(newRecord("disabled"),handle);err==nil{t.Fatal("disabled account accepted")}
	if err:=DB.Delete(user).Error;err!=nil{t.Fatal(err)}
	if err:=savePasskeyRegistration(newRecord("deleted"),handle);err==nil{t.Fatal("deleted account accepted")}
}
