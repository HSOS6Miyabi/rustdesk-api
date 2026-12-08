package service

import (
	"errors"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

func TestShareRecordListAndAtomicOwnerDeletion(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.ShareRecord{}); err != nil { t.Fatal(err) }
	svc := &ShareRecordService{}
	rows := []model.ShareRecord{
		{UserId: 1, PeerId: "one", ShareToken: "one-token"},
		{UserId: 1, PeerId: "two", ShareToken: "two-token"},
		{UserId: 2, PeerId: "foreign", ShareToken: "foreign-token"},
	}
	if err := DB.Create(&rows).Error; err != nil { t.Fatal(err) }
	own := func(tx *gorm.DB) { tx.Where("user_id = ?", 1) }
	page, err := svc.ListWithError(0, 0, own, "peer_id", "asc")
	if err != nil || page.Page != 1 || page.PageSize != 10 || page.Total != 2 ||
		len(page.ShareRecords) != 2 || page.ShareRecords[0].PeerId != "one" {
		t.Fatalf("invalid share record page: %+v %v", page, err)
	}
	if err := svc.DeleteOwned(1, []uint{rows[0].Id, rows[2].Id}); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("cross-owner deletion: %v", err)
	}
	if err := svc.BatchDelete([]uint{rows[1].Id, 99999}); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("partial deletion: %v", err)
	}
	var count int64
	if err := DB.Model(&model.ShareRecord{}).Count(&count).Error; err != nil || count != 3 { t.Fatalf("partial delete committed: %d %v", count, err) }
	if err := svc.DeleteOwned(1, []uint{rows[0].Id, rows[0].Id, rows[1].Id}); err != nil { t.Fatal(err) }
	page, err = svc.ListWithError(1, 10, own)
	if err != nil || page.Total != 0 || page.ShareRecords == nil { t.Fatalf("empty result: %+v %v", page, err) }
	for _, selection := range [][]uint{nil, {0}, make([]uint, MaxShareRecordBatchSize+1)} {
		if err := svc.BatchDelete(selection); err == nil { t.Fatal("invalid selection accepted") }
	}
	if err := DB.Migrator().DropTable(&model.ShareRecord{}); err != nil { t.Fatal(err) }
	if _, err := svc.ListWithError(1,10,nil); err == nil { t.Fatal("database failure returned as success") }
}
