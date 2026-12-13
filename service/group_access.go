package service

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func distinctUserIDs(ids []uint) []uint {
	seen := make(map[uint]struct{}, len(ids))
	result := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id != 0 {
			if _, found := seen[id]; !found {
				seen[id] = struct{}{}
				result = append(result, id)
			}
		}
	}
	return result
}

func (gs *GroupService) GroupIdsForUser(user *model.User) ([]uint, error) {
	if user == nil || user.Id == 0 {
		return nil, errors.New("user does not exist")
	}
	var additional []uint
	err := DB.Model(&model.GroupMembership{}).Where("user_id = ?", user.Id).Pluck("group_id", &additional).Error
	if err != nil {
		return nil, err
	}
	return distinctUserIDs(append([]uint{user.GroupId}, additional...)), nil
}

func (gs *GroupService) directoryGroups(user *model.User) ([]model.Group, bool, error) {
	if user == nil || user.Id == 0 { return nil,false,errors.New("user does not exist") }
	additional := DB.Model(&model.GroupMembership{}).Select("group_id").Where("user_id = ?",user.Id)
	var groups []model.Group
	if err := DB.Where("id > 0 AND (id = ? OR id IN (?))",user.GroupId,additional).Find(&groups).Error; err != nil {
		return nil, false, err
	}
	hasAnchor := false
	for _, group := range groups {
		if group.Type == model.GroupTypeAnchor { hasAnchor = true }
	}
	return groups, hasAnchor, nil
}

// VisibleDirectoryUsers selects directory account IDs without materializing
// every visible account in memory. It applies the same grants as VisibleUserIds.
func (gs *GroupService) VisibleDirectoryUsers(user *model.User) (*gorm.DB, error) {
	if user == nil || user.Id == 0 { return nil, errors.New("user does not exist") }
	groups, hasAnchor, err := gs.directoryGroups(user)
	if err != nil { return nil, err }
	query := DB.Model(&model.User{}).Select("users.id")
	if !hasAnchor && user.IsAdmin != nil && *user.IsAdmin { return query, nil }
	condition := DB.Where("users.id = ?", user.Id)
	var shared, anchors []uint
	for _, group := range groups {
		if group.Type == model.GroupTypeShare && !hasAnchor { shared = append(shared, group.Id) }
		if group.Type == model.GroupTypeAnchor { anchors = append(anchors, group.Id) }
	}
	if len(shared) != 0 {
		condition = condition.Or("users.group_id IN ?", shared).
			Or("users.id IN (?)", DB.Model(&model.GroupMembership{}).Select("user_id").Where("group_id IN ?", shared))
	}
	if len(anchors) != 0 {
		condition = condition.Or("users.id IN (?)", validGroupAnchors(DB).Select("user_id").Where("group_id IN ?", anchors))
	}
	condition = condition.Or("users.id IN (?)", DB.Model(&model.Contact{}).Select("owner_user_id").Where("recipient_user_id = ?", user.Id))
	return query.Where(condition), nil
}

// VisibleUserIds filters only directory responses and never denies direct device-ID connections.
func (gs *GroupService) VisibleUserIds(user *model.User) ([]uint, error) {
	if user == nil || user.Id == 0 {
		return nil, errors.New("user does not exist")
	}
	groups, hasAnchor, err := gs.directoryGroups(user)
	if err != nil { return nil, err }
	// Group administrators follow public-anchor visibility in the RustDesk client.
	if !hasAnchor && user.IsAdmin != nil && *user.IsAdmin {
		var all []uint
		err := DB.Model(&model.User{}).Pluck("id", &all).Error
		return all, err
	}
	visible := []uint{user.Id}
	sharedIds, anchorIds := make([]uint, 0), make([]uint, 0)
	for _, group := range groups {
		switch group.Type {
		case model.GroupTypeShare:
			if !hasAnchor { sharedIds = append(sharedIds, group.Id) }
		case model.GroupTypeAnchor:
			anchorIds = append(anchorIds, group.Id)
		}
	}
	if len(sharedIds) > 0 {
		var primary, secondary []uint
		if err := DB.Model(&model.User{}).Where("group_id IN ?", sharedIds).
			Pluck("id", &primary).Error; err != nil { return nil, err }
		if err := DB.Model(&model.GroupMembership{}).Where("group_id IN ?", sharedIds).
			Pluck("user_id", &secondary).Error; err != nil { return nil, err }
		visible = append(visible, primary...)
		visible = append(visible, secondary...)
	}
	if len(anchorIds) > 0 {
		var anchors []uint
		if err := validGroupAnchors(DB).Where("group_id IN ?", anchorIds).
			Pluck("user_id", &anchors).Error; err != nil { return nil, err }
		visible = append(visible, anchors...)
	}
	// An explicitly created contact grant is independent of the group configuration.
	var contactOwners []uint
	if err := DB.Model(&model.Contact{}).Where("recipient_user_id = ?", user.Id).
		Pluck("owner_user_id", &contactOwners).Error; err != nil { return nil, err }
	visible = append(visible, contactOwners...)
	return distinctUserIDs(visible), nil
}

func (gs *GroupService) MemberIds(groupId uint) ([]uint, error) {
	if gs.InfoById(groupId).Id == 0 {
		return nil, errors.New("group does not exist")
	}
	return groupMembershipIDs(DB, groupId)
}

func groupMembershipIDs(tx *gorm.DB, groupId uint) ([]uint, error) {
	var primary, additional []uint
	if err := tx.Model(&model.User{}).Where("group_id = ?", groupId).Pluck("id", &primary).Error; err != nil {
		return nil, err
	}
	if err := tx.Model(&model.GroupMembership{}).Where("group_id = ?", groupId).
		Pluck("user_id", &additional).Error; err != nil {
		return nil, err
	}
	return distinctUserIDs(append(primary, additional...)), nil
}

func (gs *GroupService) AnchorIds(groupId uint) ([]uint, error) {
	group := gs.InfoById(groupId)
	if group.Id == 0 || group.Type != model.GroupTypeAnchor {
		return nil, errors.New("group is not an anchor group")
	}
	var ids []uint
	err := validGroupAnchors(DB).Where("group_id = ?", groupId).Pluck("user_id", &ids).Error
	return ids, err
}

func confirmUsers(tx *gorm.DB, ids []uint) error {
	if len(ids) == 0 {
		return nil
	}
	var count int64
	if err := tx.Model(&model.User{}).Where("id IN ?", ids).Count(&count).Error; err != nil {
		return err
	}
	if count != int64(len(ids)) {
		return errors.New("one or more users do not exist")
	}
	return nil
}

func (gs *GroupService) ReplaceAnchors(groupId uint, ids []uint) error {
	return gs.replaceAnchors(groupId, ids, 0)
}

func (gs *GroupService) replaceAnchors(groupId uint, ids []uint, actorId uint) error {
	return gs.changeAnchors(groupId, ids, actorId, "replace")
}

func (gs *GroupService) ChangeAnchors(groupId uint, ids []uint, action string) error {
	return gs.changeAnchors(groupId, ids, 0, action)
}

func (gs *GroupService) changeAnchors(groupId uint, ids []uint, actorId uint, action string) error {
	if action == "" { action = "replace" }
	if action != "replace" && action != "add" && action != "remove" {
		return errors.New("invalid anchor operation")
	}
	ids = distinctUserIDs(ids)
	return DB.Transaction(func(tx *gorm.DB) error {
		group, err := lockMembershipGroup(tx, groupId)
		if err != nil { return err }
		if actorId != 0 {
			if _, err := requireGroupManagement(tx, group, actorId); err != nil { return err }
		}
		if group.Type != model.GroupTypeAnchor { return errors.New("group is not an anchor group") }
		if action == "remove" {
			if len(ids) == 0 { return nil }
			return tx.Where("group_id = ? AND user_id IN ?", groupId, ids).Delete(&model.GroupAnchor{}).Error
		}
		if len(ids) > 0 {
			var members []uint
			secondary := tx.Model(&model.GroupMembership{}).Select("user_id").Where("group_id = ?", groupId)
			if err := tx.Model(&model.User{}).Clauses(clause.Locking{Strength:"UPDATE"}).
				Where("id IN ? AND (group_id = ? OR id IN (?))", ids, groupId, secondary).
				Order("id").Pluck("id", &members).Error; err != nil { return err }
			if len(members) != len(ids) { return errors.New("请先将所选用户加入本组，再设置公共成员") }
		}
		if action == "replace" {
			if err := tx.Where("group_id = ?", groupId).Delete(&model.GroupAnchor{}).Error; err != nil { return err }
		}
		anchors := make([]model.GroupAnchor, 0, len(ids))
		for _, userID := range ids {
			anchors = append(anchors, model.GroupAnchor{GroupId: groupId, UserId: userID})
		}
		if len(anchors) == 0 {
			return nil
		}
		return tx.Clauses(clause.OnConflict{DoNothing:true}).CreateInBatches(&anchors, 200).Error
	})
}

func removeMemberships(tx *gorm.DB, groupId uint, ids []uint) error {
	if len(ids) == 0 {
		return nil
	}
	if groupId == 1 {
		var count int64
		if err := tx.Model(&model.User{}).Where("id IN ? AND group_id = ?", ids, groupId).Count(&count).Error; err != nil { return err }
		if count > 0 { return errors.New("移除默认分组成员前，请先更改该用户的主要分组") }
	}
	if err := tx.Where("group_id = ? AND user_id IN ?", groupId, ids).
		Delete(&model.GroupMembership{}).Error; err != nil {
		return err
	}
	if err := tx.Where("group_id = ? AND user_id IN ?", groupId, ids).Delete(&model.GroupAnchor{}).Error; err != nil {
		return err
	}
	// Every account retains its primary group. When a primary membership is
	// removed, assign the existing default group.
	if groupId == 1 {
		return nil
	}
	return tx.Model(&model.User{}).Where("group_id = ? AND id IN ?", groupId, ids).
		Update("group_id", 1).Error
}

func (gs *GroupService) ChangeMembers(groupId uint, ids []uint, action string) error {
	return gs.changeMembers(groupId, ids, action, 0)
}

func (gs *GroupService) changeMembers(groupId uint, ids []uint, action string, actorId uint) error {
	if action != "add" && action != "remove" && action != "replace" {
		return errors.New("invalid member operation")
	}
	ids = distinctUserIDs(ids)
	return DB.Transaction(func(tx *gorm.DB) error {
		group, err := lockMembershipGroup(tx, groupId)
		if actorId != 0 && errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrGroupManagement
		}
		if err != nil {
			return err
		}
		actorRole := model.GroupRoleOwner
		if actorId != 0 {
			actorRole, err = requireGroupManagement(tx, group, actorId)
			if err != nil { return err }
			if action == "replace" && group.OwnerUserId != 0 {
				ids = distinctUserIDs(append(ids, group.OwnerUserId))
			}
		}
		if err := confirmUsers(tx, ids); err != nil {
			return err
		}
		if action == "replace" {
			current, err := groupMembershipIDs(tx, groupId)
			if err != nil {
				return err
			}
			keep := make(map[uint]bool, len(ids))
			for _, id := range ids {
				keep[id] = true
			}
			var obsolete []uint
			existing := make(map[uint]bool, len(current))
			for _, id := range current {
				existing[id] = true
				if !keep[id] {
					obsolete = append(obsolete, id)
				}
			}
			if actorId != 0 {
				if err := checkGroupMemberRemoval(tx, group, actorId, actorRole, obsolete); err != nil { return err }
				changed := append([]uint{}, obsolete...)
				for _, id := range ids {
					if !existing[id] {
						changed = append(changed, id)
					}
				}
				if err := verifyNonAdminMembers(tx, changed, actorId); err != nil {
					return err
				}
			}
			if err := removeMemberships(tx, groupId, obsolete); err != nil {
				return err
			}
		} else {
			if actorId != 0 {
				if err := verifyNonAdminMembers(tx, ids, actorId); err != nil {
					return err
				}
			}
			if action == "remove" {
				if err := checkGroupMemberRemoval(tx, group, actorId, actorRole, ids); err != nil { return err }
				return removeMemberships(tx, groupId, ids)
			}
		}
		if len(ids) == 0 {
			return nil
		}
		var additional []uint
		if err := tx.Model(&model.User{}).Where("id IN ? AND group_id <> ?", ids, groupId).
			Pluck("id", &additional).Error; err != nil {
			return err
		}
		memberships := make([]model.GroupMembership, 0, len(additional))
		for _, id := range additional {
			memberships = append(memberships, model.GroupMembership{GroupId: groupId, UserId: id})
		}
		if len(memberships) == 0 {
			return nil
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&memberships, 200).Error
	})
}

func ParseGroupIDs(value string) ([]uint, error) {
	if strings.TrimSpace(value) == "" {
		return []uint{}, nil
	}
	ids := make([]uint, 0)
	for _, part := range strings.Split(value, ",") {
		id, err := strconv.ParseUint(strings.TrimSpace(part), 10, 32)
		if err != nil || id == 0 {
			return nil, fmt.Errorf("invalid group ID %q", part)
		}
		ids = append(ids, uint(id))
	}
	return distinctUserIDs(ids), nil
}

func (gs *GroupService) ValidateAutoGroupIDs(value string) ([]uint, error) {
	ids, err := ParseGroupIDs(value)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if gs.InfoById(id).Id == 0 {
			return nil, fmt.Errorf("group %d does not exist", id)
		}
	}
	return ids, nil
}

// AutoJoinOAuthGroups runs after a successful, verified OAuth/OIDC login.
func (gs *GroupService) AutoJoinOAuthGroups(userId uint, provider string) error {
	if userId == 0 { return errors.New("user ID is required") }
	return DB.Transaction(func(tx *gorm.DB) error {
		var oauth model.Oauth
		err := tx.Select("id", "auto_group_ids").Where("op = ?", provider).First(&oauth).Error
		if errors.Is(err, gorm.ErrRecordNotFound) { return nil }
		if err != nil { return err }
		ids, err := ParseGroupIDs(oauth.AutoGroupIds)
		if err != nil || len(ids) == 0 { return err }
		var groups []uint
		if err := tx.Model(&model.Group{}).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", ids).Order("id").Pluck("id", &groups).Error; err != nil { return err }
		var user model.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "group_id").First(&user, userId).Error; err != nil { return err }
		memberships := make([]model.GroupMembership,0,len(groups))
		for _, id := range groups {
			if id == user.GroupId { continue }
			memberships = append(memberships,model.GroupMembership{GroupId:id,UserId:userId})
		}
		if len(memberships) == 0 { return nil }
		return tx.Clauses(clause.OnConflict{DoNothing:true}).CreateInBatches(&memberships,200).Error
	})
}
