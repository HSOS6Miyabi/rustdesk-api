package service

import (
	"errors"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrGroupManagement = errors.New("您没有管理该群组的权限")
var ErrGroupRoleManagement = errors.New("您没有设置群组管理员的权限")

type GroupRoleChange struct {
	UserId uint
	Role   int
}

func groupRole(tx *gorm.DB, group *model.Group, userId uint) (int, error) {
	if userId == 0 {
		return model.GroupRoleMember, nil
	}
	if group.OwnerUserId == userId {
		return model.GroupRoleOwner, nil
	}
	var membership model.GroupMembership
	err := tx.Where("group_id = ? AND user_id = ?", group.Id, userId).Take(&membership).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.GroupRoleMember, nil
	}
	if err != nil {
		return model.GroupRoleMember, err
	}
	switch membership.GroupRole {
	case model.GroupRoleAdmin, model.GroupRoleSeniorAdmin:
		return membership.GroupRole, nil
	default:
		return model.GroupRoleMember, nil
	}
}

func requireGroupManagement(tx *gorm.DB, group *model.Group, actorId uint) (int, error) {
	role, err := groupRole(tx, group, actorId)
	if err != nil {
		return role, err
	}
	if role < model.GroupRoleAdmin {
		return role, ErrGroupManagement
	}
	return role, nil
}

func groupMemberRoles(tx *gorm.DB, group *model.Group) (map[uint]int, error) {
	return groupMemberRolesFor(tx, group, nil)
}

func groupMemberRolesFor(tx *gorm.DB, group *model.Group, ids []uint) (map[uint]int, error) {
	roles := make(map[uint]int)
	if ids != nil && len(ids) == 0 { return roles,nil }
	var memberships []model.GroupMembership
	query := tx.Where("group_id = ? AND group_role IN ?", group.Id,
		[]int{model.GroupRoleAdmin, model.GroupRoleSeniorAdmin})
	if ids != nil { query = query.Where("user_id IN ?", ids) }
	if err := query.Find(&memberships).Error; err != nil {
		return nil, err
	}
	for _, membership := range memberships {
		roles[membership.UserId] = membership.GroupRole
	}
	if group.OwnerUserId != 0 {
		roles[group.OwnerUserId] = model.GroupRoleOwner
	}
	return roles, nil
}

func (gs *GroupService) GroupMemberRoles(groupId uint) (map[uint]int, error) {
	var group model.Group
	if err := DB.First(&group, groupId).Error; err != nil {
		return nil, err
	}
	return groupMemberRoles(DB, &group)
}

func enrichPersonalGroupRoles(userId uint, groups []*model.Group) error {
	if len(groups) == 0 {
		return nil
	}
	ids := make([]uint, 0, len(groups))
	for _, group := range groups {
		ids = append(ids, group.Id)
	}
	var memberships []model.GroupMembership
	if err := DB.Where("user_id = ? AND group_id IN ? AND group_role IN ?", userId, ids,
		[]int{model.GroupRoleAdmin, model.GroupRoleSeniorAdmin}).Find(&memberships).Error; err != nil {
		return err
	}
	roles := make(map[uint]int, len(memberships))
	for _, membership := range memberships {
		roles[membership.GroupId] = membership.GroupRole
	}
	for _, group := range groups {
		group.PersonalRole = roles[group.Id]
		if group.OwnerUserId == userId {
			group.PersonalRole = model.GroupRoleOwner
		}
	}
	return nil
}

// checkGroupMemberRemoval runs while the group is locked. Membership removal
// also removes its delegated role, so it must obey the role management rules.
func checkGroupMemberRemoval(tx *gorm.DB, group *model.Group, actorId uint, actorRole int, ids []uint) error {
	if actorId == 0 || len(ids) == 0 {
		return nil
	}
	roles, err := groupMemberRolesFor(tx, group, ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if group.OwnerUserId == id || (actorRole == model.GroupRoleSeniorAdmin && id == actorId) ||
			(actorRole == model.GroupRoleAdmin && roles[id] >= model.GroupRoleAdmin) {
			return ErrGroupRoleManagement
		}
	}
	return nil
}

func (gs *GroupService) ChangePersonalGroupRoles(actorId, groupId uint, changes []GroupRoleChange) error {
	if actorId == 0 {
		return ErrGroupManagement
	}
	return gs.changeGroupRoles(actorId, groupId, changes)
}

func (gs *GroupService) ChangeGroupRoles(groupId uint, changes []GroupRoleChange) error {
	return gs.changeGroupRoles(0, groupId, changes)
}

func (gs *GroupService) changeGroupRoles(actorId, groupId uint, changes []GroupRoleChange) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		group, err := lockMembershipGroup(tx, groupId)
		if err != nil {
			return err
		}
		actorRole := model.GroupRoleOwner
		if actorId != 0 {
			actorRole, err = requireGroupManagement(tx, group, actorId)
			if err != nil {
				return err
			}
			if actorRole < model.GroupRoleSeniorAdmin {
				return ErrGroupRoleManagement
			}
		}
		seen := make(map[uint]bool, len(changes))
		targets := make([]uint,0,len(changes))
		for _, change := range changes {
			if change.UserId == 0 || seen[change.UserId] ||
				change.Role < model.GroupRoleMember || change.Role > model.GroupRoleSeniorAdmin {
				return errors.New("无效的群组管理员设置，请选择本组成员")
			}
			seen[change.UserId] = true
			targets = append(targets, change.UserId)
		}
		if len(targets) == 0 { return nil }
		// Validate and lock only the affected accounts; the group lock
		// already serializes membership and role changes.
		var users []model.User
		additional := tx.Model(&model.GroupMembership{}).Select("user_id").Where("group_id = ?",groupId)
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").
			Where("id IN ? AND (group_id = ? OR id IN (?))", targets,groupId,additional).Order("id").Find(&users).Error; err != nil {
			return err
		}
		if len(users) != len(targets) {
			return errors.New("无效的群组管理员设置，请选择本组成员")
		}
		roles,err:=groupMemberRolesFor(tx,group,targets)
		if err!=nil { return err }
		for _,change:=range changes {
			if change.UserId == group.OwnerUserId ||
				(actorRole == model.GroupRoleSeniorAdmin && change.UserId == actorId && change.Role != roles[change.UserId]) {
				return ErrGroupRoleManagement
			}
		}
		var demoted []uint
		var memberships []model.GroupMembership
		for _, change := range changes {
			if roles[change.UserId] == change.Role {
				continue
			}
			if change.Role == model.GroupRoleMember {
				demoted = append(demoted, change.UserId)
				continue
			}
			memberships = append(memberships, model.GroupMembership{GroupId: groupId, UserId: change.UserId, GroupRole: change.Role})
		}
		if len(demoted) > 0 {
			if err := tx.Model(&model.GroupMembership{}).
				Where("group_id = ? AND user_id IN ?", groupId, demoted).
				Update("group_role", model.GroupRoleMember).Error; err != nil {
				return err
			}
		}
		if len(memberships) == 0 {
			return nil
		}
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "group_id"}, {Name: "user_id"}},
			DoUpdates: clause.AssignmentColumns([]string{"group_role"}),
		}).CreateInBatches(&memberships, 200).Error
	})
}
