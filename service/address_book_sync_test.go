package service

import (
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

func TestDefaultAddressBookSyncPreservesOtherTagsAndRollsBack(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.AddressBook{}, &model.Tag{}, &model.AddressBookCollection{}); err != nil {
		t.Fatal(err)
	}
	const userID uint = 42
	for _, tag := range []model.Tag{
		{UserId: userID, Name: "same", Color: 10},
		{UserId: userID, Name: "removed", Color: 20},
		{UserId: userID, CollectionId: 7, Name: "same", Color: 30},
		{UserId: 43, Name: "same", Color: 40},
	} {
		if err := DB.Create(&tag).Error; err != nil {
			t.Fatal(err)
		}
	}
	book := &model.AddressBook{Id: "peer-001", Alias: "Before", Hostname: "Desk", Username: "owner", Platform: "Linux"}
	svc := &AddressBookService{}
	tags := map[string]uint{"same": 0, "new": 50}
	if err := svc.SyncDefaultAddressBook([]*model.AddressBook{book}, userID, tags); err != nil {
		t.Fatal(err)
	}
	if len(tags) != 2 {
		t.Fatal("sync modified the caller's tag map")
	}
	for _, expected := range []struct {
		uid, cid uint
		name string
		color uint
	}{
		{42, 0, "same", 0},
		{42, 0, "new", 50},
		{42, 7, "same", 30},
		{43, 0, "same", 40},
	} {
		var found model.Tag
		if err := DB.Where("user_id = ? AND collection_id = ? AND name = ?", expected.uid, expected.cid, expected.name).First(&found).Error; err != nil || found.Color != expected.color {
			t.Fatalf("tag %+v: got %+v, %v", expected, found, err)
		}
	}
	var count int64
	if err := DB.Model(&model.Tag{}).Where("user_id = ? AND collection_id = 0", userID).Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("default tags: %d, %v", count, err)
	}
	if err := DB.Migrator().DropTable(&model.Tag{}); err != nil {
		t.Fatal(err)
	}
	changed := *book
	changed.Alias = "After"
	if err := svc.SyncDefaultAddressBook([]*model.AddressBook{&changed}, userID, tags); err == nil {
		t.Fatal("sync reported success despite failing to save tags")
	}
	var saved model.AddressBook
	if err := DB.First(&saved, book.RowId).Error; err != nil || saved.Alias != "Before" {
		t.Fatalf("address book was not rolled back: %+v, %v", saved, err)
	}
}

func TestTagCollectionMustBelongToOwner(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.Tag{}, &model.AddressBookCollection{}); err != nil {
		t.Fatal(err)
	}
	collection := model.AddressBookCollection{UserId: 42, Name: "Personal"}
	if err := DB.Create(&collection).Error; err != nil {
		t.Fatal(err)
	}
	svc := &TagService{}
	foreign := &model.Tag{UserId: 43, CollectionId: collection.Id, Name: "foreign"}
	if err := svc.Create(foreign); err == nil {
		t.Fatal("created tag in another owner's collection")
	}
	own := &model.Tag{UserId: 42, CollectionId: collection.Id, Name: "own"}
	if err := svc.Create(own); err != nil {
		t.Fatal(err)
	}
	changed := *own
	changed.UserId = 43
	if err := svc.Update(&changed); err == nil {
		t.Fatal("updated tag to an inconsistent owner")
	}
	var saved model.Tag
	if err := DB.First(&saved, own.Id).Error; err != nil || saved.UserId != 42 {
		t.Fatalf("tag owner changed: %+v, %v", saved, err)
	}
}
