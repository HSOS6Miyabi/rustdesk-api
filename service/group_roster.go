package service

import (
	"errors"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

type GroupRosterUser struct {
	Id uint `json:"id"`
	Username string `json:"username"`
	Nickname string `json:"nickname"`
	Avatar string `json:"avatar"`
	GroupRole int `json:"group_role"`
	IsAnchor bool `json:"is_anchor" gorm:"-"`
}

type GroupRosterPage struct {
	GroupId uint `json:"group_id"`
	UserIds []uint `json:"user_ids"`
	Users []GroupRosterUser `json:"users"`
	Total int64 `json:"total"`
	Page uint `json:"page"`
	PageSize uint `json:"page_size"`
}

// GroupRoster queries a page of existing group members. The public-member
// flag and role metadata are loaded for the accounts on that page only.
func (gs *GroupService) GroupRoster(groupId, page, size uint, keyword string, anchorsOnly bool) (*GroupRosterPage, error) {
	var group model.Group
	if err := DB.First(&group, groupId).Error; err != nil { return nil, err }
	if anchorsOnly && group.Type != model.GroupTypeAnchor { return nil, errors.New("group is not an anchor group") }
	page, size = NormalizePagination(page, size)
	if size > 100 { size = 100 }
	result := &GroupRosterPage{GroupId:groupId, Page:page, PageSize:size, UserIds:[]uint{}, Users:[]GroupRosterUser{}}
	query := DB.Model(&model.User{})
	if anchorsOnly {
		query = query.Where("id IN (?)", validGroupAnchors(DB).Select("user_id").Where("group_id = ?",groupId))
	} else {
		additional := DB.Model(&model.GroupMembership{}).Select("user_id").Where("group_id = ?",groupId)
		query = query.Where("(group_id = ? OR id IN (?))",groupId, additional)
	}
	query = directoryKeyword(query, keyword, "id", "username", "nickname")
	if err := query.Count(&result.Total).Error; err != nil { return nil, err }
	if err := query.Select("id, username, nickname, avatar").Order("username ASC, id ASC").Scopes(Paginate(page,size)).Scan(&result.Users).Error; err != nil { return nil, err }
	for _, row := range result.Users { result.UserIds = append(result.UserIds,row.Id) }
	if len(result.UserIds) == 0 { return result,nil }
	var memberships []model.GroupMembership
	if err := DB.Where("group_id = ? AND user_id IN ?",groupId,result.UserIds).Find(&memberships).Error; err != nil { return nil, err }
	roles := make(map[uint]int,len(memberships))
	for _, row := range memberships { roles[row.UserId] = row.GroupRole }
	anchors := make(map[uint]bool)
	if group.Type == model.GroupTypeAnchor {
		var ids []uint
		if err := validGroupAnchors(DB).Where("group_id = ? AND user_id IN ?", groupId,result.UserIds).Pluck("user_id",&ids).Error; err != nil { return nil, err }
		for _, id := range ids { anchors[id] = true }
	}
	for i := range result.Users {
		row := &result.Users[i]
		row.GroupRole = roles[row.Id]
		if row.Id == group.OwnerUserId { row.GroupRole = model.GroupRoleOwner }
		row.IsAnchor = anchors[row.Id]
		row.Avatar = (&model.User{IdModel:model.IdModel{Id:row.Id},Avatar:row.Avatar}).AvatarURL()
	}
	return result,nil
}

func (gs *GroupService) PersonalGroupRoster(userId, groupId, page, size uint, keyword string, anchorsOnly bool) (*GroupRosterPage,error) {
	if _, err := gs.PersonalGroup(userId,groupId); err != nil { return nil,err }
	return gs.GroupRoster(groupId,page,size,keyword,anchorsOnly)
}
