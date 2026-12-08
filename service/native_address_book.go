package service

import (
	"errors"
	"strings"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

// The legacy protocol replaces its complete default address book on upload.
// Return the whole snapshot or an error; never return a truncated list.
const nativeAddressBookLimit = 5000

func readNativeDefaultAddressBookPeers(tx *gorm.DB, userID uint) ([]*model.AddressBook, error) {
	if userID == 0 { return nil, errors.New("user ID is required") }
	peers := make([]*model.AddressBook, 0)
	if err := tx.Where("user_id = ? AND collection_id = 0", userID).
		Order("row_id ASC").Limit(nativeAddressBookLimit+1).Find(&peers).Error; err != nil {
		return nil, err
	}
	if len(peers) > nativeAddressBookLimit { return nil, errors.New("address book exceeds synchronization limit") }
	return peers, nil
}

func ReadNativeDefaultAddressBookPeers(userID uint) ([]*model.AddressBook, error) {
	return readNativeDefaultAddressBookPeers(DB, userID)
}

func ReadNativeDefaultAddressBook(userID uint) ([]*model.AddressBook, []*model.Tag, error) {
	var peers []*model.AddressBook
	var tags []*model.Tag
	err := DB.Transaction(func(tx *gorm.DB) error {
		var err error
		peers, err = readNativeDefaultAddressBookPeers(tx, userID)
		if err != nil { return err }
		tags, err = readNativeAddressBookTags(tx, userID, 0)
		return err
	})
	if err != nil { return nil, nil, err }
	return peers, tags, nil
}

func readNativeAddressBookTags(tx *gorm.DB, userID, collectionID uint) ([]*model.Tag, error) {
	tags := make([]*model.Tag, 0)
	err := tx.Where("user_id = ? AND collection_id = ?", userID, collectionID).
		Order("name ASC, id ASC").Find(&tags).Error
	return tags, err
}

func ReadNativeAddressBookTags(userID, collectionID uint) ([]*model.Tag, error) {
	return readNativeAddressBookTags(DB, userID, collectionID)
}

func nativeDeleteNames(names []string) ([]string, error) {
	if len(names) == 0 || len(names) > nativeAddressBookLimit {
		return nil, errors.New("invalid address book selection")
	}
	unique := make(map[string]bool, len(names))
	result := make([]string, 0, len(names))
	for _, name := range names {
		if strings.TrimSpace(name) == "" { return nil, errors.New("empty address book identifier") }
		if !unique[name] {
			unique[name] = true
			result = append(result, name)
		}
	}
	return result, nil
}

// DeleteNativeAddressBookPeers removes the requested entries in one transaction.
func DeleteNativeAddressBookPeers(userID, collectionID uint, names []string) error {
	return deleteNativeAddressBookRows(userID, collectionID, names, &model.AddressBook{}, "id")
}

func DeleteNativeAddressBookTags(userID, collectionID uint, names []string) error {
	return deleteNativeAddressBookRows(userID, collectionID, names, &model.Tag{}, "name")
}

func deleteNativeAddressBookRows(userID, collectionID uint, names []string, table interface{}, column string) error {
	if userID == 0 { return errors.New("user ID is required") }
	ids, err := nativeDeleteNames(names)
	if err != nil { return err }
	return DB.Transaction(func(tx *gorm.DB) error {
		for start:=0; start<len(ids); start+=250 {
			end := start+250
			if end > len(ids) { end = len(ids) }
			batch := ids[start:end]
			query := tx.Model(table).Where("user_id = ? AND collection_id = ?", userID, collectionID)
			var found []string
			if err := query.Where(column+" IN ?",batch).Distinct().Pluck(column,&found).Error; err != nil { return err }
			if len(found) != len(batch) { return gorm.ErrRecordNotFound }
			result := tx.Where("user_id = ? AND collection_id = ? AND "+column+" IN ?", userID, collectionID,batch).Delete(table)
			if result.Error != nil { return result.Error }
			if result.RowsAffected < int64(len(batch)) { return gorm.ErrRecordNotFound }
		}
		return nil
	})
}
