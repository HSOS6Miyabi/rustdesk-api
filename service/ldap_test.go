package service

import (
	"errors"
	"testing"

	"github.com/go-ldap/ldap/v3"
	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

func TestLDAPSearchEscapesAssertionValuesAndPreservesBaseDN(t *testing.T) {
	svc := &LdapService{}
	cfg := &config.Ldap{BaseDn: "dc=example,dc=test"}
	raw := "name*)(uid=*)\\"
	filter := svc.filterField("uid", raw)
	if filter != "(uid="+ldap.EscapeFilter(raw)+")" {
		t.Fatalf("incorrect LDAP assertion: %s", filter)
	}
	if _, err := ldap.CompileFilter(filter); err != nil {
		t.Fatal(err)
	}
	request := svc.buildUserSearchRequest(cfg, filter)
	if request.BaseDN != cfg.BaseDn || request.SizeLimit != 2 || request.TimeLimit != ldapSearchTimeLimit ||
		request.Filter != "(&(cn=*)"+filter+")" {
		t.Fatalf("invalid user search: %+v", request)
	}
	cfg.User.BaseDn, cfg.User.Username = "ou=people,dc=example,dc=test", "sAMAccountName"
	cfg.User.Filter = "(objectClass=person)"
	request = svc.buildUserSearchRequest(cfg, svc.filterField(svc.fieldUsername(cfg), raw))
	if request.BaseDN != cfg.User.BaseDn || request.Filter != "(&(objectClass=person)(sAMAccountName="+ldap.EscapeFilter(raw)+"))" {
		t.Fatalf("custom LDAP attributes ignored: %+v", request)
	}
	group := "cn=Support (East),ou=Groups,dc=example,dc=test"
	dn := "cn=Member,ou=People,dc=example,dc=test"
	g := svc.buildGroupSearchRequest(group, dn)
	if g.BaseDN != group || g.Scope != ldap.ScopeBaseObject || g.SizeLimit != 1 || g.Filter != "(member="+ldap.EscapeFilter(dn)+")" {
		t.Fatalf("invalid group search: %+v", g)
	}
}

func TestLDAPAccountAttributesAndConnectionValidation(t *testing.T) {
	svc := &LdapService{}
	cfg := &config.Ldap{}
	entry := ldap.NewEntry("uid=test,dc=example,dc=test", map[string][]string{
		"uid":{"test"}, "mail":{"test@example.test"}, "givenName":{"Test"},
		"memberOf":{"cn=Admins,dc=example,dc=test"}, "userAccountControl":{"512"},
	})
	user := svc.userResultToLdapUser(cfg, entry)
	if !user.Enabled || user.Username != "test" || user.Name() != "Test" {
		t.Fatalf("incorrect attribute mapping: %+v", user)
	}
	cfg.User.AdminGroup = "CN=ADMINS,DC=EXAMPLE,DC=TEST"
	if !svc.isUserAdmin(cfg, user) { t.Fatal("admin membership was not recognized") }
	cfg.User.EnableAttr = "userAccountControl"
	cfg.User.EnableAttrValue = "unused"
	for _, item := range []struct{value string; enabled bool}{
		{"512", true}, {"514", false}, {"invalid", false}, {"-4", false},
	} {
		user.EnableAttrValue = item.value
		if svc.isUserEnabled(cfg, user) != item.enabled { t.Fatalf("account status %s", item.value) }
	}
	cfg.User.EnableAttr, cfg.User.EnableAttrValue = "active", "yes"
	user.EnableAttrValue = "yes"
	if !svc.isUserEnabled(cfg, user) { t.Fatal("custom enabled value was rejected") }
	user.EnableAttrValue = "no"
	if svc.isUserEnabled(cfg, user) { t.Fatal("custom disabled value was accepted") }
	if _, err := svc.Authenticate("test", ""); !errors.Is(err, ErrLdapPasswordNotMatch) { t.Fatalf("empty password: %v", err) }
	if _, err := svc.connectAndBind(&config.Ldap{Url:"https://example.test"}, "test", "password"); !errors.Is(err, ErrUrlParseFailed) {
		t.Fatalf("invalid scheme: %v", err)
	}
	if _, err := svc.connectAndBind(&config.Ldap{Url:"ldaps://example.test", TlsCaFile:t.TempDir()+"/missing.pem"}, "test", "password"); !errors.Is(err, ErrFileReadFailed) {
		t.Fatalf("missing CA: %v", err)
	}
	if _, err := svc.connectAndBind(&config.Ldap{}, "test", ""); !errors.Is(err, ErrLdapBindFailed) { t.Fatalf("empty bind password: %v", err) }
}

func TestLDAPSyncFailureDoesNotReturnOldPrivileges(t *testing.T) {
	defer setupGroupDB(t)()
	admin := true
	account := &model.User{Username:"ldap-account", IsAdmin:&admin, Status:model.COMMON_STATUS_ENABLE}
	if err := DB.Create(account).Error; err != nil { t.Fatal(err) }
	cfg := &config.Ldap{User:config.LdapUser{Sync:true}}
	svc := &LdapService{}
	// The last local administrator cannot be demoted. LDAP authentication must
	// not continue with that account's previous privileges.
	user, err := svc.mapToLocalUser(cfg, &LdapUser{Username:account.Username, Enabled:true})
	if err == nil || user != nil { t.Fatalf("sync returned old privileges: %+v %v", user, err) }
	if err := DB.Migrator().DropTable(&model.User{}); err != nil { t.Fatal(err) }
	if _, err := svc.mapToLocalUser(cfg, &LdapUser{Username:"missing", Enabled:true}); err == nil || errors.Is(err, ErrLdapCreateUserFailed) || errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("database failure was interpreted as new account: %v", err)
	}
}
