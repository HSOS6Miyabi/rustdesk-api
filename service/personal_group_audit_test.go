package service

import (
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

func TestOwnedGroupPermissionsAndMembership(t *testing.T) {
	cleanup := setupGroupDB(t)
	defer cleanup()
	users := seedGroups(t)
	owner := users["member"]
	other := users["other"]
	administrator := users["admin"]
	groups := AllService.GroupService

	created, err := groups.CreateOwnedGroup(owner.Id, "我的小组", model.GroupTypeAnchor)
	if err != nil { t.Fatal(err) }
	if created.OwnerUserId != owner.Id { t.Fatalf("incorrect owner: %d", created.OwnerUserId) }
	entries, err := groups.OwnedGroupMembers(owner.Id, created.Id)
	if err != nil || !includeID(entries, owner.Id) { t.Fatalf("owner membership: %v %v", entries, err) }

	if _, err := groups.OwnedGroup(other.Id, created.Id); err == nil { t.Fatal("another user accessed the group") }
	if err := groups.UpdateOwnedGroup(other.Id, created.Id, "changed", model.GroupTypeShare); err == nil { t.Fatal("unauthorized update") }
	if err := groups.DeleteOwnedGroup(other.Id, created.Id); err == nil { t.Fatal("unauthorized deletion") }
	if err := groups.ChangeOwnedMembers(other.Id, created.Id, []uint{other.Id}, "add"); err == nil { t.Fatal("unauthorized member change") }
	if err := groups.ChangeOwnedAnchors(other.Id, created.Id, []uint{other.Id}); err == nil { t.Fatal("unauthorized public member change") }
	if err := groups.ChangeOwnedMembers(owner.Id, created.Id, []uint{administrator.Id}, "add"); err == nil { t.Fatal("group owner enrolled an administrator") }

	if err := groups.ChangeOwnedMembers(owner.Id, created.Id, []uint{other.Id}, "add"); err != nil { t.Fatal(err) }
	members, err := groups.OwnedGroupMembers(owner.Id, created.Id)
	if err != nil || !includeID(members, other.Id) { t.Fatalf("member addition: %v %v", members, err) }

	if err := groups.ChangeOwnedAnchors(owner.Id, created.Id, []uint{administrator.Id}); err == nil { t.Fatal("owner published a nonmember administrator") }
	if err := groups.ChangeOwnedAnchors(owner.Id, created.Id, []uint{other.Id}); err != nil { t.Fatal(err) }
	anchors, err := groups.OwnedGroupAnchors(owner.Id, created.Id)
	if err != nil || !includeID(anchors, other.Id) { t.Fatalf("anchor addition: %v %v", anchors, err) }

	if err := groups.ChangeOwnedMembers(owner.Id, created.Id, []uint{}, "replace"); err != nil { t.Fatal(err) }
	members, err = groups.OwnedGroupMembers(owner.Id, created.Id)
	if err != nil || len(members) != 1 || members[0] != owner.Id { t.Fatalf("owner lost membership: %v %v", members, err) }
	if err := groups.DeleteOwnedGroup(owner.Id, created.Id); err != nil { t.Fatal(err) }
	if _, err := groups.OwnedGroup(owner.Id, created.Id); err == nil { t.Fatal("deleted group was returned") }
}

func TestAuditParticipationAndOutOfOrderConnectionUpdates(t *testing.T) {
	cleanup := setupGroupDB(t)
	defer cleanup()
	if err := DB.AutoMigrate(&model.AuditConn{}, &model.AuditFile{}); err != nil { t.Fatal(err) }
	users := seedGroups(t)
	sourceUser, targetUser, stranger := users["member"], users["other"], users["contact"]
	AllService.AuditService = &AuditService{}
	source := &model.Peer{Id: "source-device", Hostname: "Source PC", UserId: sourceUser.Id}
	target := &model.Peer{Id: "target-device", Hostname: "Target PC", UserId: targetUser.Id}
	if err := DB.Create(source).Error; err != nil { t.Fatal(err) }
	if err := DB.Create(target).Error; err != nil { t.Fatal(err) }
	audit := AllService.AuditService

	// The destination reports a session start before the source peer ID arrives.
	if err := audit.SaveAuditConnection(&model.AuditConn{Action: "new", PeerId: "target-device", ConnId: 78}); err != nil { t.Fatal(err) }
	if err := audit.SaveAuditConnection(&model.AuditConn{PeerId: "target-device", ConnId: 78,
		FromPeer: "source-device", FromName: "Remote Operator", SessionId: "session-78"}); err != nil { t.Fatal(err) }
	if err := audit.SaveAuditConnection(&model.AuditConn{Action: "close", PeerId: "target-device", ConnId: 78}); err != nil { t.Fatal(err) }

	var saved []model.AuditConn
	if err := DB.Find(&saved).Error; err != nil { t.Fatal(err) }
	if len(saved) != 1 { t.Fatalf("expected one merged connection, got %d", len(saved)) }
	row := saved[0]
	if row.FromPeer != source.Id || row.PeerId != target.Id || row.FromUserId != sourceUser.Id || row.ToUserId != targetUser.Id {
		t.Fatalf("both participants were not saved: %+v", row)
	}
	if row.FromAccount != sourceUser.Username || row.ToAccount != targetUser.Username ||
		row.FromDeviceName != source.Hostname || row.ToDeviceName != target.Hostname {
		t.Fatalf("account or device names were not saved: %+v", row)
	}
	if row.FromName != "Remote Operator" || row.CloseTime == 0 { t.Fatalf("follow-up information lost: %+v", row) }

	outgoing, err := audit.OwnConnections(sourceUser.Id, 1, 20)
	if err != nil || outgoing.Total != 1 || outgoing.AuditConns[0].Direction != "outgoing" {
		t.Fatalf("outgoing records: %+v %v", outgoing, err)
	}
	incoming, err := audit.OwnConnections(targetUser.Id, 1, 20)
	if err != nil || incoming.Total != 1 || incoming.AuditConns[0].Direction != "incoming" {
		t.Fatalf("incoming records: %+v %v", incoming, err)
	}
	private, err := audit.OwnConnections(stranger.Id, 1, 20)
	if err != nil || private.Total != 0 { t.Fatalf("unrelated user could read connection logs: %+v %v", private, err) }

	file := &model.AuditFile{PeerId: "target-device", FromPeer: "source-device", Path: "/shared/document.pdf"}
	if err := audit.SaveAuditFile(file); err != nil { t.Fatal(err) }
	for _, test := range []struct{ user uint; expected string }{
		{sourceUser.Id, "outgoing"}, {targetUser.Id, "incoming"},
	} {
		list, err := audit.OwnFiles(test.user, 1, 20)
		if err != nil || list.Total != 1 || list.AuditFiles[0].Direction != test.expected {
			t.Fatalf("file audit (%d): %+v %v", test.user, list, err)
		}
	}
	privateFiles, err := audit.OwnFiles(stranger.Id, 1, 20)
	if err != nil || privateFiles.Total != 0 { t.Fatalf("unrelated user could read file logs: %+v %v", privateFiles, err) }

	// Device ownership changes do not erase the original session participants.
	if err := DB.Model(target).Update("user_id", stranger.Id).Error; err != nil { t.Fatal(err) }
	previous, err := audit.OwnConnections(targetUser.Id, 1, 20)
	if err != nil || previous.Total != 1 || previous.AuditConns[0].ToAccount != targetUser.Username {
		t.Fatalf("historical ownership was lost: %+v %v", previous, err)
	}
	// The device's new owner must not see records from an earlier ownership period.
	newOwnerHistory, err := audit.OwnConnections(stranger.Id, 1, 20)
	if err != nil || newOwnerHistory.Total != 0 {
		t.Fatalf("device transfer exposed the former owner's connection history: %+v %v", newOwnerHistory, err)
	}
	newOwnerFiles, err := audit.OwnFiles(stranger.Id, 1, 20)
	if err != nil || newOwnerFiles.Total != 0 {
		t.Fatalf("device transfer exposed the former owner's file history: %+v %v", newOwnerFiles, err)
	}
}

func TestAuditRecordWithoutStoredOwnerUsesRegisteredDevice(t *testing.T) {
	cleanup := setupGroupDB(t)
	defer cleanup()
	if err := DB.AutoMigrate(&model.AuditConn{}, &model.AuditFile{}); err != nil { t.Fatal(err) }
	users := seedGroups(t)
	AllService.AuditService = &AuditService{}
	device := &model.Peer{Id: "historical-target", Hostname: "Old target", UserId: users["member"].Id}
	if err := DB.Create(device).Error; err != nil { t.Fatal(err) }
	if err := DB.Create(&model.AuditConn{PeerId: device.Id, ConnId: 1, FromPeer: "unregistered-external"}).Error; err != nil {
		t.Fatal(err)
	}
	history, err := AllService.AuditService.OwnConnections(users["member"].Id, 1, 20)
	if err != nil || history.Total != 1 || history.AuditConns[0].ToAccount != users["member"].Username {
		t.Fatalf("legacy audit record should be visible with recovered name: %+v %v", history, err)
	}
}


func TestOwnedGroupCannotRemoveAdministratorMembership(t *testing.T) {
	cleanup := setupGroupDB(t)
	defer cleanup()
	users := seedGroups(t)
	owner, adminUser := users["member"], users["admin"]
	svc := AllService.GroupService
	group, err := svc.CreateOwnedGroup(owner.Id, "protected", model.GroupTypeShare)
	if err != nil { t.Fatal(err) }
	// An administrator may belong to this group through the global admin interface.
	if err := svc.ChangeMembers(group.Id, []uint{adminUser.Id}, "add"); err != nil { t.Fatal(err) }
	if err := svc.ChangeOwnedMembers(owner.Id, group.Id, []uint{adminUser.Id}, "remove"); err == nil {
		t.Fatal("ordinary group owner removed administrator")
	}
	if err := svc.ChangeOwnedMembers(owner.Id, group.Id, []uint{owner.Id}, "replace"); err == nil {
		t.Fatal("ordinary group owner removed administrator by replacing all members")
	}
	after, err := svc.MemberIds(group.Id)
	if err != nil || !includeID(after, adminUser.Id) { t.Fatalf("administrator membership changed: %v %v", after, err) }

	// Retaining an existing administrator must not prevent changes to other members.
	other := users["other"]
	if err := svc.ChangeOwnedMembers(owner.Id, group.Id, []uint{adminUser.Id, other.Id}, "replace"); err != nil {
		t.Fatal(err)
	}
	after, err = svc.MemberIds(group.Id)
	if err != nil || len(after) != 3 || !includeID(after, owner.Id) || !includeID(after, adminUser.Id) || !includeID(after, other.Id) {
		t.Fatalf("incorrect replacement: %v %v", after, err)
	}
	if err := svc.DeleteOwnedGroup(owner.Id, group.Id); err == nil {
		t.Fatal("ordinary group owner deleted a group with an administrator member")
	}
	after, err = svc.MemberIds(group.Id)
	if err != nil || len(after) != 3 || !includeID(after, adminUser.Id) {
		t.Fatalf("group changed after rejected deletion: %v %v", after, err)
	}
	if err := svc.ChangeMembers(group.Id, []uint{adminUser.Id}, "remove"); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteOwnedGroup(owner.Id, group.Id); err != nil {
		t.Fatal(err)
	}

	// An administrator owning their own group may retain their own membership.
	adminGroup, err := svc.CreateOwnedGroup(adminUser.Id, "admin-owned", model.GroupTypeAnchor)
	if err != nil { t.Fatal(err) }
	if err := svc.ChangeOwnedMembers(adminUser.Id, adminGroup.Id, []uint{owner.Id}, "replace"); err != nil {
		t.Fatal(err)
	}
	members, err := svc.MemberIds(adminGroup.Id)
	if err != nil || !includeID(members, adminUser.Id) || !includeID(members, owner.Id) {
		t.Fatalf("administrator owner membership: %v %v", members, err)
	}
}

func TestPersonalGroupReadsIncludePrimaryAndAdditionalMembership(t *testing.T) {
	cleanup := setupGroupDB(t)
	defer cleanup()
	users := seedGroups(t)
	svc := AllService.GroupService
	member, other, stranger := users["member"], users["other"], users["contact"]
	owned, err := svc.CreateOwnedGroup(member.Id, "Owned", model.GroupTypeShare)
	if err != nil {
		t.Fatal(err)
	}
	joined, err := svc.CreateOwnedGroup(other.Id, "Joined", model.GroupTypeShare)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ChangeOwnedMembers(other.Id, joined.Id, []uint{member.Id}, "add"); err != nil {
		t.Fatal(err)
	}
	list, err := svc.PersonalGroupsWithError(member.Id, 1, 100)
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 3 || len(list.Groups) != 3 {
		t.Fatalf("personal groups: %+v", list)
	}
	found := map[uint]bool{}
	for _, group := range list.Groups {
		found[group.Id] = true
	}
	if !found[member.GroupId] || !found[owned.Id] || !found[joined.Id] {
		t.Fatalf("missing groups: %v", found)
	}
	for _, groupId := range []uint{member.GroupId, owned.Id, joined.Id} {
		if _, err := svc.PersonalGroup(member.Id, groupId); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := svc.PersonalGroupMembers(member.Id, joined.Id)
	if err != nil || !includeID(ids, member.Id) || !includeID(ids, other.Id) {
		t.Fatalf("joined group roster: %v %v", ids, err)
	}
	if _, err := svc.PersonalGroupMembers(stranger.Id, joined.Id); err == nil {
		t.Fatal("unrelated user read group roster")
	}
	if _, err := svc.PersonalGroupMembers(0, joined.Id); err == nil {
		t.Fatal("anonymous user read group roster")
	}
	if _, err := svc.PersonalGroup(stranger.Id, joined.Id); err == nil {
		t.Fatal("unrelated user read group details")
	}
	if err := svc.UpdateOwnedGroup(member.Id, joined.Id, "Renamed", model.GroupTypeShare); err == nil {
		t.Fatal("member modified group")
	}
	if err := svc.DeleteOwnedGroup(member.Id, joined.Id); err == nil {
		t.Fatal("member deleted group")
	}
	if err := svc.ChangeOwnedMembers(member.Id, joined.Id, []uint{stranger.Id}, "add"); err == nil {
		t.Fatal("member changed membership")
	}
	if err := svc.ChangeOwnedMembers(other.Id, joined.Id, []uint{member.Id}, "remove"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PersonalGroupMembers(member.Id, joined.Id); err == nil {
		t.Fatal("former member read group roster")
	}
	if err := svc.ReplaceAnchors(member.GroupId, []uint{users["anchor"].Id}); err != nil {
		t.Fatal(err)
	}
	anchors, err := svc.PersonalGroupAnchors(member.Id, member.GroupId)
	if err != nil || !includeID(anchors, users["anchor"].Id) {
		t.Fatalf("joined anchor group: %v %v", anchors, err)
	}
	if _, err := svc.PersonalGroupAnchors(stranger.Id, member.GroupId); err == nil {
		t.Fatal("unrelated user read public members")
	}
	if err := svc.ChangeOwnedAnchors(member.Id, member.GroupId, []uint{member.Id}); err == nil {
		t.Fatal("member modified public members")
	}
}
