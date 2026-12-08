package service

import (
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

func TestAddressBookBatchWriteOwnershipAndRollback(t *testing.T) {
	defer setupGroupDB(t)()
	if err:=DB.AutoMigrate(&model.AddressBook{},&model.AddressBookCollection{},&model.AddressBookCollectionRule{},&model.Tag{});err!=nil{t.Fatal(err)}
	users:=seedGroups(t)
	owner,foreign:=users["member"].Id,users["other"].Id
	collection:=model.AddressBookCollection{UserId:owner,Name:"Office"}
	foreignCollection:=model.AddressBookCollection{UserId:foreign,Name:"Other"}
	for _, row:=range []*model.AddressBookCollection{&collection,&foreignCollection}{
		if err:=DB.Create(row).Error;err!=nil{t.Fatal(err)}
	}
	peers:=[]model.Peer{{Id:"first-device",UserId:owner},{Id:"second-device",UserId:owner},{Id:"foreign-device",UserId:foreign}}
	if err:=DB.Create(&peers).Error;err!=nil{t.Fatal(err)}
	s:=&AddressBookService{}
	if err:=s.UpdateCollection(&model.AddressBookCollection{IdModel:collection.IdModel,UserId:foreign,Name:"Invalid transfer"});err==nil{t.Fatal("collection owner change accepted")}
	if err:=s.UpdateCollection(&model.AddressBookCollection{IdModel:collection.IdModel,Name:"Renamed office"});err!=nil{t.Fatal(err)}
	var saved model.AddressBookCollection
	if err:=DB.First(&saved,collection.Id).Error;err!=nil||saved.UserId!=owner||saved.Name!="Renamed office"{t.Fatalf("collection changed incorrectly: %+v %v",saved,err)}
	ids:=[]uint{peers[0].RowId,peers[1].RowId}
	if err:=s.CreateBatchFromPeers(owner,foreignCollection.Id,ids,nil,false);err==nil{t.Fatal("foreign collection accepted")}
	if err:=s.CreateBatchFromPeers(owner,collection.Id,[]uint{ids[0],peers[2].RowId},nil,true);err==nil{t.Fatal("foreign device accepted")}
	if err:=s.CreateBatch([]*model.AddressBook{{Id:"allowed",UserId:owner},{Id:"invalid",UserId:99999}});err==nil{t.Fatal("missing owner accepted")}
	count:=func(want int64){
		t.Helper();var n int64
		if err:=DB.Model(&model.AddressBook{}).Count(&n).Error;err!=nil||n!=want{t.Fatalf("entries: %d want %d: %v",n,want,err)}
	}
	count(0)
	if err:=DB.Exec("CREATE TRIGGER reject_entry BEFORE INSERT ON address_books WHEN NEW.id = 'second-device' BEGIN SELECT RAISE(ABORT, 'insert failed'); END").Error;err!=nil{t.Fatal(err)}
	if err:=s.CreateBatchFromPeers(owner,collection.Id,ids,nil,true);err==nil{t.Fatal("insert error ignored")}
	count(0)
	if err:=DB.Exec("DROP TRIGGER reject_entry").Error;err!=nil{t.Fatal(err)}
	if err:=s.CreateBatchFromPeers(owner,collection.Id,ids,[]string{"old"},true);err!=nil{t.Fatal(err)}
	if err:=s.CreateBatchFromPeers(owner,collection.Id,ids,nil,true);err!=nil{t.Fatal(err)}
	count(2)
	var entries []model.AddressBook
	if err:=DB.Where("user_id = ?",owner).Order("row_id").Find(&entries).Error;err!=nil{t.Fatal(err)}
	if err:=s.BatchUpdateTags(owner,[]uint{entries[0].RowId,99999},[]string{"new"});err==nil{t.Fatal("partial selection accepted")}
	if err:=DB.First(&entries[0],entries[0].RowId).Error;err!=nil||string(entries[0].Tags)!="[\"old\"]"{t.Fatalf("rejected mutation changed tags: %s %v",entries[0].Tags,err)}
	if err:=s.BatchUpdateTags(owner,[]uint{entries[0].RowId,entries[1].RowId},[]string{"new"});err!=nil{t.Fatal(err)}
	if err:=DB.Create(&model.Tag{UserId:owner,CollectionId:collection.Id,Name:"new"}).Error;err!=nil{t.Fatal(err)}
	if err:=s.DeleteCollection(&collection);err!=nil{t.Fatal(err)}
	count(0)
	var tags int64
	if err:=DB.Model(&model.Tag{}).Where("collection_id = ?",collection.Id).Count(&tags).Error;err!=nil||tags!=0{t.Fatalf("orphaned tags: %d %v",tags,err)}
}

func TestAddressBookKeywordSearchBeforePagination(t *testing.T){
	defer setupGroupDB(t)()
	if err:=DB.AutoMigrate(&model.AddressBook{},&model.AddressBookCollection{});err!=nil{t.Fatal(err)}
	for _, row:=range []model.AddressBook{
		{UserId:1,Id:"first-device",Alias:"first"},
		{UserId:1,Id:"second-device",Alias:"Remote 100%"},
		{UserId:1,Id:"third-device",Alias:"Remote 100x"},
		{UserId:2,Id:"foreign-device",Alias:"Remote 100%"},
	}{
		if err:=DB.Create(&row).Error;err!=nil{t.Fatal(err)}
	}
	s:=&AddressBookService{}
	result,err:=s.ListWithError(1,1,func(tx *gorm.DB){
		tx.Where("user_id = ?",1)
		DirectoryAddressBookKeyword(tx,"REMOTE 100%")
	})
	if err!=nil||result.Total!=1||len(result.AddressBooks)!=1||result.AddressBooks[0].Id!="second-device"{
		t.Fatalf("unexpected search result: %+v %v",result,err)
	}
	for _, row:=range []model.AddressBookCollection{{UserId:1,Name:"First"},{UserId:1,Name:"Remote office"},{UserId:2,Name:"Remote office"}}{
		if err:=DB.Create(&row).Error;err!=nil{t.Fatal(err)}
	}
	collections,err:=s.ListCollectionWithError(1,1,func(tx *gorm.DB){
		tx.Where("user_id = ?",1)
		DirectoryAddressBookCollectionKeyword(tx,"Remote office")
	})
	if err!=nil||collections.Total!=1||len(collections.AddressBookCollection)!=1||collections.AddressBookCollection[0].Name!="Remote office"{
		t.Fatalf("unexpected collection search: %+v %v",collections,err)
	}
}
