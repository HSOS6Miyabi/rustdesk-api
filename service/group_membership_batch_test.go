package service

import (
	"fmt"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

func TestGroupMembershipAndAnchorWritesAreBatched(t *testing.T) {
	defer setupGroupDB(t)()
	group := model.Group{IdModel: model.IdModel{Id: 2}, Name: "batch-group", Type: model.GroupTypeAnchor}
	if err := DB.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	users := make([]model.User, 401)
	for i := range users {
		users[i] = model.User{Username: fmt.Sprintf("batch-user-%d", i), GroupId: group.Id + 1, Status: model.COMMON_STATUS_ENABLE}
	}
	if err := DB.CreateInBatches(&users, 50).Error; err != nil {
		t.Fatal(err)
	}
	ids := make([]uint, len(users))
	for i := range users {
		ids[i] = users[i].Id
	}
	membershipWrites, anchorWrites := 0, 0
	if err := DB.Callback().Create().Before("gorm:create").Register("test:group_batch_writes", func(tx *gorm.DB) {
		switch tx.Statement.Table {
		case "group_memberships":
			membershipWrites++
		case "group_anchors":
			anchorWrites++
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer DB.Callback().Create().Remove("test:group_batch_writes")
	svc := &GroupService{}
	for attempt := 0; attempt < 2; attempt++ {
		if err := svc.ChangeMembers(group.Id, ids, "add"); err != nil {
			t.Fatal(err)
		}
	}
	if membershipWrites < 1 || membershipWrites > 6 {
		t.Fatalf("unexpected membership INSERT count: %d", membershipWrites)
	}
	members, err := svc.MemberIds(group.Id)
	if err != nil || len(members) != len(ids) {
		t.Fatalf("unexpected membership count: %d (%v)", len(members), err)
	}
	if err := svc.ReplaceAnchors(group.Id, ids); err != nil {
		t.Fatal(err)
	}
	if anchorWrites < 1 || anchorWrites > 3 {
		t.Fatalf("unexpected anchor INSERT count: %d", anchorWrites)
	}
	anchors, err := svc.AnchorIds(group.Id)
	if err != nil || len(anchors) != len(ids) {
		t.Fatalf("unexpected anchor count: %d (%v)", len(anchors), err)
	}
	if err := svc.ReplaceAnchors(group.Id, nil); err != nil {
		t.Fatal(err)
	}
	anchors, err = svc.AnchorIds(group.Id)
	if err != nil || len(anchors) != 0 {
		t.Fatalf("clearing anchors failed: %v (%v)", anchors, err)
	}
}
