package service

import (
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

func TestAddressBookDirectoriesReportQueryErrorsAndNormalizePages(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.AddressBook{}, &model.AddressBookCollection{}, &model.AddressBookCollectionRule{}, &model.Tag{}); err != nil { t.Fatal(err) }
	books := &AddressBookService{}
	tags := &TagService{}
	page, err := books.ListWithError(0, ^uint(0), nil)
	if err != nil || page.Page != 1 || page.PageSize != int64(MaxPageSize) || page.AddressBooks == nil {
		t.Fatalf("address book pagination: %+v, %v", page, err)
	}
	for _, tc := range []struct {
		record interface{}
		query func() error
	}{
		{&model.AddressBook{}, func() error { _, err := books.ListWithError(1,10,nil); return err }},
		{&model.AddressBookCollectionRule{}, func() error { _, err := books.ListRulesWithError(1,10,nil); return err }},
		{&model.Tag{}, func() error { _, err := tags.ListWithError(1,10,nil); return err }},
		{&model.AddressBookCollection{}, func() error { _, err := books.ListCollectionWithError(1,10,nil); return err }},
		{&model.Group{}, func() error { _, err := (&GroupService{}).OwnedGroupsWithError(1,1,10); return err }},
	} {
		if err := DB.Migrator().DropTable(tc.record); err != nil { t.Fatal(err) }
		if err := tc.query(); err == nil { t.Fatalf("missing table for %T was reported as success",tc.record) }
	}
}
