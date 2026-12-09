package service

import (
	"slices"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

func TestDirectoryPeerFiltersWithinScope(t *testing.T) {
	defer setupGroupDB(t)()
	rows := []model.Peer{
		{Id: "desk_A", GroupId: 4, LastOnlineTime: 95, Note: "Quarterly backup"},
		{Id: "deskB", UserId: 12, GroupId: 4, LastOnlineTime: 80},
		{Id: "private", UserId: 12, GroupId: 5, Alias: "desk_A", LastOnlineTime: 99, Note: "Quarterly backup"},
	}
	if err := DB.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		keyword  string
		interval int
		want     []string
	}{
		{"missing", 0, nil}, {"_", 0, []string{"desk_A"}}, {"%", 0, nil}, {"!", 0, nil},
		{"DESK", 0, []string{"desk_A", "deskB"}}, {"quarterly BACKUP", 0, []string{"desk_A"}}, {"12", 0, []string{"deskB"}}, {"0", 0, []string{"desk_A"}},
		{"18446744073709551615", 0, nil}, {"", -10, []string{"desk_A"}}, {"", 10, []string{"deskB"}},
	} {
		tx := DB.Model(&model.Peer{}).Where("group_id = ?", 4)
		tx = DirectoryPeerTime(DirectoryPeerKeyword(tx, c.keyword), c.interval, 100)
		var ids []string
		if err := tx.Order("row_id").Pluck("id", &ids).Error; err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(ids, c.want) {
			t.Fatalf("keyword %q, interval %d: got %v, want %v", c.keyword, c.interval, ids, c.want)
		}
	}
}
