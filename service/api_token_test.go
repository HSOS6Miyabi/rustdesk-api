package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

func TestAPITokenIssuancePermissionsAndRevocation(t *testing.T) {
	cleanup:=setupGroupDB(t)
	defer cleanup()
	if err:=DB.AutoMigrate(&model.APIToken{});err!=nil{t.Fatal(err)}
	users:=seedGroups(t)
	u:=users["member"]
	record,raw,err:=IssueAPIToken(u.Id,"Automated device management",[]string{"devices.deploy","devices.assign"},0)
	if err!=nil{t.Fatal(err)}
	if !strings.HasPrefix(raw,"rdapi_")||len(raw)!=49||record.TokenHash==""{
		t.Fatalf("invalid API token format or record: %+v",record)
	}
	if strings.Contains(record.TokenHash,raw) || record.TokenHash==raw{
		t.Fatal("plaintext API token was persisted")
	}
	serialized,err:=json.Marshal(record)
	if err!=nil{t.Fatal(err)}
	if strings.Contains(string(serialized),record.TokenHash)||
		strings.Contains(string(serialized),raw){
		t.Fatal("API token leaked through JSON serialization")
	}
	who,err:=AuthenticateAPIToken(raw,"devices.assign")
	if err!=nil||who.Id!=u.Id{t.Fatalf("authorized token rejected: %v",err)}
	if _,err:=AuthenticateAPIToken(raw,"devices.read");err==nil{
		t.Fatal("token was accepted for an unspecified permission")
	}
	_,restricted,err:=IssueAPIToken(u.Id,"Deployment only",[]string{"devices.deploy"},1)
	if err!=nil{t.Fatal(err)}
	if _,err:=AuthenticateAPIToken(restricted,"devices.assign");err==nil{
		t.Fatal("deployment-only token can assign devices")
	}
	if _,err:=AuthenticateAPIToken(restricted,"devices.deploy");err!=nil{t.Fatal(err)}
	if err:=RevokeAPIToken(record.Id);err!=nil{t.Fatal(err)}
	if _,err:=AuthenticateAPIToken(raw,"devices.deploy");err==nil{
		t.Fatal("revoked token is still accepted")
	}
	var restrictedRow model.APIToken
	if err:=DB.Where("token_hash = ?",apiTokenHash(restricted)).First(&restrictedRow).Error;err!=nil{t.Fatal(err)}
	if err:=DB.Model(&restrictedRow).Update("expires_at",time.Now().Unix()-1).Error;err!=nil{t.Fatal(err)}
	if _,err:=AuthenticateAPIToken(restricted,"devices.deploy");err==nil{
		t.Fatal("expired token is still accepted")
	}
	if _,_,err:=IssueAPIToken(u.Id,"Bad scope",[]string{"users.delete"},0);err==nil{
		t.Fatal("unsupported permission was accepted")
	}
	if _,_,err:=IssueAPIToken(u.Id,"Bad expiry",[]string{"devices.assign"},3651);err==nil{
		t.Fatal("unreasonably long expiry was accepted")
	}
}

func TestAPITokenDisabledAccountCannotUseToken(t *testing.T){
	cleanup:=setupGroupDB(t)
	defer cleanup()
	if err:=DB.AutoMigrate(&model.APIToken{});err!=nil{t.Fatal(err)}
	user:=seedGroups(t)["member"]
	_,raw,err:=IssueAPIToken(user.Id,"Headless deploy",[]string{"devices.deploy"},0)
	if err!=nil{t.Fatal(err)}
	if err:=DB.Model(user).Update("status",model.COMMON_STATUS_DISABLED).Error;err!=nil{t.Fatal(err)}
	if _,err:=AuthenticateAPIToken(raw,"devices.deploy");err==nil{
		t.Fatal("disabled account's API token was accepted")
	}
}

func TestManagedAPITokensProtectAdministratorsAndPrivilegeChanges(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.APIToken{}); err != nil { t.Fatal(err) }
	users := seedGroups(t)
	admin, operator, member := users["admin"], users["member"], users["other"]
	if _, _, err := IssueManagedAPIToken(operator.Id, admin.Id, "administrator key", []string{"devices.assign"}, 0); !errors.Is(err, ErrAPITokenManagementForbidden) {
		t.Fatalf("delegated issuer accepted a protected owner: %v", err)
	}
	if _, _, err := IssueManagedAPIToken(operator.Id, member.Id, "automation key", []string{"devices.manage"}, 0); !errors.Is(err, ErrAPITokenManagementForbidden) {
		t.Fatalf("delegated issuer accepted a privileged scope: %v", err)
	}
	protected, protectedRaw, err := IssueManagedAPIToken(admin.Id, admin.Id, "administrator key", []string{"devices.manage"}, 0)
	if err != nil { t.Fatal(err) }
	if err := RevokeManagedAPIToken(operator.Id, protected.Id); !errors.Is(err, ErrAPITokenManagementForbidden) {
		t.Fatalf("delegated revocation: %v", err)
	}
	if _, err := AuthenticateAPIToken(protectedRaw, "devices.manage"); err != nil { t.Fatal(err) }
	key, raw, err := IssueManagedAPIToken(operator.Id, member.Id, "device key", []string{"devices.assign"}, 0)
	if err != nil { t.Fatal(err) }
	_, stream, err := IssueAPIToken(member.Id, "stream key", []string{"events.read"}, 0)
	if err != nil { t.Fatal(err) }
	promoted := true
	if err := (&UserService{}).Update(&model.User{IdModel:model.IdModel{Id:member.Id},IsAdmin:&promoted}, "is_admin"); err != nil { t.Fatal(err) }
	if _, err := AuthenticateAPIToken(raw, "devices.assign"); err == nil { t.Fatal("previous key gained administrator authority") }
	if _, err := AuthenticateAPIToken(stream, "events.read"); err != nil { t.Fatal(err) }
	var revoked model.APIToken
	if err := DB.First(&revoked, key.Id).Error; err != nil || revoked.RevokedAt == 0 { t.Fatalf("key not revoked: %+v %v", revoked, err) }
	if err := RevokeManagedAPIToken(admin.Id, protected.Id); err != nil { t.Fatal(err) }
	if err := RevokeManagedAPIToken(admin.Id, protected.Id); !errors.Is(err, gorm.ErrRecordNotFound) { t.Fatalf("repeated revocation: %v", err) }
}

func TestExpiredAPITokensDoNotConsumeQuotaAndActiveStreamKeysStayVisible(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.APIToken{}); err != nil { t.Fatal(err) }
	owner := seedGroups(t)["member"]
	active, _, err := IssueAPIToken(owner.Id, "active stream", []string{"events.read"}, 0)
	if err != nil { t.Fatal(err) }
	now := time.Now().Unix()
	history := make([]model.APIToken, 105)
	for i := range history {
		history[i] = model.APIToken{UserId:owner.Id,Name:"expired",TokenHash:fmt.Sprintf("expired-%d",i),Permissions:"events.read",ExpiresAt:now-100}
	}
	if err := DB.CreateInBatches(&history, 50).Error; err != nil { t.Fatal(err) }
	newKey, _, err := IssueAPIToken(owner.Id, "new stream", []string{"events.read"}, 0)
	if err != nil { t.Fatal(err) }
	rows, err := ListPushStreamTokens(owner.Id)
	if err != nil || len(rows) != 100 || rows[0].Id != newKey.Id || rows[1].Id != active.Id {
		t.Fatalf("active keys are missing from list: count %d, error %v",len(rows),err)
	}
	otherKeys := make([]model.APIToken, 98)
	for i := range otherKeys {
		otherKeys[i] = model.APIToken{UserId:owner.Id,Name:"active",TokenHash:fmt.Sprintf("active-%d",i),Permissions:"events.read"}
	}
	if err := DB.CreateInBatches(&otherKeys, 50).Error; err != nil { t.Fatal(err) }
	if _, _, err := IssueAPIToken(owner.Id, "over quota", []string{"events.read"}, 0); err == nil {
		t.Fatal("active key limit was not enforced")
	}
}

func TestAPITokenAuthenticationUsesOnePrivilegeSnapshot(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.APIToken{}); err != nil { t.Fatal(err) }
	owner := seedGroups(t)["member"]
	_, raw, err := IssueAPIToken(owner.Id,"device key",[]string{"devices.assign"},0)
	if err != nil { t.Fatal(err) }
	// Simulate a committed privilege change between a token lookup and any
	// subsequent lookup of its owner.
	promoted := false
	const callback = "test:token_privilege_snapshot"
	if err := DB.Callback().Query().After("gorm:query").Register(callback,func(tx *gorm.DB){
		if promoted || !strings.Contains(tx.Statement.SQL.String(),"api_tokens") { return }
		promoted = true
		yes := true
		if err := (&UserService{}).Update(&model.User{IdModel:model.IdModel{Id:owner.Id},IsAdmin:&yes},"is_admin"); err != nil {
			tx.AddError(err)
		}
	}); err != nil { t.Fatal(err) }
	defer DB.Callback().Query().Remove(callback)
	authenticated,err := AuthenticateAPIToken(raw,"devices.assign")
	if !promoted { t.Fatal("privilege change was not exercised") }
	if err != nil || authenticated == nil || authenticated.Id != owner.Id || (&UserService{}).IsAdmin(authenticated) {
		t.Fatalf("authentication did not retain its original account snapshot: %v (%v)",authenticated,err)
	}
	if _,err := AuthenticateAPIToken(raw,"devices.assign");err==nil {
		t.Fatal("revoked management key was accepted after the privilege change")
	}
}
