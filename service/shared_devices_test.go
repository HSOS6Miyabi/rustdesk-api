package service

import (
	"slices"
	"strings"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

func TestSharedDeviceSearchAndPagination(t *testing.T) {
	defer setupGroupDB(t)()
	users := seedGroups(t)
	viewer := users["member"]
	if err := AllService.GroupService.ReplaceAnchors(3, []uint{users["anchor"].Id}); err != nil {
		t.Fatal(err)
	}
	for _, owner := range []string{"other", "contact"} {
		if err := DB.Create(&model.Contact{OwnerUserId: users[owner].Id, RecipientUserId: viewer.Id}).Error; err != nil {
			t.Fatal(err)
		}
	}
	peers := []model.Peer{
		{Id: "desk_A", UserId: users["other"].Id, Os: "Linux_Prod", LastOnlineTime: 30, Note: "Warehouse backup"},
		{Id: "deskB", UserId: users["contact"].Id, Os: "LinuxXProd", LastOnlineTime: 20},
		{Id: "anchor", UserId: users["anchor"].Id, LastOnlineTime: 10},
		{Id: "hidden", UserId: users["admin"].Id, Os: "Linux_Prod", LastOnlineTime: 40, Note: "Warehouse backup"},
	}
	if err := DB.Create(&peers).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		keyword string
		want    []string
	}{
		{"DESK", []string{"desk_A", "deskB"}},
		{"_", []string{"desk_A"}},
		{"%", nil},
		{"linux_prod", []string{"desk_A"}},
		{"LINUX", []string{"desk_A", "deskB"}},
		{"warehouse BACKUP", []string{"desk_A"}},
	} {
		result, err := AllService.PeerService.SharedDeviceList(viewer, 1, 20, tc.keyword, "all", 0)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, peer := range result.List {
			ids = append(ids, peer.Id)
		}
		if !slices.Equal(ids, tc.want) || result.Total != int64(len(tc.want)) {
			t.Fatalf("search %q: got %v (%d), want %v", tc.keyword, ids, result.Total, tc.want)
		}
	}

	ownerRows := int64(0)
	if err := DB.Callback().Query().After("gorm:query").Register("test:shared_device_owner_rows", func(tx *gorm.DB) {
		if tx.Statement.Table == "users" && strings.Contains(strings.Join(tx.Statement.Selects, ","), "avatar") {
			ownerRows += tx.RowsAffected
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer DB.Callback().Query().Remove("test:shared_device_owner_rows")

	result, err := AllService.PeerService.SharedDeviceList(viewer, 1, 1, "", "all", 0)
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 3 || len(result.List) != 1 || result.List[0].Id != "desk_A" || result.List[0].OwnerUsername != "other" {
		t.Fatalf("unexpected shared device page: %+v", result)
	}
	if ownerRows != 1 {
		t.Fatalf("one device page read %d owner records, want 1", ownerRows)
	}

	for _, sort := range []string{"owner_username", "sources"} {
		result, err := AllService.PeerService.SharedDeviceList(viewer, 1, 1, "DESK", "all", 0, sort, "asc")
		if err != nil {
			t.Fatal(err)
		}
		if result.Total != 2 || len(result.List) != 1 || result.List[0].Id != "deskB" || result.List[0].OwnerUsername != "contact" {
			t.Fatalf("unexpected shared device sort %q: %+v", sort, result)
		}
	}

	result, err = AllService.PeerService.SharedDeviceList(viewer, ^uint(0), 100, "", "all", 0)
	if err != nil || result.Total != 3 || len(result.List) != 0 {
		t.Fatalf("out-of-range shared device page: %+v, %v", result, err)
	}
}
