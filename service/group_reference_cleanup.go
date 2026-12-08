package service

import (
	"strconv"
	"strings"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// removeGroupReferences runs in the transaction that deletes the groups.
func removeGroupReferences(tx *gorm.DB, groupIDs []uint) error {
	if len(groupIDs) == 0 {
		return nil
	}
	if tx.Migrator().HasTable(&model.UserInvitation{}) {
		if err := tx.Model(&model.UserInvitation{}).
			Where("group_id IN ? AND accepted_at = 0 AND revoked_at = 0", groupIDs).
			Update("revoked_at", time.Now().Unix()).Error; err != nil { return err }
	}
	if tx.Migrator().HasTable(&model.AddressBookCollectionRule{}) {
		if err := tx.Where("type = ? AND to_id IN ?", model.ShareAddressBookRuleTypeGroup, groupIDs).Delete(&model.AddressBookCollectionRule{}).Error; err != nil {
			return err
		}
	}
	if !tx.Migrator().HasTable(&model.Oauth{}) {
		return nil
	}
	removed := make(map[uint64]bool, len(groupIDs))
	for _, id := range groupIDs {
		removed[uint64(id)] = true
	}
	var providers []model.Oauth
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "auto_group_ids").Where("auto_group_ids <> ?", "").Order("id").Find(&providers).Error; err != nil {
		return err
	}
	for _, provider := range providers {
		parts := strings.Split(provider.AutoGroupIds, ",")
		kept := make([]string, 0, len(parts))
		for _, part := range parts {
			id, err := strconv.ParseUint(strings.TrimSpace(part), 10, 32)
			if err != nil || !removed[id] {
				kept = append(kept, part)
			}
		}
		if len(kept) != len(parts) {
			if err := tx.Model(&model.Oauth{}).Where("id = ?", provider.Id).Update("auto_group_ids", strings.Join(kept, ",")).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
