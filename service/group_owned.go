package service

import (
	"errors"
	"strings"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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

var ErrPersonalGroupAccess = errors.New("群组不存在或您未加入该群组")

// Personal group reads include groups owned by or joined by the current user.
func personalGroupQuery(tx *gorm.DB, userId uint) *gorm.DB {
	primary := DB.Model(&model.User{}).Select("group_id").Where("id = ?", userId)
	additional := DB.Model(&model.GroupMembership{}).Select("group_id").Where("user_id = ?", userId)
	return tx.Where("(owner_user_id = ? OR id IN (?) OR id IN (?))", userId, primary, additional)
}

func (gs *GroupService) PersonalGroupsWithError(userId, page, pageSize uint, sort ...string) (*model.GroupList, error) {
	return gs.PersonalGroupsFilteredWithError(userId, page, pageSize, "", sort...)
}

func (gs *GroupService) PersonalGroupsFilteredWithError(userId, page, pageSize uint, keyword string, sort ...string) (*model.GroupList, error) {
	if userId == 0 {
		return nil, ErrPersonalGroupAccess
	}
	result, err := gs.ListWithError(page, pageSize, func(tx *gorm.DB) {
		personalGroupQuery(tx, userId)
		DirectoryGroupKeyword(tx, keyword)
	}, sort...)
	if err != nil {
		return result, err
	}
	return result, enrichPersonalGroupRoles(userId, result.Groups)
}

func (gs *GroupService) PersonalGroup(userId, groupId uint) (*model.Group, error) {
	if userId == 0 || groupId == 0 {
		return nil, ErrPersonalGroupAccess
	}
	group := &model.Group{}
	err := personalGroupQuery(DB.Model(&model.Group{}), userId).Where("id = ?", groupId).Take(group).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrPersonalGroupAccess
	}
	if err != nil {
		return nil, err
	}
	group.PersonalRole, err = groupRole(DB, group, userId)
	return group, err
}

func (gs *GroupService) PersonalGroupMembers(userId, groupId uint) ([]uint, error) {
	if _, err := gs.PersonalGroup(userId, groupId); err != nil {
		return nil, err
	}
	return gs.MemberIds(groupId)
}

func (gs *GroupService) PersonalGroupAnchors(userId, groupId uint) ([]uint, error) {
	if _, err := gs.PersonalGroup(userId, groupId); err != nil {
		return nil, err
	}
	return gs.AnchorIds(groupId)
}

func (gs *GroupService) CreateOwnedGroup(ownerId uint, name string, kind int) (*model.Group, error) {
	if ownerId == 0 || !validGroupName(name) || !validGroupType(kind) {
		return nil, errors.New("invalid group configuration")
	}
	group := &model.Group{Name: strings.TrimSpace(name), Type: kind, OwnerUserId: ownerId}
	group.PersonalRole = model.GroupRoleOwner
	if err := DB.Transaction(func(tx *gorm.DB) error {
		var user model.User
		err := tx.Clauses(clause.Locking{Strength:"UPDATE"}).Select("id", "status").
			Where("id = ? AND status = ?", ownerId, model.COMMON_STATUS_ENABLE).Take(&user).Error
		if errors.Is(err, gorm.ErrRecordNotFound) { return errors.New("owner account is unavailable") }
		if err != nil { return err }
		if err := tx.Create(group).Error; err != nil { return err }
		return tx.Create(&model.GroupMembership{GroupId:group.Id, UserId:ownerId}).Error
	}); err != nil { return nil, err }
	return group, nil
}

func (gs *GroupService) UpdateOwnedGroup(actorId, groupId uint, name string, kind int) error {
	if !validGroupName(name) || !validGroupType(kind) {
		return errors.New("invalid group configuration")
	}
	if actorId == 0 || groupId == 0 { return ErrGroupManagement }
	return DB.Transaction(func(tx *gorm.DB) error {
		group, err := lockMembershipGroup(tx, groupId)
		if errors.Is(err, gorm.ErrRecordNotFound) { return ErrGroupManagement }
		if err != nil { return err }
		if _, err := requireGroupManagement(tx, group, actorId); err != nil { return err }
		if err := tx.Model(group).Updates(map[string]interface{}{"name":strings.TrimSpace(name), "type":kind}).Error; err != nil { return err }
		if kind != model.GroupTypeAnchor { return tx.Where("group_id = ?", groupId).Delete(&model.GroupAnchor{}).Error }
		return nil
	})
}

func (gs *GroupService) DeleteOwnedGroup(actorId, groupId uint) error {
	if actorId == 0 || groupId == 0 {
		return ErrGroupManagement
	}
	group := &model.Group{}
	group.Id = groupId
	return gs.deleteGroup(group, actorId)
}

func (gs *GroupService) OwnedGroupMembers(ownerId, groupId uint) ([]uint, error) {
	if _, err := gs.OwnedGroup(ownerId, groupId); err != nil { return nil, err }
	return gs.MemberIds(groupId)
}

func (gs *GroupService) OwnedGroupAnchors(ownerId, groupId uint) ([]uint, error) {
	if _, err := gs.OwnedGroup(ownerId, groupId); err != nil { return nil, err }
	return gs.AnchorIds(groupId)
}

func verifyNonAdminMembers(tx *gorm.DB, ids []uint, ownerId uint) error {
	checked := make([]uint, 0, len(ids))
	for _, id := range distinctUserIDs(ids) {
		if id != ownerId {
			checked = append(checked, id)
		}
	}
	if len(checked) == 0 {
		return nil
	}
	var users []model.User
	if err := tx.Model(&model.User{}).Clauses(clause.Locking{Strength: "UPDATE"}).
		Select("id", "is_admin").Where("id IN ?", checked).Order("id").Find(&users).Error; err != nil {
		return err
	}
	for _, user := range users {
		if user.IsAdmin != nil && *user.IsAdmin {
			return errors.New("only system administrators can change administrator group memberships")
		}
	}
	return nil
}

func (gs *GroupService) ChangeOwnedMembers(actorId, groupId uint, ids []uint, action string) error {
	if actorId == 0 || groupId == 0 {
		return ErrGroupManagement
	}
	return gs.changeMembers(groupId, ids, action, actorId)
}

func (gs *GroupService) ChangeOwnedAnchors(actorId, groupId uint, ids []uint) error {
	return gs.ChangeOwnedAnchorsByAction(actorId, groupId, ids, "replace")
}

func (gs *GroupService) ChangeOwnedAnchorsByAction(actorId, groupId uint, ids []uint, action string) error {
	if actorId == 0 || groupId == 0 { return ErrGroupManagement }
	return gs.changeAnchors(groupId, ids, actorId, action)
}
