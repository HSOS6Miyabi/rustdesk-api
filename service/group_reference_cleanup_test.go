package service

import (
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

func TestGroupDeletionUpdatesOAuthEnrollmentAndSharing(t *testing.T) {
	defer setupGroupDB(t)()
	u := seedGroups(t)
	if err := DB.AutoMigrate(&model.AddressBookCollectionRule{}); err != nil {
		t.Fatal(err)
	}
	provider := &model.Oauth{Op: "team-sso", OauthType: "oidc", AutoGroupIds: "2,3"}
	if err := DB.Create(provider).Error; err != nil {
		t.Fatal(err)
	}
	for _, typ := range []int{model.ShareAddressBookRuleTypeGroup, model.ShareAddressBookRuleTypePersonal} {
		if err := DB.Create(&model.AddressBookCollectionRule{Type: typ, ToId: 2, Rule: 1, CollectionId: 7}).Error; err != nil {
			t.Fatal(err)
		}
	}
	gs := &GroupService{}
	if err := gs.Delete(&model.Group{IdModel: model.IdModel{Id: 2}}); err != nil {
		t.Fatal(err)
	}
	if err := DB.First(provider, provider.Id).Error; err != nil || provider.AutoGroupIds != "3" {
		t.Fatalf("provider groups = %q, err = %v", provider.AutoGroupIds, err)
	}
	var rules []model.AddressBookCollectionRule
	if err := DB.Find(&rules).Error; err != nil || len(rules) != 1 || rules[0].Type != model.ShareAddressBookRuleTypePersonal {
		t.Fatalf("remaining grants = %+v, err = %v", rules, err)
	}
	// Older installations may still have a deleted group in a provider configuration.
	if err := DB.Model(provider).Update("auto_group_ids", "2,3").Error; err != nil {
		t.Fatal(err)
	}
	viewer := u["contact"]
	if err := gs.AutoJoinOAuthGroups(viewer.Id, provider.Op); err != nil {
		t.Fatal(err)
	}
	ids, err := gs.GroupIdsForUser(viewer)
	if err != nil || includeID(ids, 2) || !includeID(ids, 3) {
		t.Fatalf("memberships = %v, err = %v", ids, err)
	}
}

func TestDefaultPrimaryGroupCannotBeRemoved(t *testing.T) {
	defer setupGroupDB(t)()
	u := seedGroups(t)
	gs := &GroupService{}
	primary, secondary := u["contact"].Id, u["member"].Id
	if err := gs.ChangeMembers(1, []uint{secondary}, "add"); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"remove", "replace"} {
		var ids []uint
		if action == "remove" {
			ids = []uint{primary, secondary}
		}
		if err := gs.ChangeMembers(1, ids, action); err == nil {
			t.Fatalf("%s accepted removal of a default primary membership", action)
		}
		members, err := gs.MemberIds(1)
		if err != nil || !includeID(members, primary) || !includeID(members, secondary) {
			t.Fatalf("%s changed membership on failure: %v, %v", action, members, err)
		}
	}
	if err := gs.ChangeMembers(1, []uint{secondary}, "remove"); err != nil {
		t.Fatal(err)
	}
	members, err := gs.MemberIds(1)
	if err != nil || includeID(members, secondary) || !includeID(members, primary) {
		t.Fatalf("default group members = %v, err = %v", members, err)
	}
}
