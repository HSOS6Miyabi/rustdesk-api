package service

import (
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

func TestDeleteDeviceRetiresLiveStateAndDevicePermissions(t *testing.T) {
	defer setupPushTestDB(t)()
	if err := DB.AutoMigrate(&model.UserToken{}, &model.AccessRule{}, &model.DevicePolicy{}, &model.DevicePolicyAssignment{},
		&model.DeviceActiveConnection{}, &model.DeviceDisconnectRequest{}, &model.DeviceDeployment{}); err != nil {
		t.Fatal(err)
	}
	target := model.Peer{Id: "retired-device", Uuid: "old-uuid", UserId: 1}
	other := model.Peer{Id: "unrelated-device", Uuid: "other-uuid", UserId: 2}
	for _, peer := range []*model.Peer{&target, &other} {
		if err := DB.Create(peer).Error; err != nil { t.Fatal(err) }
	}
	now := time.Now().Unix()
	for _, peer := range []*model.Peer{&target, &other} {
		if _, err := SynchronizeDeviceSessions(peer, []int32{27}); err != nil { t.Fatal(err) }
		for _, entry := range []interface{}{
			&model.AccessRule{Name:"allow",SourceType:"all",TargetType:accessTargetDevice,TargetID:peer.Id,Effect:"allow"},
			&model.ControlRoleAssignment{TargetType:controlTargetDevice,TargetId:peer.Id,RoleId:1},
			&model.DevicePolicyAssignment{DeviceId:peer.Id,PolicyId:1},
			&model.DeviceDisconnectRequest{DeviceId:peer.Id,ConnId:27,RequestedBy:peer.UserId,Status:"pending",ExpiresAt:now+120},
			&model.PushPresence{PeerRowId:peer.RowId,DeviceId:peer.Id,Online:true,LastSeenAt:now},
			&model.UserToken{Token:peer.Id,DeviceId:peer.Id,DeviceUuid:peer.Uuid,UserId:peer.UserId},
		} {
			if err := DB.Create(entry).Error; err != nil { t.Fatal(err) }
		}
	}
	if err := DB.Create(&model.DeviceDeployment{DeviceId:target.Id,Uuid:target.Uuid,OwnerUserId:1,Status:"approved"}).Error; err != nil { t.Fatal(err) }
	if err := DB.Create(&model.DeviceDisconnectRequest{DeviceId:target.Id,ConnId:12,RequestedBy:1,Status:"completed",ExpiresAt:now,CompletedAt:now}).Error; err != nil { t.Fatal(err) }
	if err := (&PeerService{}).Delete(&target); err != nil { t.Fatal(err) }
	for _, table := range []interface{}{&model.AccessRule{},&model.ControlRoleAssignment{},&model.DevicePolicyAssignment{},&model.DeviceActiveConnection{},&model.PushPresence{},&model.UserToken{},&model.DeviceDeployment{}} {
		var count int64
		if err := DB.Model(table).Count(&count).Error; err != nil || count != 1 {
			t.Fatalf("incorrect remaining records for %T: %d %v",table,count,err)
		}
	}
	var pending, expired, completed int64
	for status, count := range map[string]*int64{"pending":&pending,"expired":&expired,"completed":&completed} {
		if err := DB.Model(&model.DeviceDisconnectRequest{}).Where("status = ?",status).Count(count).Error; err != nil { t.Fatal(err) }
	}
	if pending != 1 || expired != 1 || completed != 1 { t.Fatalf("disconnect outcomes: %d %d %d",pending,expired,completed) }
	replacement := model.Peer{Id:target.Id,Uuid:"new-uuid",UserId:3}
	if err := DB.Create(&replacement).Error; err != nil { t.Fatal(err) }
	commands, err := SynchronizeDeviceSessions(&replacement, []int32{27})
	if err != nil || len(commands) != 0 { t.Fatalf("stale disconnect command: %v %v",commands,err) }
	var active int64
	if err := DB.Model(&model.DeviceActiveConnection{}).Where("device_id = ?",replacement.Id).Count(&active).Error; err != nil || active != 1 {
		t.Fatalf("new registration was not recorded: %d %v",active,err)
	}
	if err := processPushHeartbeat(PushEvent{DeviceID:target.Id,PeerRowID:target.RowId,When:time.Now()}); err != nil { t.Fatal(err) }
	var old int64
	if err := DB.Model(&model.PushPresence{}).Where("peer_row_id = ?",target.RowId).Count(&old).Error; err != nil || old != 0 {
		t.Fatalf("retired presence was recreated: %d %v",old,err)
	}
}

func TestDeviceIdentifierValidationAndLegacyDuplicateRemoval(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.UserToken{}, &model.AccessRule{}); err != nil { t.Fatal(err) }
	svc := &PeerService{}
	first := model.Peer{Id:"unique-device",Uuid:"first-uuid",UserId:1}
	if err := svc.Create(&first); err != nil { t.Fatal(err) }
	if err := svc.Create(&model.Peer{Id:"   "}); err == nil { t.Fatal("empty device ID accepted") }
	if err := svc.Create(&model.Peer{Id:" unique-device "}); err == nil { t.Fatal("duplicate device ID accepted") }
	other := model.Peer{Id:"another-device",UserId:2}
	if err := svc.Create(&other); err != nil { t.Fatal(err) }
	if err := svc.UpdateInScope(&model.Peer{RowId:other.RowId,Id:first.Id},AdminRoleAccess{Global:true},"id"); err == nil {
		t.Fatal("existing device ID accepted during edit")
	}
	duplicate := model.Peer{Id:first.Id,Uuid:first.Uuid,UserId:2}
	if err := DB.Create(&duplicate).Error; err != nil { t.Fatal(err) }
	if err := DB.Create(&model.UserToken{Token:"surviving-token",UserId:2,DeviceId:first.Id,DeviceUuid:first.Uuid}).Error; err != nil { t.Fatal(err) }
	if err := DB.Create(&model.ControlRoleAssignment{TargetType:controlTargetDevice,TargetId:first.Id,RoleId:1}).Error; err != nil { t.Fatal(err) }
	if err := svc.DeleteInScope([]uint{first.RowId},AdminRoleAccess{UserIDs:[]uint{1}}); err != nil { t.Fatal(err) }
	for _, table := range []interface{}{&model.UserToken{},&model.ControlRoleAssignment{}} {
		var count int64
		if err := DB.Model(table).Count(&count).Error; err != nil || count != 1 { t.Fatalf("surviving identity lost %T: %d %v",table,count,err) }
	}
}
