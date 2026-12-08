package my

import (
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/http/request/admin"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/gorm"
	"time"
	"strings"
	"unicode/utf8"
	"github.com/lejianwen/rustdesk-api/v2/model"
)

type Peer struct {
}

// List 列表
// @Tags 我的设备
// @Summary 设备列表
// @Description 设备列表
// @Accept  json
// @Produce  json
// @Param page query int false "页码"
// @Param page_size query int false "页大小"
// @Param time_ago query int false "时间"
// @Param id query string false "ID"
// @Param hostname query string false "主机名"
// @Param uuids query string false "uuids 用逗号分隔"
// @Success 200 {object} response.Response{data=model.PeerList}
// @Failure 500 {object} response.Response
// @Router /admin/my/peer/list [get]
// @Security token
func (ct *Peer) List(c *gin.Context) {
	query := &admin.PeerQuery{}
	if err := c.ShouldBindQuery(query); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	u := service.AllService.UserService.CurUser(c)
	res, err := service.AllService.PeerService.ListWithError(query.Page, query.PageSize, func(tx *gorm.DB) {
		tx.Where("user_id = ?", u.Id)
		service.DirectoryPeerKeyword(tx,query.Keyword)
		service.DirectoryPeerTime(tx, query.TimeAgo, time.Now().Unix())
		if query.Id != "" {
			tx.Where("id like ?", "%"+query.Id+"%")
		}
		if query.Hostname != "" {
			tx.Where("hostname like ?", "%"+query.Hostname+"%")
		}
		if query.Uuids != "" {
			service.DirectoryPeerUUIDs(tx, query.Uuids)
		}
		if query.Username != "" {
			tx.Where("username LIKE ?", "%"+query.Username+"%")
		}
		if query.Ip != "" {
			tx.Where("last_online_ip LIKE ?", "%"+query.Ip+"%")
		}
		if query.Alias != "" {
			tx.Where("alias LIKE ?", "%"+query.Alias+"%")
		}
	},query.SortBy,query.SortDir)
	if err != nil { response.Error(c, "数据库查询失败"); return }
	response.Success(c, res)
}

func (ct *Peer) Update(c *gin.Context) {
	var input struct {
		RowId uint    `json:"row_id"`
		Alias *string `json:"alias"`
		Note  *string `json:"note"`
	}
	if err := c.ShouldBindJSON(&input); err != nil || input.RowId == 0 {
		response.Fail(c, 101, "请填写有效的设备记录编号")
		return
	}
	updates := make(map[string]interface{}, 2)
	for _, field := range []struct {
		column string
		value  *string
		limit  int
	}{
		{"alias", input.Alias, 128},
		{"note", input.Note, 4096},
	} {
		if field.value == nil {
			continue
		}
		value := strings.TrimSpace(*field.value)
		if utf8.RuneCountInString(value) > field.limit {
			response.Fail(c, 101, "设备备注的长度超出限制")
			return
		}
		updates[field.column] = value
	}
	if len(updates) == 0 {
		response.Fail(c, 101, "请提交需要修改的设备别名或备注")
		return
	}
	user := service.AllService.UserService.CurUser(c)
	result := service.DB.Model(&model.Peer{}).
		Where("row_id = ? AND user_id = ?", input.RowId, user.Id).
		Updates(updates)
	if result.Error != nil {
		response.Error(c, result.Error.Error())
		return
	}
	if result.RowsAffected == 0 {
		// Some databases report zero affected rows for an unchanged value.
		var count int64
		if err := service.DB.Model(&model.Peer{}).
			Where("row_id = ? AND user_id = ?", input.RowId, user.Id).Count(&count).Error; err != nil {
			response.Error(c, err.Error())
			return
		}
		if count == 0 {
			response.Fail(c, 403, "您没有修改该设备的权限")
			return
		}
	}
	response.Success(c, nil)
}

func (ct *Peer) Delete(c *gin.Context) {
	var input struct { RowId uint `json:"row_id"` }
	if err := c.ShouldBindJSON(&input); err != nil || input.RowId == 0 {
		response.Fail(c,101,"请填写有效的设备记录编号")
		return
	}
	user := service.AllService.UserService.CurUser(c)
	err := service.AllService.PeerService.DeleteInScope([]uint{input.RowId}, service.AdminRoleAccess{UserIDs: []uint{user.Id}})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		response.Fail(c, 403, "您没有删除该设备的权限")
		return
	}
	if err != nil {
		response.Error(c, err.Error())
		return
	}
	response.Success(c, nil)
}
