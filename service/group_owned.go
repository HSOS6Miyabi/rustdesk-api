package service

import (
	"errors"
	"strings"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

var ErrGroupOwnership = errors.New("group does not exist or is not owned by this user")

func validGroupType(kind int) bool {
	return kind == model.GroupTypeDefault || kind == model.GroupTypeShare || kind == model.GroupTypeAnchor
}

func validGroupName(name string) bool {
	n := len([]rune(strings.TrimSpace(name)))
	return n >= 1 && n <= 100
}

func (gs *GroupService) OwnedGroup(ownerId, groupId uint) (*model.Group, error) {
	if ownerId == 0 || groupId == 0 {
		return nil, ErrGroupOwnership
	}
	group := &model.Group{}
	if err := DB.Where("id = ? AND owner_user_id = ?", groupId, ownerId).First(group).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrGroupOwnership
		}
		return nil, err
	}
	return group, nil
}

func (gs *GroupService) OwnedGroups(ownerId, page, pageSize uint, sort ...string) *model.GroupList {
	result, _ := gs.OwnedGroupsWithError(ownerId, page, pageSize, sort...)
	return result
}

func (gs *GroupService) OwnedGroupsWithError(ownerId, page, pageSize uint, sort ...string) (*model.GroupList, error) {
	return gs.ListWithError(page, pageSize, func(tx *gorm.DB) {
		tx.Where("owner_user_id = ?", ownerId).Order("id DESC")
	},sort...)
}

func (gs *GroupService) CreateOwnedGroup(ownerId uint, name string, kind int) (*model.Group, error) {
	if ownerId == 0 || !validGroupName(name) || !validGroupType(kind) {
		return nil, errors.New("invalid group configuration")
	}
	user := &model.User{}
	if err := DB.Where("id = ? AND status = ?", ownerId, model.COMMON_STATUS_ENABLE).First(user).Error; err != nil {
		return nil, errors.New("owner account is unavailable")
	}
	group := &model.Group{Name: strings.TrimSpace(name), Type: kind, OwnerUserId: ownerId}
	if err := DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(group).Error; err != nil { return err }
		return tx.Create(&model.GroupMembership{GroupId:group.Id, UserId:ownerId}).Error
	}); err != nil { return nil, err }
	return group, nil
}

func (gs *GroupService) UpdateOwnedGroup(ownerId, groupId uint, name string, kind int) error {
	if !validGroupName(name) || !validGroupType(kind) {
		return errors.New("invalid group configuration")
	}
	if ownerId == 0 || groupId == 0 { return ErrGroupOwnership }
	return DB.Transaction(func(tx *gorm.DB) error {
		group, err := lockMembershipGroup(tx, groupId)
		if errors.Is(err, gorm.ErrRecordNotFound) { return ErrGroupOwnership }
		if err != nil { return err }
		if group.OwnerUserId != ownerId { return ErrGroupOwnership }
		if err := tx.Model(group).Updates(map[string]interface{}{"name":strings.TrimSpace(name), "type":kind}).Error; err != nil { return err }
		if kind != model.GroupTypeAnchor { return tx.Where("group_id = ?", groupId).Delete(&model.GroupAnchor{}).Error }
		return nil
	})
}

func (gs *GroupService) DeleteOwnedGroup(ownerId, groupId uint) error {
	group, err := gs.OwnedGroup(ownerId, groupId)
	if err != nil { return err }
	return gs.Delete(group)
}

func (gs *GroupService) OwnedGroupMembers(ownerId, groupId uint) ([]uint, error) {
	if _, err := gs.OwnedGroup(ownerId, groupId); err != nil { return nil, err }
	return gs.MemberIds(groupId)
}

func (gs *GroupService) OwnedGroupAnchors(ownerId, groupId uint) ([]uint, error) {
	if _, err := gs.OwnedGroup(ownerId, groupId); err != nil { return nil, err }
	return gs.AnchorIds(groupId)
}

func verifyNonAdminMembers(ids []uint, ownerId uint) error {
	checked := make([]uint, 0, len(ids))
	for _, id := range distinctUserIDs(ids) {
		if id != ownerId { checked = append(checked, id) }
	}
	if len(checked) == 0 { return nil }
	var count int64
	if err := DB.Model(&model.User{}).Where("id IN ? AND is_admin = ?", checked, true).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 { return errors.New("only system administrators can change administrator group memberships") }
	return nil
}

func (gs *GroupService) ChangeOwnedMembers(ownerId, groupId uint, ids []uint, action string) error {
	if _, err := gs.OwnedGroup(ownerId, groupId); err != nil { return err }
	if action != "add" && action != "remove" && action != "replace" {
		return errors.New("invalid member operation")
	}
	if err := verifyNonAdminMembers(ids, ownerId); err != nil { return err }
	if action == "replace" {
		ids = append(distinctUserIDs(ids), ownerId)
		current, err := gs.MemberIds(groupId)
		if err != nil { return err }
		selected := make(map[uint]bool, len(ids))
		for _, id := range ids { selected[id] = true }
		var removed []uint
		for _, id := range current {
			if !selected[id] { removed = append(removed, id) }
		}
		if err := verifyNonAdminMembers(removed, ownerId); err != nil { return err }
	}
	if action == "remove" {
		for _, id := range ids {
			if id == ownerId { return errors.New("the owner cannot remove themselves from their group") }
		}
	}
	return gs.ChangeMembers(groupId, ids, action)
}

func (gs *GroupService) ChangeOwnedAnchors(ownerId, groupId uint, ids []uint) error {
	if _, err := gs.OwnedGroup(ownerId, groupId); err != nil { return err }
	return gs.ReplaceAnchors(groupId, ids)
}
