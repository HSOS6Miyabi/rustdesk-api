package service

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

func TestAddressBookCSVImportExportAndPreservePasswords(t *testing.T) {
	cleanup := setupGroupDB(t)
	defer cleanup()
	if err := DB.AutoMigrate(&model.AddressBook{}, &model.AddressBookCollection{}); err != nil {
		t.Fatal(err)
	}
	users := seedGroups(t)
	owner, other := users["member"], users["other"]
	book := &model.AddressBookCollection{UserId: owner.Id, Name: "工作设备"}
	if err := DB.Create(book).Error; err != nil {
		t.Fatal(err)
	}
	stored := &model.AddressBook{
		Id: "desk-000001", UserId: owner.Id, CollectionId: book.Id,
		Alias: "旧名称", Password: "existing-password", Hash: "existing-hash",
		Tags: []byte(`["old"]`),
	}
	if err := DB.Create(stored).Error; err != nil {
		t.Fatal(err)
	}
	source := "id,alias,hostname,username,platform,collection_id,tags,note,force_always_relay\n" +
		"desk-000001,新名称,主机A,guest,Windows," +
		strconv.FormatUint(uint64(book.Id), 10) + ",工作;远程,设备维护,true\n" +
		"desk-000002,'=SUM(1+1),主机B,admin,Linux," + strconv.FormatUint(uint64(book.Id), 10) + ",工作,备注,false\n"
	result, err := ImportAddressBookCSV(owner.Id, strings.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}
	if result.Created != 1 || result.Updated != 1 {
		t.Fatalf("unexpected import summary: %+v", result)
	}
	repeated, err := ImportAddressBookCSV(owner.Id, strings.NewReader(source))
	if err != nil || repeated.Created != 0 || repeated.Updated != 2 {
		t.Fatalf("import is not repeatable: %+v %v", repeated, err)
	}
	var existing model.AddressBook
	if err := DB.Where("user_id = ? AND id = ?", owner.Id, "desk-000001").First(&existing).Error; err != nil {
		t.Fatal(err)
	}
	if existing.Password != "existing-password" || existing.Hash != "existing-hash" ||
		existing.Alias != "新名称" || !existing.ForceAlwaysRelay {
		t.Fatalf("previous connection credentials were changed: %+v", existing)
	}
	var tags []string
	if err := json.Unmarshal(existing.Tags, &tags); err != nil || len(tags) != 2 || tags[0] != "工作" {
		t.Fatalf("tags were not saved: %v %v", tags, err)
	}
	var buffer bytes.Buffer
	if err := ExportAddressBookCSV(owner.Id, &buffer); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(buffer.String(), "\ufeff") {
		t.Fatal("missing UTF-8 signature")
	}
	if strings.Contains(buffer.String(), "existing-password") || strings.Contains(buffer.String(), "existing-hash") {
		t.Fatal("sensitive connection settings were exported")
	}
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(buffer.String(), "\ufeff")))
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 3 || records[2][1] != "'=SUM(1+1)" {
		t.Fatalf("spreadsheet formulas were not neutralized: %+v", records)
	}
	if outcome, err := ImportAddressBookCSV(other.Id, strings.NewReader(source)); err == nil {
		t.Fatalf("foreign collection import was accepted: %+v", outcome)
	}
	var total int64
	if err := DB.Model(&model.AddressBook{}).Where("user_id = ?", other.Id).Count(&total).Error; err != nil || total != 0 {
		t.Fatalf("foreign account was changed: %d %v", total, err)
	}
}

func TestAddressBookCSVValidationIsAtomic(t *testing.T) {
	cleanup := setupGroupDB(t)
	defer cleanup()
	if err := DB.AutoMigrate(&model.AddressBook{}, &model.AddressBookCollection{}); err != nil {
		t.Fatal(err)
	}
	owner := seedGroups(t)["member"]
	for _, test := range []string{
		"id,alias\ndesk-001,new\ndesk-001,duplicate\n",
		"id,collection_id\ndesk-001,0\ndesk-002,99999\n",
		"alias,hostname\nmissing,device\n",
		"id,unknown_column\ndesk-001,abc\n",
		"id,force_always_relay\ndesk-001,definitely\n",
		"id,alias\ndesk-001,valid\ndesk-002",
	} {
		if _, err := ImportAddressBookCSV(owner.Id, strings.NewReader(test)); err == nil {
			t.Fatalf("invalid CSV was accepted: %q", test)
		}
		var count int64
		if err := DB.Model(&model.AddressBook{}).Where("user_id = ?", owner.Id).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("invalid CSV partially changed database: %d %v", count, err)
		}
	}
}

func TestAddressBookCSVPartialImportPreservesOmittedFields(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.AddressBook{}, &model.AddressBookCollection{}); err != nil {
		t.Fatal(err)
	}
	owner := seedGroups(t)["member"]
	entry := &model.AddressBook{Id: "desk-partial", UserId: owner.Id, Alias: "Old name", Hostname: "office-pc", Note: "Keep this note", Password: "saved-password", Tags: []byte(`["work"]`), ForceAlwaysRelay: true}
	if err := DB.Create(entry).Error; err != nil {
		t.Fatal(err)
	}
	if result, err := ImportAddressBookCSV(owner.Id, strings.NewReader("id,alias\ndesk-partial,New name\n")); err != nil || result.Updated != 1 {
		t.Fatalf("partial import: %+v %v", result, err)
	}
	var updated model.AddressBook
	if err := DB.First(&updated, entry.RowId).Error; err != nil {
		t.Fatal(err)
	}
	if updated.Alias != "New name" || updated.Hostname != "office-pc" || updated.Note != "Keep this note" || updated.Password != "saved-password" || string(updated.Tags) != `["work"]` || !updated.ForceAlwaysRelay {
		t.Fatalf("omitted fields changed: %+v", updated)
	}
	if _, err := ImportAddressBookCSV(owner.Id, strings.NewReader("id,note,tags,force_always_relay\ndesk-partial,,,false\n")); err != nil {
		t.Fatal(err)
	}
	if err := DB.First(&updated, entry.RowId).Error; err != nil {
		t.Fatal(err)
	}
	if updated.Note != "" || string(updated.Tags) != "[]" || updated.ForceAlwaysRelay || updated.Alias != "New name" || updated.Password != "saved-password" {
		t.Fatalf("explicit values not applied: %+v", updated)
	}
}

func TestAddressBookCSVRepeatedImportSkipsUnchangedWrites(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.AddressBook{}, &model.AddressBookCollection{}); err != nil {
		t.Fatal(err)
	}
	owner := seedGroups(t)["member"]
	source := "id,alias,tags,force_always_relay\ndesk-001,Office,work,true\n"
	if result, err := ImportAddressBookCSV(owner.Id, strings.NewReader(source)); err != nil || result.Created != 1 {
		t.Fatalf("initial import: %+v %v", result, err)
	}
	updates := 0
	if err := DB.Callback().Update().Before("gorm:update").Register("test:csv_updates", func(*gorm.DB) {
		updates++
	}); err != nil {
		t.Fatal(err)
	}
	defer DB.Callback().Update().Remove("test:csv_updates")
	if result, err := ImportAddressBookCSV(owner.Id, strings.NewReader(source)); err != nil || result.Updated != 1 {
		t.Fatalf("repeated import: %+v %v", result, err)
	}
	if updates != 0 {
		t.Fatalf("unchanged import executed %d updates", updates)
	}
	if _, err := ImportAddressBookCSV(owner.Id, strings.NewReader("id,alias,force_always_relay\ndesk-001,New name,false\n")); err != nil {
		t.Fatal(err)
	}
	if updates != 1 {
		t.Fatalf("changed import executed %d updates", updates)
	}
	var entry model.AddressBook
	if err := DB.Where("user_id = ? AND id = ?", owner.Id, "desk-001").First(&entry).Error; err != nil {
		t.Fatal(err)
	}
	if entry.Alias != "New name" || entry.ForceAlwaysRelay || string(entry.Tags) != `["work"]` {
		t.Fatalf("incorrect imported entry: %+v", entry)
	}
}

func TestAddressBookCSVExportRejectsOversizedOutput(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.AddressBook{}, &model.AddressBookCollection{}); err != nil {
		t.Fatal(err)
	}
	owner := seedGroups(t)["member"]
	entries := make([]model.AddressBook, 2100)
	for i := range entries {
		entries[i] = model.AddressBook{UserId: owner.Id, Id: fmt.Sprintf("desk-%04d", i), Note: strings.Repeat("x", 2048), Tags: []byte("[]")}
	}
	if err := DB.CreateInBatches(&entries, 40).Error; err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := ExportAddressBookCSV(owner.Id, &output); err == nil || !strings.Contains(err.Error(), "4 MB") {
		t.Fatalf("oversized export returned %d bytes, error: %v", output.Len(), err)
	}
	if output.Len() != 0 {
		t.Fatalf("failed export wrote %d bytes", output.Len())
	}
}

func TestAddressBookCSVCollectionValidationUsesBatches(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.AddressBook{}, &model.AddressBookCollection{}); err != nil {
		t.Fatal(err)
	}
	owner := seedGroups(t)["member"]
	collections := make([]model.AddressBookCollection, 205)
	for i := range collections {
		collections[i] = model.AddressBookCollection{UserId: owner.Id, Name: fmt.Sprintf("Collection %d", i)}
	}
	if err := DB.CreateInBatches(&collections, 40).Error; err != nil {
		t.Fatal(err)
	}
	var source strings.Builder
	source.WriteString("id,collection_id\n")
	for _, collection := range collections {
		fmt.Fprintf(&source, "desk-001,%d\n", collection.Id)
	}
	queries := 0
	if err := DB.Callback().Query().Before("gorm:query").Register("test:csv_collection_queries", func(tx *gorm.DB) {
		if tx.Statement.Table == "address_book_collections" {
			queries++
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer DB.Callback().Query().Remove("test:csv_collection_queries")
	result, err := ImportAddressBookCSV(owner.Id, strings.NewReader(source.String()))
	if err != nil || result.Created != len(collections) {
		t.Fatalf("import result: %+v %v", result, err)
	}
	if queries != 2 {
		t.Fatalf("collection validation executed %d queries, want 2", queries)
	}
}

func TestAddressBookCSVDatabaseRoundTripWithComplexTags(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.AddressBook{}, &model.AddressBookCollection{}); err != nil {
		t.Fatal(err)
	}
	owner := seedGroups(t)["member"]
	tags, err := json.Marshal([]string{"研发;测试", " 有空格 ", "line\r\nbreak"})
	if err != nil {
		t.Fatal(err)
	}
	entry := model.AddressBook{
		UserId: owner.Id, Id: "desk-complex", Tags: tags,
		Note: strings.Repeat("设备备注", 1024),
	}
	if err := DB.Create(&entry).Error; err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := ExportAddressBookCSV(owner.Id, &output); err != nil {
		t.Fatal(err)
	}
	if err := DB.Delete(&entry).Error; err != nil {
		t.Fatal(err)
	}
	result, err := ImportAddressBookCSV(owner.Id, &output)
	if err != nil || result.Created != 1 {
		t.Fatalf("import result: %+v %v", result, err)
	}
	var restored model.AddressBook
	if err := DB.Where("user_id = ? AND id = ?", owner.Id, entry.Id).First(&restored).Error; err != nil {
		t.Fatal(err)
	}
	if string(restored.Tags) != string(tags) || restored.Note != entry.Note {
		t.Fatal("address book round trip changed tags or note")
	}
}

func TestAddressBookCSVRepeatedImportBatchesEntryLookups(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.AddressBook{}, &model.AddressBookCollection{}); err != nil {
		t.Fatal(err)
	}
	owner := seedGroups(t)["member"]
	entries := make([]model.AddressBook, 401)
	var source strings.Builder
	source.WriteString("id,alias\n")
	for i := range entries {
		id := fmt.Sprintf("desk-%04d", i)
		entries[i] = model.AddressBook{Id: id, UserId: owner.Id, Alias: "Office", Tags: []byte("[]")}
		fmt.Fprintf(&source, "%s,Office\n", id)
	}
	if err := DB.CreateInBatches(&entries, 40).Error; err != nil {
		t.Fatal(err)
	}
	queries, updates := 0, 0
	if err := DB.Callback().Query().Before("gorm:query").Register("test:csv_entry_lookups", func(tx *gorm.DB) {
		if tx.Statement.Table == "address_books" {
			queries++
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer DB.Callback().Query().Remove("test:csv_entry_lookups")
	if err := DB.Callback().Update().Before("gorm:update").Register("test:csv_entry_updates", func(*gorm.DB) {
		updates++
	}); err != nil {
		t.Fatal(err)
	}
	defer DB.Callback().Update().Remove("test:csv_entry_updates")
	result, err := ImportAddressBookCSV(owner.Id, strings.NewReader(source.String()))
	if err != nil || result.Updated != len(entries) || result.Created != 0 {
		t.Fatalf("repeated import: %+v %v", result, err)
	}
	if queries != 3 || updates != 0 {
		t.Fatalf("repeated import executed %d entry queries and %d updates, want 3 and 0", queries, updates)
	}
}
