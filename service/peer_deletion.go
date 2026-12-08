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
	var retiredIDs []string
	err := DB.Transaction(func(tx *gorm.DB) error {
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
		// Legacy databases may contain more than one row for the same ID or
		// UUID. Only retire identities that no remaining registration uses.
		var err error
		retiredIDs, err = unusedPeerIdentities(tx, "id", deviceIDs)
		if err != nil { return err }
		retiredUUIDs, err := unusedPeerIdentities(tx, "uuid", uuids)
		if err != nil { return err }
		if tx.Migrator().HasTable(&model.PushPresence{}) {
			if err := tx.Where("peer_row_id IN ?", ids).Delete(&model.PushPresence{}).Error; err != nil { return err }
		}
		if len(retiredIDs) > 0 {
			if err := retireDeviceReferences(tx, retiredIDs); err != nil { return err }
		}
		return revokeDeviceTokensByIdentity(tx, retiredIDs, retiredUUIDs)
	})
	if err == nil && len(retiredIDs) > 0 { invalidateRetiredDeviceState(retiredIDs) }
	return err
}

func unusedPeerIdentities(tx *gorm.DB, column string, values []string) ([]string, error) {
	if len(values) == 0 { return nil, nil }
	var remaining []string
	if err := tx.Model(&model.Peer{}).Where(column+" IN ?", values).Distinct().Pluck(column, &remaining).Error; err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(remaining)+len(values))
	for _, value := range remaining { seen[value] = true }
	var unused []string
	for _, value := range values {
		if value != "" && !seen[value] {
			unused = append(unused, value)
			seen[value] = true
		}
	}
	return unused, nil
}

// Remove device-specific permissions and live state while retaining historical
// disconnect outcomes and the separately managed deployment approvals.
func retireDeviceReferences(tx *gorm.DB, ids []string) error {
	for _, entry := range []struct {
		table interface{}
		filter string
		args []interface{}
	}{
		{&model.AccessRule{}, "target_type = ? AND target_id IN ?", []interface{}{accessTargetDevice, ids}},
		{&model.ControlRoleAssignment{}, "target_type = ? AND target_id IN ?", []interface{}{controlTargetDevice, ids}},
		{&model.DevicePolicyAssignment{}, "device_id IN ?", []interface{}{ids}},
		{&model.DeviceActiveConnection{}, "device_id IN ?", []interface{}{ids}},
	} {
		if tx.Migrator().HasTable(entry.table) {
			if err := tx.Where(entry.filter, entry.args...).Delete(entry.table).Error; err != nil { return err }
		}
	}
	if tx.Migrator().HasTable(&model.DeviceDisconnectRequest{}) {
		if err := tx.Model(&model.DeviceDisconnectRequest{}).
			Where("device_id IN ? AND status IN ?", ids, []string{"pending", "delivered"}).
			Update("status", "expired").Error; err != nil { return err }
	}
	return nil
}

func invalidateRetiredDeviceState(ids []string) {
	for _, id := range ids {
		invalidateIdleSession(id)
		forgetSessionSnapshot(id)
	}
	invalidatePersistedSessions()
	invalidatePendingDisconnectRequests()
	invalidatePolicyActivity()
	wakeSessionMaintenance()
	wakePushPresence()
}

func revokeDeviceTokens(tx *gorm.DB, uuids []string) error {
	return revokeDeviceTokensByIdentity(tx, nil, uuids)
}

func revokeDeviceTokensByIdentity(tx *gorm.DB, ids, uuids []string) error {
	nonEmpty := func(values []string) []string {
		result := make([]string, 0, len(values))
		for _, value := range values {
			if value != "" {
				result = append(result, value)
			}
		}
		return result
	}
	ids, uuids = nonEmpty(ids), nonEmpty(uuids)
	if len(ids) == 0 && len(uuids) == 0 {
		return nil
	}
	query := tx.Model(&model.UserToken{})
	switch {
	case len(ids) == 0:
		query = query.Where("device_uuid IN ?", uuids)
	case len(uuids) == 0:
		query = query.Where("device_id IN ?", ids)
	default:
		query = query.Where("device_id IN ? OR device_uuid IN ?", ids, uuids)
	}
	return query.Delete(&model.UserToken{}).Error
}
