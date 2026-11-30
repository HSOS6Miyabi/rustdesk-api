package service

import (
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

func TestAnchorMembershipLifecycle(t *testing.T) {
	for _, action := range []string{"remove", "replace"} {
		t.Run(action, func(t *testing.T) {
			defer setupGroupDB(t)()
			u := seedGroups(t)
			primary, extra, viewer := u["anchor"].Id, u["contact"].Id, u["member"]
			gs := &GroupService{}
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			check(gs.ReplaceAnchors(3, []uint{primary}))
			if err := gs.ReplaceAnchors(3, []uint{viewer.Id, extra}); err == nil {
				t.Fatal("accepted a nonmember")
			}
			anchors, err := gs.AnchorIds(3)
			check(err)
			if len(anchors) != 1 || anchors[0] != primary {
				t.Fatalf("rejected edit changed anchors: %v", anchors)
			}
			check(gs.ChangeMembers(3, []uint{extra}, "add"))
			check(gs.ReplaceAnchors(3, []uint{primary, extra}))
			selected := []uint{primary, extra}
			if action == "replace" {
				selected = []uint{viewer.Id}
			}
			check(gs.ChangeMembers(3, selected, action))
			ids, err := gs.MemberIds(3)
			check(err)
			if includeID(ids, primary) || includeID(ids, extra) {
				t.Fatalf("still members: %v", ids)
			}
			visible, err := gs.VisibleUserIds(viewer)
			check(err)
			if includeID(visible, primary) || includeID(visible, extra) {
				t.Fatalf("still visible: %v", visible)
			}
			check(gs.ChangeMembers(3, []uint{primary, extra}, "add"))
			anchors, err = gs.AnchorIds(3)
			check(err)
			if len(anchors) != 0 {
				t.Fatalf("rejoining restored public membership: %v", anchors)
			}
		})
	}
}

func TestLegacyAnchorCleanup(t *testing.T) {
	defer setupGroupDB(t)()
	users := seedGroups(t)
	member, outsider, viewer := users["anchor"], users["contact"], users["member"]
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range []model.GroupAnchor{{GroupId: 3, UserId: member.Id}, {GroupId: 3, UserId: outsider.Id}, {GroupId: 2, UserId: viewer.Id}, {GroupId: 3, UserId: 99999}} {
		check(DB.Create(&row).Error)
	}
	sources, err := sharedOwnerSources(viewer)
	check(err)
	if len(sources[outsider.Id]) != 0 || len(sources[member.Id]) == 0 {
		t.Fatalf("unexpected sources: %+v", sources)
	}
	group := &model.Group{IdModel: model.IdModel{Id: 3}}
	check(EnrichGroupDirectory([]*model.Group{group}))
	if group.AnchorCount != 1 {
		t.Fatalf("anchor count: %d", group.AnchorCount)
	}
	check(CleanGroupAnchors(DB))
	check(CleanGroupAnchors(DB))
	var rows []model.GroupAnchor
	check(DB.Find(&rows).Error)
	if len(rows) != 1 || rows[0].UserId != member.Id || rows[0].GroupId != 3 {
		t.Fatalf("after cleanup: %+v", rows)
	}
	gs := &GroupService{}
	check(gs.Update(&model.Group{IdModel: model.IdModel{Id: 3}, Type: model.GroupTypeShare}))
	check(gs.Update(&model.Group{IdModel: model.IdModel{Id: 3}, Type: model.GroupTypeAnchor}))
	ids, err := gs.AnchorIds(3)
	check(err)
	if len(ids) != 0 {
		t.Fatalf("type change restored anchors: %v", ids)
	}
}
