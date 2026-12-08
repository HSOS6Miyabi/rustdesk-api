package service

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const addressBookWriteLimit = 1000

func addressBookWriteIDs(input []uint) ([]uint, error) {
	if len(input) == 0 || len(input) > addressBookWriteLimit {
		return nil, errors.New("请选择 1 至 1000 条记录")
	}
	ids := make([]uint,0,len(input))
	seen := make(map[uint]bool,len(input))
	for _, id := range input {
		if id == 0 { return nil, errors.New("记录编号必须为正整数") }
		if !seen[id] { seen[id]=true; ids=append(ids,id) }
	}
	sort.Slice(ids,func(i,j int)bool{return ids[i]<ids[j]})
	return ids,nil
}

func lockAddressBookOwner(tx *gorm.DB, ownerID, collectionID uint) error {
	if ownerID == 0 { return errors.New("请选择有效的账户") }
	var owner model.User
	if err := tx.Clauses(clause.Locking{Strength:"UPDATE"}).Select("id").First(&owner,ownerID).Error; err != nil {
		return err
	}
	if collectionID == 0 { return nil }
	var collection model.AddressBookCollection
	return tx.Clauses(clause.Locking{Strength:"UPDATE"}).
		Select("id").Where("id = ? AND user_id = ?",collectionID,ownerID).Take(&collection).Error
}

// Insert only new device entries. Existing entries retain their saved metadata.
func insertMissingAddressBookEntries(tx *gorm.DB, entries []*model.AddressBook) error {
	type bookKey struct { owner,collection uint; device string }
	seen := make(map[bookKey]bool,len(entries))
	added := make([]*model.AddressBook,0,len(entries))
	for _, entry := range entries {
		entry.RowId=0
		key:=bookKey{entry.UserId,entry.CollectionId,entry.Id}
		if seen[key] { continue }
		seen[key]=true
		var count int64
		if err:=tx.Model(&model.AddressBook{}).Where("user_id = ? AND collection_id = ? AND id = ?",key.owner,key.collection,key.device).Count(&count).Error;err!=nil{return err}
		if count==0 { added=append(added,entry) }
	}
	if len(added)==0 { return nil }
	return tx.CreateInBatches(added,100).Error
}

func (s *AddressBookService) CreateBatch(entries []*model.AddressBook) error {
	if len(entries)==0 || len(entries)>addressBookWriteLimit { return errors.New("请选择 1 至 1000 条记录") }
	type target struct { owner,collection uint }
	targets:=make([]target,0,len(entries))
	seen:=make(map[target]bool)
	for _, entry:=range entries {
		if entry==nil || strings.TrimSpace(entry.Id)=="" || entry.UserId==0 {return errors.New("设备 ID 与所有者不能为空")}
		entry.Id=strings.TrimSpace(entry.Id)
		key:=target{entry.UserId,entry.CollectionId}
		if !seen[key] { seen[key]=true;targets=append(targets,key) }
	}
	sort.Slice(targets,func(i,j int)bool {
		if targets[i].owner!=targets[j].owner{return targets[i].owner<targets[j].owner}
		return targets[i].collection<targets[j].collection
	})
	return DB.Transaction(func(tx *gorm.DB)error{
		for _, key:=range targets {
			if err:=lockAddressBookOwner(tx,key.owner,key.collection);err!=nil{return err}
		}
		return insertMissingAddressBookEntries(tx,entries)
	})
}

func (s *AddressBookService) CreateBatchFromPeers(ownerID, collectionID uint, rowIDs []uint, tags []string, ownOnly bool) error {
	ids,err:=addressBookWriteIDs(rowIDs)
	if err!=nil{return err}
	raw,err:=json.Marshal(tags)
	if err!=nil{return err}
	return DB.Transaction(func(tx *gorm.DB)error{
		if err:=lockAddressBookOwner(tx,ownerID,collectionID);err!=nil{return err}
		var peers []model.Peer
		query:=tx.Clauses(clause.Locking{Strength:"UPDATE"}).Where("row_id IN ?",ids)
		if ownOnly { query=query.Where("user_id = ?",ownerID) }
		if err:=query.Order("row_id ASC").Find(&peers).Error;err!=nil{return err}
		if len(peers)!=len(ids){return gorm.ErrRecordNotFound}
		entries:=make([]*model.AddressBook,0,len(peers))
		for _, peer:=range peers{
			if strings.TrimSpace(peer.Id)==""{return errors.New("设备 ID 不能为空")}
			entry:=s.FromPeer(&peer)
			entry.UserId,entry.CollectionId=ownerID,collectionID
			entry.Tags=raw
			entries=append(entries,entry)
		}
		return insertMissingAddressBookEntries(tx,entries)
	})
}
