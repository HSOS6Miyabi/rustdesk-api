package service

import (
	"strconv"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

// EnrichGroupDirectory attaches member and owned-device totals for a page of groups.
// Primary and additional group memberships are deduplicated before counting devices.
func EnrichGroupDirectory(groups []*model.Group) error {
	if len(groups) == 0 {
		return nil
	}
	ids := make([]uint, 0, len(groups))
	byID := make(map[uint]*model.Group, len(groups))
	for _, group := range groups {
		group.MemberCount, group.DeviceCount, group.AnchorCount = 0, 0, 0
		ids = append(ids, group.Id)
		byID[group.Id] = group
	}
	var members []struct {
		GroupID     uint  `gorm:"column:group_id"`
		MemberCount int64 `gorm:"column:member_count"`
		DeviceCount int64 `gorm:"column:device_count"`
	}
	primary := DB.Model(&model.User{}).Select("id AS user_id, group_id").Where("group_id IN ?", ids)
	additional := DB.Model(&model.GroupMembership{}).Select("user_id, group_id").Where("group_id IN ?", ids).
		Where("user_id IN (?)", DB.Model(&model.User{}).Select("id"))
	// The UNION already deduplicates membership pairs. Count devices per
	// owner using the user_id index instead of expanding each membership
	// into one intermediate row for every owned device.
	devices := DB.Model(&model.Peer{}).Select("COUNT(*)").Where("user_id = membership.user_id")
	err := DB.Table("(? UNION ?) AS membership", primary, additional).
		Select("membership.group_id, COUNT(*) AS member_count, COALESCE(SUM((?)), 0) AS device_count", devices).
		Group("membership.group_id").Scan(&members).Error
	if err != nil {
		return err
	}
	for _, entry := range members {
		if group := byID[entry.GroupID]; group != nil {
			group.MemberCount = entry.MemberCount
			group.DeviceCount = entry.DeviceCount
		}
	}
	var anchors []struct {
		GroupID     uint  `gorm:"column:group_id"`
		AnchorCount int64 `gorm:"column:anchor_count"`
	}
	if err := validGroupAnchors(DB).Select("group_id, COUNT(*) AS anchor_count").
		Where("group_id IN ?", ids).Group("group_id").Scan(&anchors).Error; err != nil {
		return err
	}
	for _, entry := range anchors {
		if group := byID[entry.GroupID]; group != nil {
			group.AnchorCount = entry.AnchorCount
		}
	}
	return nil
}

// EnrichDeviceGroupDirectory supplies totals and readable policy/role names for one page.
func EnrichDeviceGroupDirectory(groups []*model.DeviceGroup) error {
	if len(groups) == 0 {
		return nil
	}
	ids := make([]uint, 0, len(groups))
	stringIDs := make([]string, 0, len(groups))
	byID := make(map[uint]*model.DeviceGroup, len(groups))
	for _, group := range groups {
		group.DeviceCount, group.PolicyName, group.ControlRoleName = 0, "", ""
		ids = append(ids, group.Id)
		stringIDs = append(stringIDs, strconv.FormatUint(uint64(group.Id), 10))
		byID[group.Id] = group
	}
	var counts []struct {
		GroupID     uint  `gorm:"column:group_id"`
		DeviceCount int64 `gorm:"column:device_count"`
	}
	if err := DB.Model(&model.Peer{}).Select("group_id, COUNT(*) AS device_count").
		Where("group_id IN ?", ids).Group("group_id").Scan(&counts).Error; err != nil {
		return err
	}
	for _, entry := range counts {
		if group := byID[entry.GroupID]; group != nil {
			group.DeviceCount = entry.DeviceCount
		}
	}
	var policies []struct {
		GroupID    uint   `gorm:"column:group_id"`
		PolicyName string `gorm:"column:policy_name"`
	}
	assignments := DB.Model(&model.DevicePolicyGroupAssignment{}).Select("group_id, policy_id").Where("group_id IN ?", ids)
	if err := DB.Table("(?) AS assignment", assignments).
		Select("assignment.group_id, policy.name AS policy_name").
		Joins("JOIN (?) AS policy ON policy.id = assignment.policy_id", DB.Model(&model.DevicePolicy{}).Select("id, name")).
		Scan(&policies).Error; err != nil {
		return err
	}
	for _, entry := range policies {
		if group := byID[entry.GroupID]; group != nil {
			group.PolicyName = entry.PolicyName
		}
	}
	var roles []struct {
		TargetID string `gorm:"column:target_id"`
		RoleName string `gorm:"column:role_name"`
	}
	roleAssignments := DB.Model(&model.ControlRoleAssignment{}).Select("target_id, role_id").Where("target_type = ? AND target_id IN ?", "device_group", stringIDs)
	if err := DB.Table("(?) AS assignment", roleAssignments).
		Select("assignment.target_id, role.name AS role_name").
		Joins("JOIN (?) AS role ON role.id = assignment.role_id", DB.Model(&model.ControlRole{}).Select("id, name")).
		Scan(&roles).Error; err != nil {
		return err
	}
	for _, entry := range roles {
		groupID, err := strconv.ParseUint(entry.TargetID, 10, 32)
		if err == nil {
			if group := byID[uint(groupID)]; group != nil {
				group.ControlRoleName = entry.RoleName
			}
		}
	}
	return nil
}
