package service

import (
	"errors"
	"fmt"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

func TestNativeDefaultAddressBookReadIsComplete(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.AddressBook{}, &model.Tag{}, &model.AddressBookCollection{}); err != nil { t.Fatal(err) }
	peers := make([]model.AddressBook, 1001)
	for i := range peers {
		peers[i] = model.AddressBook{Id:fmt.Sprintf("device-%04d",i), UserId:1}
	}
	if err := DB.CreateInBatches(peers, 100).Error; err != nil { t.Fatal(err) }
	if err := DB.Create(&model.AddressBook{Id:"other-book",UserId:1,CollectionId:2}).Error; err != nil { t.Fatal(err) }
	tags := make([]model.Tag, 1001)
	for i := range tags {
		tags[i] = model.Tag{Name:fmt.Sprintf("tag-%04d",i),UserId:1}
	}
	if err := DB.CreateInBatches(tags,100).Error; err != nil { t.Fatal(err) }
	got, gotTags, err := ReadNativeDefaultAddressBook(1)
	if err != nil || len(got) != len(peers) || len(gotTags) != len(tags) { t.Fatalf("truncated default book: %d %d %v",len(got),len(gotTags),err) }
	if err := DB.Migrator().DropTable(&model.Tag{}); err != nil { t.Fatal(err) }
	if p, err := ReadNativeDefaultAddressBookPeers(1); err != nil || len(p) != len(peers) {
		t.Fatalf("incomplete peer-only snapshot: %d %v", len(p), err)
	}
	if _, err := ReadNativeDefaultAddressBookPeers(0); err == nil { t.Fatal("accepted empty user ID") }
	if p,tags,err := ReadNativeDefaultAddressBook(1); err == nil || p != nil || tags != nil {
		t.Fatal("partial snapshot returned after query error")
	}
}

func TestNativeAddressBookBatchDeletionIsAtomic(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.AddressBook{}, &model.Tag{}, &model.AddressBookCollection{}); err != nil { t.Fatal(err) }
	for _, id := range []uint{1,2} {
		if err := DB.Create(&model.AddressBook{Id:"device",UserId:id}).Error; err != nil { t.Fatal(err) }
		if err := DB.Create(&model.Tag{Name:"tag",UserId:id}).Error; err != nil { t.Fatal(err) }
	}
	for _, tc := range []struct {
		remove func(uint,uint,[]string) error
		table interface{}
		name string
	}{
		{DeleteNativeAddressBookPeers,&model.AddressBook{},"device"},
		{DeleteNativeAddressBookTags,&model.Tag{},"tag"},
	} {
		if err := tc.remove(1,0,[]string{tc.name,"missing"}); !errors.Is(err,gorm.ErrRecordNotFound) { t.Fatalf("missing record: %v",err) }
		var count int64
		if err := DB.Model(tc.table).Count(&count).Error; err != nil || count != 2 { t.Fatalf("partial deletion: %d %v",count,err) }
		if err := tc.remove(1,0,[]string{tc.name,tc.name}); err != nil { t.Fatal(err) }
		if err := DB.Model(tc.table).Where("user_id = ?",2).Count(&count).Error; err != nil || count != 1 { t.Fatalf("foreign record modified: %d %v",count,err) }
	}
}
