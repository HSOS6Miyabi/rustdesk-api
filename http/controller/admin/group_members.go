package admin

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
)

type groupMembersRequest struct {
	GroupId uint `json:"group_id" binding:"required"`
	UserIds []uint `json:"user_ids" binding:"required,dive,gt=0"`
	Action string `json:"action"`
}

type groupUser struct {
	Id uint `json:"id"`
	Username string `json:"username"`
	Nickname string `json:"nickname"`
	Avatar string `json:"avatar"`
	GroupRole int `json:"group_role"`
}

func memberGroupID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Query("group_id"), 10, 32)
	if err != nil || id == 0 {
		response.Fail(c, 101, "需要有效的群组 ID")
		return 0, false
	}
	return uint(id), true
}

func publicUsers(ids []uint) ([]groupUser, error) {
	users := make([]groupUser, 0)
	if len(ids) == 0 {
		return users, nil
	}
	err := service.DB.Model(&model.User{}).Select("id, username, nickname, avatar").
		Where("id IN ?", ids).Order("username").Find(&users).Error
	for i:=range users {users[i].Avatar=(&model.User{IdModel:model.IdModel{Id:users[i].Id},Avatar:users[i].Avatar}).AvatarURL()}
	return users, err
}

func groupRoster(groupId uint, ids []uint) ([]groupUser, error) {
	users, err := publicUsers(ids)
	if err != nil { return nil, err }
	roles, err := service.AllService.GroupService.GroupMemberRoles(groupId)
	if err != nil { return nil, err }
	for i := range users {
		users[i].GroupRole = roles[users[i].Id]
	}
	return users, nil
}

type groupRoleChangeRequest struct {
	UserId uint `json:"user_id" binding:"required"`
	Role *int `json:"role" binding:"required,gte=0,lte=2"`
}

type groupRolesRequest struct {
	GroupId uint `json:"group_id" binding:"required"`
	Changes []groupRoleChangeRequest `json:"changes" binding:"required,max=10000,dive"`
}

func (req *groupRolesRequest) roleChanges() []service.GroupRoleChange {
	changes := make([]service.GroupRoleChange, 0, len(req.Changes))
	for _, item := range req.Changes {
		changes = append(changes, service.GroupRoleChange{UserId: item.UserId, Role: *item.Role})
	}
	return changes
}

func (ct *Group) SetRoles(c *gin.Context) {
	var req groupRolesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, 101, err.Error()); return
	}
	if err := service.AllService.GroupService.ChangeGroupRoles(req.GroupId, req.roleChanges()); err != nil {
		response.Fail(c, 101, err.Error()); return
	}
	response.Success(c, nil)
}

// Optional pagination preserves the original roster response for older clients.
func groupRosterParams(c *gin.Context) (uint,uint,bool) {
	if c.Query("page") == "" && c.Query("page_size") == "" && c.Query("keyword") == "" { return 0,0,false }
	page,_ := strconv.ParseUint(c.DefaultQuery("page","1"),10,32)
	size,_ := strconv.ParseUint(c.DefaultQuery("page_size","100"),10,32)
	return uint(page),uint(size),true
}

func (ct *Group) Members(c *gin.Context) {
	id, ok := memberGroupID(c)
	if !ok { return }
	if page,size,paged := groupRosterParams(c); paged {
		result,err := service.AllService.GroupService.GroupRoster(id,page,size,c.Query("keyword"),false)
		if err != nil { response.Fail(c,101,err.Error()); return }
		response.Success(c,result)
		return
	}
	ids, err := service.AllService.GroupService.MemberIds(id)
	if err != nil { response.Fail(c, 101, err.Error()); return }
	users, err := groupRoster(id, ids)
	if err != nil { response.Fail(c, 101, err.Error()); return }
	response.Success(c, gin.H{"group_id": id, "user_ids": ids, "users": users})
}

func (ct *Group) BatchMembers(c *gin.Context) {
	var req groupMembersRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, 101, "参数无效: "+err.Error()); return
	}
	if len(req.UserIds) > 10000 {
		response.Fail(c, 101, "单次操作最多包含 10000 名用户"); return
	}
	if err := service.AllService.GroupService.ChangeMembers(req.GroupId, req.UserIds, req.Action); err != nil {
		response.Fail(c, 101, err.Error()); return
	}
	response.Success(c, nil)
}

func (ct *Group) Anchors(c *gin.Context) {
	id, ok := memberGroupID(c)
	if !ok { return }
	if page,size,paged := groupRosterParams(c); paged {
		result,err := service.AllService.GroupService.GroupRoster(id,page,size,c.Query("keyword"),true)
		if err != nil { response.Fail(c,101,err.Error()); return }
		response.Success(c,result)
		return
	}
	ids, err := service.AllService.GroupService.AnchorIds(id)
	if err != nil { response.Fail(c, 101, err.Error()); return }
	users, err := publicUsers(ids)
	if err != nil { response.Fail(c, 101, err.Error()); return }
	response.Success(c, gin.H{"group_id": id, "user_ids": ids, "users": users})
}

func (ct *Group) SetAnchors(c *gin.Context) {
	var req groupMembersRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, 101, "参数无效: "+err.Error()); return
	}
	if len(req.UserIds) > 10000 {
		response.Fail(c, 101, "单次操作最多包含 10000 名用户"); return
	}
	if err := service.AllService.GroupService.ChangeAnchors(req.GroupId, req.UserIds, req.Action); err != nil {
		response.Fail(c, 101, err.Error()); return
	}
	response.Success(c, nil)
}
