package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	apiReq "github.com/lejianwen/rustdesk-api/v2/http/request/api"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	apiResp "github.com/lejianwen/rustdesk-api/v2/http/response/api"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/gorm"
)

type Group struct{}

func directoryPage(c *gin.Context) (uint, uint, *gorm.DB, bool) {
	var q apiReq.UserListQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		response.Error(c, err.Error())
		return 0, 0, nil, false
	}
	if q.Current != 0 {
		if q.Page != 0 && q.Page != q.Current {
			response.Error(c, "Conflicting page parameters")
			return 0, 0, nil, false
		}
		q.Page = q.Current
	}
	if q.PageSize > service.MaxPageSize {
		response.Error(c, "pageSize exceeds maximum")
		return 0, 0, nil, false
	}
	if q.Page == 0 { q.Page = 1 }
	if q.PageSize == 0 { q.PageSize = 100 }
	visible, err := service.AllService.GroupService.VisibleDirectoryUsers(service.AllService.UserService.CurUser(c))
	if err != nil { directoryUnavailable(c, err); return 0, 0, nil, false }
	// The accessible parameter is a presence marker in the native client.
	// Directory grants apply to every request, regardless of this marker.
	if q.Status != nil {
		switch *q.Status {
		case 1:
			visible = visible.Where("users.status = ?", model.COMMON_STATUS_ENABLE)
		case 0, 2:
			visible = visible.Where("users.status <> ?", model.COMMON_STATUS_ENABLE)
		case -1:
			visible = visible.Where("1 = 0")
		default:
			response.Error(c, "Invalid status")
			return 0, 0, nil, false
		}
	}
	return q.Page, q.PageSize, visible, true
}

func directoryUnavailable(c *gin.Context, err error) {
	if service.Logger != nil { service.Logger.WithError(err).Warn("device directory query failed") }
	c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Directory unavailable"})
}

// Users returns the accounts accessible to the current RustDesk client.
// @Tags 群组
// @Param current query int false "页码"
// @Param page query int false "页码"
// @Param pageSize query int false "每页数量"
// @Param status query int false "状态"
// @Param accessible query string false "accessible"
// @Success 200 {object} response.DataResponse{data=[]apiResp.UserPayload}
// @Router /users [get]
// @Security BearerAuth
func (g *Group) Users(c *gin.Context) {
	page, size, visible, ok := directoryPage(c)
	if !ok { return }
	query := service.DB.Model(&model.User{}).Where("id IN (?)", visible)
	var total int64
	if err := query.Count(&total).Error; err != nil { directoryUnavailable(c, err); return }
	var users []model.User
	if err := query.Select("id", "username", "nickname", "avatar", "email", "is_admin", "status").
		Order("id ASC").Scopes(service.Paginate(page, size)).Find(&users).Error; err != nil {
		directoryUnavailable(c, err); return
	}
	data := make([]*apiResp.UserPayload, 0, len(users))
	for _, user := range users { data = append(data, (&apiResp.UserPayload{}).FromUser(&user)) }
	c.JSON(http.StatusOK, response.DataResponse{Total:uint(total), Data:data})
}

// Peers returns a page of accessible devices and their account and group names.
// @Tags 群组
// @Param current query int false "页码"
// @Param page query int false "页码"
// @Param pageSize query int false "每页数量"
// @Param status query int false "所有者账户状态"
// @Param accessible query string false "accessible"
// @Success 200 {object} response.DataResponse
// @Router /peers [get]
// @Security BearerAuth
func (g *Group) Peers(c *gin.Context) {
	page, size, visible, ok := directoryPage(c)
	if !ok { return }
	query := service.DB.Model(&model.Peer{}).Where("peers.user_id IN (?)", visible)
	var total int64
	if err := query.Count(&total).Error; err != nil { directoryUnavailable(c, err); return }
	var rows []struct {
		model.Peer `gorm:"embedded"`
		OwnerName string `gorm:"column:owner_name"`
		GroupName string `gorm:"column:directory_group_name"`
		OwnerStatus model.StatusCode `gorm:"column:owner_status"`
	}
	if err := query.Select("peers.row_id, peers.id, peers.hostname, peers.os, peers.username, peers.note, users.username AS owner_name, users.status AS owner_status, COALESCE(device_groups.name, '') AS directory_group_name").
		Joins("JOIN users ON users.id = peers.user_id").
		Joins("LEFT JOIN device_groups ON device_groups.id = peers.group_id").
		Order("peers.row_id ASC").Scopes(service.Paginate(page, size)).Scan(&rows).Error; err != nil {
		directoryUnavailable(c, err); return
	}
	data := make([]*apiResp.GroupPeerPayload, 0, len(rows))
	for _, row := range rows {
		item := &apiResp.GroupPeerPayload{}
		item.FromPeer(&row.Peer, row.OwnerName, row.GroupName)
		if row.OwnerStatus == model.COMMON_STATUS_ENABLE { item.Status = 1 }
		data = append(data, item)
	}
	c.JSON(http.StatusOK, response.DataResponse{Total:uint(total), Data:data})
}

// Device lists the groups containing accessible devices.
// @Tags 群组
// @Param current query int false "页码"
// @Param page query int false "页码"
// @Param pageSize query int false "每页数量"
// @Success 200 {object} response.DataResponse
// @Router /device-group/accessible [get]
// @Security BearerAuth
func (g *Group) Device(c *gin.Context) {
	page, size, visible, ok := directoryPage(c)
	if !ok { return }
	groups := service.DB.Model(&model.Peer{}).Select("group_id").
		Where("group_id > 0 AND user_id IN (?)", visible)
	query := service.DB.Model(&model.DeviceGroup{}).Where("id IN (?)", groups)
	var total int64
	if err := query.Count(&total).Error; err != nil { directoryUnavailable(c, err); return }
	rows := make([]model.DeviceGroup, 0)
	if err := query.Select("id", "name").Order("id ASC").Scopes(service.Paginate(page, size)).Find(&rows).Error; err != nil {
		directoryUnavailable(c, err); return
	}
	c.JSON(http.StatusOK, response.DataResponse{Total:uint(total), Data:rows})
}
