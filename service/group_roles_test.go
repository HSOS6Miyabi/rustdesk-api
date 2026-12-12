package service

import (
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestDelegatedGroupAdministratorPermissions(t *testing.T) {
	defer setupGroupDB(t)()
	users := seedGroups(t)
	owner, senior, ordinary, member := users["contact"], users["member"], users["other"], users["anchor"]
	svc := AllService.GroupService
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	denied := func(err error) {
		t.Helper()
		if err == nil {
			t.Fatal("unauthorized group operation succeeded")
		}
	}
	group, err := svc.CreateOwnedGroup(owner.Id, "delegated", model.GroupTypeAnchor)
	must(err)
	other, err := svc.CreateOwnedGroup(owner.Id, "other group", model.GroupTypeShare)
	must(err)
	must(svc.ChangeOwnedMembers(owner.Id, group.Id, []uint{senior.Id, ordinary.Id, member.Id}, "add"))
	denied(svc.UpdateOwnedGroup(member.Id, group.Id, "forbidden", model.GroupTypeShare))
	denied(svc.ChangePersonalGroupRoles(member.Id, group.Id, []GroupRoleChange{{UserId: member.Id, Role: model.GroupRoleSeniorAdmin}}))
	must(svc.ChangePersonalGroupRoles(owner.Id, group.Id, []GroupRoleChange{
		{UserId: senior.Id, Role: model.GroupRoleSeniorAdmin},
		{UserId: ordinary.Id, Role: model.GroupRoleAdmin},
	}))
	for _, tc := range []struct {
		user *model.User
		role int
	}{{owner, model.GroupRoleOwner}, {senior, model.GroupRoleSeniorAdmin}, {ordinary, model.GroupRoleAdmin}, {member, model.GroupRoleMember}} {
		info, err := svc.PersonalGroup(tc.user.Id, group.Id)
		must(err)
		if info.PersonalRole != tc.role {
			t.Fatalf("detail role for %d = %d, want %d", tc.user.Id, info.PersonalRole, tc.role)
		}
		list, err := svc.PersonalGroupsWithError(tc.user.Id, 1, 100)
		must(err)
		found := false
		for _, item := range list.Groups {
			if item.Id == group.Id {
				found = true
				if item.PersonalRole != tc.role {
					t.Fatalf("list role for %d = %d, want %d", tc.user.Id, item.PersonalRole, tc.role)
				}
			}
		}
		if !found {
			t.Fatal("managed group missing from personal group list")
		}
	}
	must(svc.UpdateOwnedGroup(ordinary.Id, group.Id, "renamed by ordinary", model.GroupTypeAnchor))
	must(svc.ChangeOwnedAnchors(ordinary.Id, group.Id, []uint{member.Id}))
	must(svc.ChangeOwnedMembers(ordinary.Id, group.Id, []uint{member.Id}, "remove"))
	must(svc.ChangeOwnedMembers(ordinary.Id, group.Id, []uint{member.Id}, "add"))
	denied(svc.UpdateOwnedGroup(ordinary.Id, other.Id, "outside scope", model.GroupTypeAnchor))
	denied(svc.ChangePersonalGroupRoles(ordinary.Id, group.Id, []GroupRoleChange{{UserId: member.Id, Role: model.GroupRoleAdmin}}))
	denied(svc.ChangeOwnedMembers(ordinary.Id, group.Id, []uint{senior.Id}, "remove"))
	denied(svc.ChangeOwnedMembers(ordinary.Id, group.Id, []uint{ordinary.Id}, "remove"))
	denied(svc.ChangeOwnedMembers(ordinary.Id, group.Id, []uint{member.Id}, "replace"))
	denied(svc.ChangeOwnedMembers(ordinary.Id, group.Id, []uint{owner.Id}, "remove"))
	must(svc.ChangePersonalGroupRoles(senior.Id, group.Id, []GroupRoleChange{{UserId: member.Id, Role: model.GroupRoleSeniorAdmin}}))
	must(svc.ChangeOwnedAnchors(senior.Id, group.Id, []uint{ordinary.Id}))
	denied(svc.ChangePersonalGroupRoles(senior.Id, group.Id, []GroupRoleChange{{UserId: owner.Id, Role: model.GroupRoleMember}}))
	for _, role := range []int{model.GroupRoleMember, model.GroupRoleAdmin} {
		denied(svc.ChangePersonalGroupRoles(senior.Id, group.Id, []GroupRoleChange{{UserId: senior.Id, Role: role}}))
	}
	denied(svc.ChangeOwnedMembers(senior.Id, group.Id, []uint{senior.Id}, "remove"))
	denied(svc.ChangeOwnedMembers(senior.Id, group.Id, []uint{owner.Id}, "remove"))
	denied(svc.ChangeOwnedMembers(senior.Id, group.Id, []uint{ordinary.Id, member.Id}, "replace"))
	denied(svc.ChangePersonalGroupRoles(senior.Id, group.Id, []GroupRoleChange{
		{UserId: ordinary.Id, Role: model.GroupRoleMember},
		{UserId: owner.Id, Role: model.GroupRoleMember},
	}))
	roles, err := svc.GroupMemberRoles(group.Id)
	must(err)
	if roles[ordinary.Id] != model.GroupRoleAdmin || roles[owner.Id] != model.GroupRoleOwner {
		t.Fatalf("failed role update changed existing roles: %v", roles)
	}
	must(svc.ChangePersonalGroupRoles(senior.Id, group.Id, []GroupRoleChange{{UserId: ordinary.Id, Role: model.GroupRoleMember}}))
	denied(svc.UpdateOwnedGroup(ordinary.Id, group.Id, "revoked", model.GroupTypeShare))
	must(svc.ChangeOwnedMembers(senior.Id, group.Id, []uint{member.Id}, "remove"))
	must(svc.ChangeOwnedMembers(senior.Id, group.Id, []uint{member.Id}, "add"))
	roles, err = svc.GroupMemberRoles(group.Id)
	must(err)
	if roles[member.Id] != model.GroupRoleMember {
		t.Fatalf("removed administrator role returned on rejoin: %v", roles)
	}
	must(svc.ChangePersonalGroupRoles(owner.Id, group.Id, []GroupRoleChange{{UserId: senior.Id, Role: model.GroupRoleMember}}))
	denied(svc.DeleteOwnedGroup(senior.Id, group.Id))
	must(svc.ChangePersonalGroupRoles(owner.Id, group.Id, []GroupRoleChange{{UserId: ordinary.Id, Role: model.GroupRoleAdmin}}))
	must(svc.DeleteOwnedGroup(ordinary.Id, group.Id))
	var count int64
	must(DB.Model(&model.GroupMembership{}).Where("group_id = ?", group.Id).Count(&count).Error)
	if count != 0 {
		t.Fatalf("deleted group has %d remaining memberships", count)
	}
}

func TestGroupRolesOnPrimaryAndSystemGroups(t *testing.T) {
	defer setupGroupDB(t)()
	users := seedGroups(t)
	svc := AllService.GroupService
	member := users["member"]
	other := users["other"]
	if err := svc.ChangeGroupRoles(3, []GroupRoleChange{{UserId: member.Id, Role: model.GroupRoleSeniorAdmin}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.ChangePersonalGroupRoles(member.Id, 3, []GroupRoleChange{{UserId: other.Id, Role: model.GroupRoleAdmin}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.ChangeGroupRoles(3, []GroupRoleChange{{UserId: users["contact"].Id, Role: model.GroupRoleAdmin}}); err == nil {
		t.Fatal("nonmember was granted administrator role")
	}
	if err := svc.ChangeMembers(3, []uint{member.Id}, "add"); err != nil {
		t.Fatal(err)
	}
	info, err := svc.PersonalGroup(member.Id, 3)
	if err != nil || info.PersonalRole != model.GroupRoleSeniorAdmin {
		t.Fatalf("duplicate membership add reset role: %+v, %v", info, err)
	}
	if err := svc.ChangeMembers(3, []uint{member.Id}, "remove"); err != nil {
		t.Fatal(err)
	}
	if err := svc.ChangeMembers(3, []uint{member.Id}, "add"); err != nil {
		t.Fatal(err)
	}
	info, err = svc.PersonalGroup(member.Id, 3)
	if err != nil || info.PersonalRole != model.GroupRoleMember {
		t.Fatalf("removed role persisted after rejoin: %+v, %v", info, err)
	}
}

func TestGroupRoleSchemaUpgrade(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:group_role_upgrade?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if err := db.Exec("CREATE TABLE group_memberships (group_id integer NOT NULL, user_id integer NOT NULL, PRIMARY KEY (group_id,user_id))").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO group_memberships (group_id,user_id) VALUES (3,7)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.GroupMembership{}); err != nil {
		t.Fatal(err)
	}
	var membership model.GroupMembership
	if err := db.Where("group_id = ? AND user_id = ?", 3, 7).Take(&membership).Error; err != nil || membership.GroupRole != model.GroupRoleMember {
		t.Fatalf("legacy member role: %+v, %v", membership, err)
	}
}
