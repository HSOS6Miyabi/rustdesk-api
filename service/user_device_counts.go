package service

import "github.com/lejianwen/rustdesk-api/v2/model"

// EnrichUserDeviceCounts loads device totals for one page of accounts.
func EnrichUserDeviceCounts(users []*model.User) error {
	ids := make([]uint, 0, len(users))
	for _, user := range users {
		if user != nil && user.Id != 0 {
			ids = append(ids, user.Id)
		}
	}
	counts := make(map[uint]int64, len(ids))
	if len(ids) > 0 {
		var rows []struct {
			UserID      uint
			DeviceCount int64
		}
		if err := DB.Model(&model.Peer{}).Select("user_id, COUNT(*) AS device_count").
			Where("user_id IN ?", ids).Group("user_id").Scan(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			counts[row.UserID] = row.DeviceCount
		}
	}
	for _, user := range users {
		if user != nil {
			user.DeviceCount = counts[user.Id]
		}
	}
	return nil
}
