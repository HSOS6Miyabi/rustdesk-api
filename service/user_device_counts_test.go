package service

import (
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

func TestUserDeviceCountsFollowTransfers(t *testing.T) {
	defer setupGroupDB(t)()
	a := &model.User{Username: "device-owner-a"}
	b := &model.User{Username: "device-owner-b"}
	for _, user := range []*model.User{a, b} {
		if err := DB.Create(user).Error; err != nil {
			t.Fatal(err)
		}
	}
	peer := &model.Peer{Id: "transfer-test-device", UserId: a.Id}
	if err := DB.Create(peer).Error; err != nil {
		t.Fatal(err)
	}
	check := func(wantA, wantB int64) {
		t.Helper()
		if err := EnrichUserDeviceCounts([]*model.User{a, b}); err != nil {
			t.Fatal(err)
		}
		if a.DeviceCount != wantA || b.DeviceCount != wantB {
			t.Fatalf("device counts = (%d, %d), want (%d, %d)", a.DeviceCount, b.DeviceCount, wantA, wantB)
		}
	}
	check(1, 0)
	if err := DB.Model(peer).Update("user_id", b.Id).Error; err != nil {
		t.Fatal(err)
	}
	check(0, 1)
	if err := DB.Delete(peer).Error; err != nil {
		t.Fatal(err)
	}
	check(0, 0)
}
