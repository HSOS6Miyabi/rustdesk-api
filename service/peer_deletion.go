package service

import (
	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DeleteInScope removes the selected device records and their grants and sessions atomically.
func (ps *PeerService) DeleteInScope(ids []uint, scope AdminRoleAccess) error {
	if len(ids) == 0 {
		return nil
	}
	if !scope.Global && len(scope.UserIDs) == 0 {
		return gorm.ErrRecordNotFound
	}
	distinct := make(map[uint]struct{}, len(ids))
	for _, id := range ids {
		if id == 0 {
			return gorm.ErrRecordNotFound
		}
		distinct[id] = struct{}{}
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		selected := func() *gorm.DB {
			q := tx.Model(&model.Peer{}).Where("row_id IN ?", ids)
			if !scope.Global {
				q = q.Where("user_id IN ?", scope.UserIDs)
			}
			return q
		}
		var rows []model.Peer
		if err := selected().Select("row_id", "id", "uuid").Order("row_id").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) != len(distinct) {
			return gorm.ErrRecordNotFound
		}
		result := selected().Delete(&model.Peer{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != int64(len(rows)) {
			return gorm.ErrRecordNotFound
		}
		deviceIDs := make([]string, 0, len(rows))
		uuids := make([]string, 0, len(rows))
		for _, r := range rows {
			if r.Id != "" {
				deviceIDs = append(deviceIDs, r.Id)
			}
			uuids = append(uuids, r.Uuid)
		}
		if len(deviceIDs) > 0 && tx.Migrator().HasTable(&model.AccessRule{}) {
			if err := tx.Where("target_type = ? AND target_id IN ?", accessTargetDevice, deviceIDs).Delete(&model.AccessRule{}).Error; err != nil {
				return err
			}
		}
		return revokeDeviceTokens(tx, uuids)
	})
}

func revokeDeviceTokens(tx *gorm.DB, uuids []string) error {
	devices := make([]string, 0, len(uuids))
	for _, id := range uuids {
		if id != "" {
			devices = append(devices, id)
		}
	}
	if len(devices) == 0 {
		return nil
	}
	return tx.Where("device_uuid IN ?", devices).Delete(&model.UserToken{}).Error
}
