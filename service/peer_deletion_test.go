package service

import (
	"errors"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

func TestPeerDeletionPreservesUnboundSessionsAndChecksCurrentOwnership(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.UserToken{}, &model.AccessRule{}); err != nil {
		t.Fatal(err)
	}
	a := model.Peer{Id: "manual", UserId: 1}
	b := model.Peer{Id: "pc", Uuid: "device-b", UserId: 1}
	rule := model.AccessRule{Name: "device grant", SourceType: "all", TargetType: "device", TargetID: "pc", Effect: "allow"}
	for _, r := range []interface{}{&a, &b, &rule, &model.UserToken{Token: "unbound", UserId: 1}, &model.UserToken{Token: "web", UserId: 2}, &model.UserToken{Token: "native", DeviceUuid: b.Uuid, UserId: 1}} {
		if err := DB.Create(r).Error; err != nil {
			t.Fatal(err)
		}
	}
	scope := AdminRoleAccess{UserIDs: []uint{1}}
	ps := &PeerService{}
	count := func(v interface{}, want int64) {
		t.Helper()
		var n int64
		if err := DB.Model(v).Count(&n).Error; err != nil || n != want {
			t.Fatalf("%T count=%d, want %d: %v", v, n, want, err)
		}
	}
	if err := DB.Model(&b).Update("user_id", 2).Error; err != nil {
		t.Fatal(err)
	}
	if err := ps.DeleteInScope([]uint{a.RowId, b.RowId}, scope); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("mixed ownership: %v", err)
	}
	count(&model.Peer{}, 2)
	count(&model.UserToken{}, 3)
	count(&model.AccessRule{}, 1)
	if err := ps.DeleteInScope([]uint{a.RowId}, scope); err != nil {
		t.Fatal(err)
	}
	count(&model.UserToken{}, 3)
	if err := DB.Exec("CREATE TRIGGER reject_session_delete BEFORE DELETE ON user_tokens BEGIN SELECT RAISE(ABORT, 'session cleanup failed'); END").Error; err != nil {
		t.Fatal(err)
	}
	if err := ps.BatchDelete([]uint{b.RowId}); err == nil {
		t.Fatal("expected token deletion to fail")
	}
	count(&model.Peer{}, 1)
	count(&model.AccessRule{}, 1)
	count(&model.UserToken{}, 3)
	if err := DB.Exec("DROP TRIGGER reject_session_delete").Error; err != nil {
		t.Fatal(err)
	}
	if err := ps.DeleteInScope([]uint{b.RowId, b.RowId}, AdminRoleAccess{UserIDs: []uint{2}}); err != nil {
		t.Fatal(err)
	}
	count(&model.UserToken{}, 2)
	count(&model.Peer{}, 0)
	count(&model.AccessRule{}, 0)
	var ids []string
	if err := DB.Model(&model.UserToken{}).Pluck("device_uuid", &ids).Error; err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if id != "" {
			t.Fatalf("unexpected remaining token for %q", id)
		}
	}
}

func TestDirectoryPeerUUIDsWithMultipleValues(t *testing.T) {
	defer setupGroupDB(t)()
	for _, row := range []model.Peer{{Id: "first", Uuid: "a", UserId: 1}, {Id: "second", Uuid: "b", UserId: 1}, {Id: "other", Uuid: "c", UserId: 2}, {Id: "unbound", UserId: 1}} {
		if err := DB.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for query, want := range map[string]int64{"a, b, c": 2, "b, b,,": 1, " , ": 0, "": 3} {
		var n int64
		tx := DB.Model(&model.Peer{}).Where("user_id = ?", 1)
		if err := DirectoryPeerUUIDs(tx, query).Count(&n).Error; err != nil || n != want {
			t.Fatalf("query %q: count=%d want %d, %v", query, n, want, err)
		}
	}
}

func TestPeerDeletionRevokesDeviceIDOnlySessions(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.UserToken{}, &model.AccessRule{}); err != nil {
		t.Fatal(err)
	}
	peer := model.Peer{Id: "target-device", UserId: 1}
	if err := DB.Create(&peer).Error; err != nil {
		t.Fatal(err)
	}
	tokens := []model.UserToken{
		{UserId: 1, DeviceId: peer.Id, Token: "target-by-id"},
		{UserId: 1, Token: "unbound"},
		{UserId: 2, DeviceId: "other-device", Token: "other-by-id"},
	}
	if err := DB.Create(&tokens).Error; err != nil {
		t.Fatal(err)
	}
	if err := (&PeerService{}).DeleteInScope([]uint{peer.RowId}, AdminRoleAccess{UserIDs: []uint{1}}); err != nil {
		t.Fatal(err)
	}
	var remaining []string
	if err := DB.Model(&model.UserToken{}).Order("token ASC").Pluck("token", &remaining).Error; err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 2 || remaining[0] != "other-by-id" || remaining[1] != "unbound" {
		t.Fatalf("unexpected remaining sessions: %v", remaining)
	}
}
