package service

import (
	"errors"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

func addressBookBatchIDs(ids []uint) ([]uint, error) {
	if len(ids) == 0 || len(ids) > 200 {
		return nil, errors.New("select between 1 and 200 address book entries")
	}
	unique := make(map[uint]struct{}, len(ids))
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id == 0 { return nil, errors.New("address book entry ID is required") }
		if _, exists := unique[id]; exists { continue }
		unique[id] = struct{}{}
		out = append(out, id)
	}
	return out, nil
}

// BatchRestoreAddressBookEntries restores all selected entries in one
// transaction. A missing, conflicting, or unauthorized entry cancels the batch.
func BatchRestoreAddressBookEntries(ownerID uint, ids []uint) (int, error) {
	if ownerID == 0 { return 0, errors.New("account ID is required") }
	selected, err := addressBookBatchIDs(ids)
	if err != nil { return 0, err }
	err = DB.Transaction(func(tx *gorm.DB) error {
		if err := lockAddressBookOwner(tx, ownerID, 0); err != nil {
			return err
		}
		var entries []model.AddressBook
		if err := tx.Unscoped().Select("row_id,collection_id").
			Where("user_id = ? AND row_id IN ? AND deleted_at IS NOT NULL",
				ownerID, selected).Find(&entries).Error; err != nil {
			return err
		}
		if len(entries) != len(selected) {
			return errors.New("some entries are missing or unavailable for restoration")
		}
		collectionIDs := make([]uint, 0, len(entries))
		seenCollections := make(map[uint]bool, len(entries))
		for _, entry := range entries {
			if entry.CollectionId != 0 && !seenCollections[entry.CollectionId] {
				seenCollections[entry.CollectionId] = true
				collectionIDs = append(collectionIDs, entry.CollectionId)
			}
		}
		if len(collectionIDs) > 0 {
			var count int64
			if err := tx.Model(&model.AddressBookCollection{}).
				Where("user_id = ? AND id IN ?", ownerID, collectionIDs).
				Count(&count).Error; err != nil { return err }
			if count != int64(len(collectionIDs)) {
				return errors.New("address book collection is missing")
			}
		}
		// Compare device IDs in the database so duplicate detection follows
		// the same collation as the active address book lookup.
		var duplicateCount int64
		duplicates := tx.Unscoped().Model(&model.AddressBook{}).
			Select("collection_id, id").Where("user_id = ? AND row_id IN ?", ownerID, selected).
			Group("collection_id, id").Having("COUNT(*) > 1")
		if err := tx.Table("(?) AS duplicates", duplicates).Count(&duplicateCount).Error; err != nil { return err }
		if duplicateCount != 0 { return errors.New("restored entries would duplicate a device") }
		var conflicts int64
		if err := tx.Table("address_books AS active").
			Joins("JOIN address_books AS archived ON archived.user_id = active.user_id AND archived.collection_id = active.collection_id AND archived.id = active.id").
			Where("active.user_id = ? AND active.deleted_at IS NULL AND archived.deleted_at IS NOT NULL AND archived.row_id IN ?", ownerID, selected).
			Count(&conflicts).Error; err != nil { return err }
		if conflicts > 0 { return errors.New("a current device already uses one of the selected IDs") }
		result := tx.Unscoped().Model(&model.AddressBook{}).
			Where("user_id = ? AND row_id IN ? AND deleted_at IS NOT NULL", ownerID, selected).
			Update("deleted_at", nil)
		if result.Error != nil { return result.Error }
		if result.RowsAffected != int64(len(selected)) {
			return errors.New("the number of restored entries did not match the request")
		}
		return nil
	})
	if err != nil { return 0, err }
	return len(selected), nil
}

// BatchPermanentlyDeleteAddressBookEntries deletes all selected archived
// entries only after every entry has been checked for ownership and status.
func BatchPermanentlyDeleteAddressBookEntries(ownerID uint, ids []uint) (int, error) {
	if ownerID == 0 { return 0, errors.New("account ID is required") }
	selected, err := addressBookBatchIDs(ids)
	if err != nil { return 0, err }
	err = DB.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Unscoped().Model(&model.AddressBook{}).
			Where("user_id = ? AND row_id IN ? AND deleted_at IS NOT NULL",
				ownerID, selected).Count(&count).Error; err != nil { return err }
		if count != int64(len(selected)) {
			return errors.New("some entries are missing or unavailable for permanent deletion")
		}
		result := tx.Unscoped().Where("user_id = ? AND row_id IN ? AND deleted_at IS NOT NULL",
			ownerID, selected).Delete(&model.AddressBook{})
		if result.Error != nil { return result.Error }
		if result.RowsAffected != int64(len(selected)) {
			return errors.New("the number of permanently deleted entries did not match the request")
		}
		return nil
	})
	if err != nil { return 0, err }
	return len(selected), nil
}
