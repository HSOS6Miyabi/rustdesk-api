package admin

import (
	"github.com/gin-gonic/gin"
	"errors"
	"github.com/lejianwen/rustdesk-api/v2/http/request/admin"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/gorm"
)

type UserToken struct {
}

// List 列表
// @Tags 登录凭证
// @Summary 登录凭证列表
// @Description 登录凭证列表
// @Accept  json
// @Produce  json
// @Param page query int false "页码"
// @Param page_size query int false "页大小"
// @Param user_id query int false "用户ID"
// @Success 200 {object} response.Response{data=model.UserTokenList}
// @Failure 500 {object} response.Response
// @Router /admin/user_token/list [get]
// @Security token
func (ct *UserToken) List(c *gin.Context) {
	query := &admin.LoginTokenQuery{}
	if err := c.ShouldBindQuery(query); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
    page,size:=query.Page,query.PageSize
    if page==0 {page=1}
    if size==0 {size=20}
    if size>100 {size=100}
    if query.UserId < 0 { response.Fail(c,101,"用户编号无效"); return }
    rows,total,err:=service.ListLoginSessions(uint(query.UserId),query.UserId==0,c.GetHeader("api-token"),page,size,query.SortBy,query.SortDir)
    if err!=nil {response.Fail(c,101,err.Error());return}
    response.Success(c,gin.H{"list":rows,"total":total,"page":page,"page_size":size})

}

// Delete 删除
// @Tags 登录凭证
// @Summary 登录凭证删除
// @Description 登录凭证删除
// @Accept  json
// @Produce  json
// @Param body body model.UserToken true "登录凭证信息"
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/user_token/delete [post]
// @Security token
func (ct *UserToken) Delete(c *gin.Context) {
	f := &model.UserToken{}
	if err := c.ShouldBindJSON(f); err != nil || f.Id == 0 {
		response.Fail(c, 101, "请选择有效的登录会话")
		return
	}
	ct.revokeSessions(c, []uint{f.Id})
}

// BatchDelete 批量删除
// @Tags 登录凭证
// @Summary 登录凭证批量删除
// @Description 登录凭证批量删除
// @Accept  json
// @Produce  json
// @Param body body admin.UserTokenBatchDeleteForm true "登录凭证信息"
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/user_token/batchDelete [post]
// @Security token
func (ct *UserToken) BatchDelete(c *gin.Context) {
	f := &admin.UserTokenBatchDeleteForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, "请选择有效的登录会话")
		return
	}
	ct.revokeSessions(c, f.Ids)
}

func (ct *UserToken) revokeSessions(c *gin.Context, ids []uint) {
	userService := service.AllService.UserService
	user := userService.CurUser(c)
	if user == nil || user.Id == 0 {
		response.Fail(c, 403, "请先登录")
		return
	}
	err := service.RevokeManagedLoginSessions(ids, userService.IsAdmin(user))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		response.Fail(c, 403, "部分登录会话不存在或当前账户无权结束")
		return
	}
	if err != nil { response.Fail(c,101,err.Error()); return }
	response.Success(c,nil)
}
