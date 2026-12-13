package admin

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/request/admin"
	adminReq "github.com/lejianwen/rustdesk-api/v2/http/request/admin"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
)

type Oauth struct {
}

// Info
func (o *Oauth) Info(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	code := c.Query("code")
	if code == "" {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	v := service.AllService.OauthService.GetOauthCache(code)
	if v == nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OauthExpired"))
		return
	}
	if v.Action != service.OauthActionTypeLogin || (v.UserId != 0 && v.UserId != service.AllService.UserService.CurUser(c).Id) {
		response.Fail(c, 101, response.TranslateMsg(c, "OauthExpired"))
		return
	}
	response.Success(c, authorizationDetails(v))
}

// authorizationDetails contains only the information displayed during consent.
func authorizationDetails(v *service.OauthCacheItem) gin.H {
	return gin.H{
		"id": v.Id, "op": v.Op, "action": v.Action,
		"device_name": v.DeviceName, "device_os": v.DeviceOs, "device_type": v.DeviceType,
		"name": v.Name, "username": v.Username, "email": v.Email,
		"authorized": v.UserId != 0,
		"can_bind":   v.Action == service.OauthActionTypeLogin && v.Op != model.OauthTypeWebauth && v.OpenId != "",
		"return_to":  service.SafeConsoleReturnPath(v.ReturnTo),
	}
}

func (o *Oauth) ToBind(c *gin.Context) {
	f := &adminReq.BindOauthForm{}
	err := c.ShouldBindJSON(f)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	if f.Op == model.OauthTypeWebauth {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	u := service.AllService.UserService.CurUser(c)

	utr := service.AllService.UserService.UserThirdInfo(u.Id, f.Op)
	if utr.Id > 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "OauthHasBindOtherUser"))
		return
	}

	var providerFingerprint string
	err, state, verifier, nonce, url := service.AllService.OauthService.BeginAuth(f.Op, &providerFingerprint)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, err.Error()))
		return
	}

	if err := service.AllService.OauthService.SetOauthCache(state, &service.OauthCacheItem{
		Action:   service.OauthActionTypeBind,
		Op:       f.Op,
		UserId:   u.Id,
		Verifier: verifier,
		Nonce:    nonce,
		ProviderFingerprint: providerFingerprint,
	}, 5*60); err != nil {
		response.Error(c, "无法保存授权状态，请重试")
		return
	}

	response.Success(c, gin.H{
		"code": state,
		"url":  url,
	})
}

// Confirm 确认授权登录
func (o *Oauth) Confirm(c *gin.Context) {
	j := &adminReq.OauthConfirmForm{}
	err := c.ShouldBindJSON(j)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	if j.Code == "" {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	v := service.AllService.OauthService.GetOauthCache(j.Code)
	if v == nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OauthExpired"))
		return
	}
	if v.Action != service.OauthActionTypeLogin || v.Op != model.OauthTypeWebauth || v.UserId != 0 || !global.Config.App.WebSso || v.DeviceType == model.LoginLogClientWebAdmin {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	u := service.AllService.UserService.CurUser(c)
	if u == nil || u.Id == 0 || !service.AllService.UserService.CheckUserEnable(u) {
		response.Fail(c, 403, response.TranslateMsg(c, "NeedLogin"))
		return
	}
	v.UserId = u.Id
	if err := service.AllService.OauthService.SetOauthCache(j.Code, v, 0); err != nil {
		response.Error(c, "无法更新授权状态，请重试")
		return
	}
	response.Success(c, authorizationDetails(v))
}

func (o *Oauth) BindConfirm(c *gin.Context) {
	j := &adminReq.OauthConfirmForm{}
	err := c.ShouldBindJSON(j)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	if j.Code == "" {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	oauthService := service.AllService.OauthService
	oauthCache := oauthService.GetOauthCache(j.Code)
	if oauthCache == nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OauthExpired"))
		return
	}
	if oauthCache.Action != service.OauthActionTypeLogin || oauthCache.Op == model.OauthTypeWebauth ||
		oauthCache.OpenId == "" || oauthCache.UserId != 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	if err := oauthService.ValidateProviderState(oauthCache); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OauthExpired"))
		return
	}
	oauthUser := oauthCache.ToOauthUser()
	user := service.AllService.UserService.CurUser(c)
	if user == nil || user.Id == 0 || !service.AllService.UserService.CheckUserEnable(user) {
		response.Fail(c, 403, response.TranslateMsg(c, "NeedLogin"))
		return
	}
	oauthCache.Action = service.OauthActionTypeProcessing
	if err := oauthService.SetOauthCache(j.Code, oauthCache, 0); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OauthExpired"))
		return
	}
	err = oauthService.BindOauthUser(user.Id, oauthUser, oauthCache.Op, oauthCache.ProviderFingerprint)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "BindFail"))
		return
	}

	// A login completed through manual binding uses the same profile refresh
	// as a login with a previously bound external identity.
	if err, refreshed := service.AllService.UserService.RegisterByOauth(oauthUser, oauthCache.Op, oauthCache.ProviderFingerprint); err != nil || refreshed == nil || refreshed.Id != user.Id {
		response.Fail(c, 101, response.TranslateMsg(c, "BindFail"))
		return
	}
	if err := service.AllService.GroupService.AutoJoinOAuthGroups(user.Id, oauthCache.Op); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "BindFail"))
		return
	}
	oauthCache.Action = service.OauthActionTypeLogin
	oauthCache.UserId = user.Id
	if err := oauthService.SetOauthCache(j.Code, oauthCache, 0); err != nil {
		response.Error(c, "无法更新授权状态，请重试")
		return
	}
	response.Success(c, authorizationDetails(oauthCache))
}

// Cancel ends a pending browser authorization request.
func (o *Oauth) Cancel(c *gin.Context) {
	var form adminReq.OauthConfirmForm
	if err := c.ShouldBindJSON(&form); err != nil || form.Code == "" {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	pending := service.AllService.OauthService.GetOauthCache(form.Code)
	if pending == nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OauthExpired"))
		return
	}
	if pending.Action != service.OauthActionTypeLogin || pending.UserId != 0 ||
		(pending.Op != model.OauthTypeWebauth && pending.OpenId == "") {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	if err := service.AllService.OauthService.ConsumeOauthCache(form.Code, pending); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OauthExpired"))
		return
	}
	response.Success(c, nil)
}

func (o *Oauth) Unbind(c *gin.Context) {
	f := &adminReq.UnBindOauthForm{}
	err := c.ShouldBindJSON(f)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	u := service.AllService.UserService.CurUser(c)
	utr := service.AllService.UserService.UserThirdInfo(u.Id, f.Op)
	if utr.Id == 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
		return
	}
	err = service.AllService.OauthService.UnBindOauthUser(u.Id, f.Op)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Success(c, nil)
}

// Detail Oauth
// @Tags Oauth
// @Summary Oauth详情
// @Description Oauth详情
// @Accept  json
// @Produce  json
// @Param id path int true "ID"
// @Success 200 {object} response.Response{data=model.Oauth}
// @Failure 500 {object} response.Response
// @Router /admin/oauth/detail/{id} [get]
// @Security token
func (o *Oauth) Detail(c *gin.Context) {
	id := c.Param("id")
	iid, _ := strconv.Atoi(id)
	u := service.AllService.OauthService.InfoById(uint(iid))
	if u.Id > 0 {
		u.ClientSecret = ""
		response.Success(c, u)
		return
	}
	response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
	return
}

// Create 创建Oauth
// @Tags Oauth
// @Summary 创建Oauth
// @Description 创建Oauth
// @Accept  json
// @Produce  json
// @Param body body admin.OauthForm true "Oauth信息"
// @Success 200 {object} response.Response{data=model.Oauth}
// @Failure 500 {object} response.Response
// @Router /admin/oauth/create [post]
// @Security token
func (o *Oauth) Create(c *gin.Context) {
	f := &admin.OauthForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	if strings.TrimSpace(f.ClientSecret) == "" {
		response.Fail(c, 101, "Client Secret is required")
		return
	}
	u := f.ToOauth()
	err := u.FormatOauthInfo()
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	ex := service.AllService.OauthService.InfoByOp(u.Op)
	if ex.Id > 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "ItemExists"))
		return
	}
	if _, err = service.AllService.GroupService.ValidateAutoGroupIDs(u.AutoGroupIds); err != nil {
		response.Fail(c, 101, err.Error())
		return
	}
	err = service.AllService.OauthService.Create(u)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Success(c, nil)
}

// List 列表
// @Tags Oauth
// @Summary Oauth列表
// @Description Oauth列表
// @Accept  json
// @Produce  json
// @Param page query int false "页码"
// @Param page_size query int false "页大小"
// @Success 200 {object} response.Response{data=model.OauthList}
// @Failure 500 {object} response.Response
// @Router /admin/oauth/list [get]
// @Security token
func (o *Oauth) List(c *gin.Context) {
	query := &admin.PageQuery{}
	if err := c.ShouldBindQuery(query); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	res, err := service.AllService.OauthService.ListWithError(query.Page, query.PageSize, nil, query.SortBy, query.SortDir)
	if err != nil { response.Fail(c, 101, "无法读取 OAuth 提供者"); return }
	for _, provider := range res.Oauths {
		provider.ClientSecret = ""
	}
	response.Success(c, res)
}

// Update 编辑
// @Tags Oauth
// @Summary Oauth编辑
// @Description Oauth编辑
// @Accept  json
// @Produce  json
// @Param body body admin.OauthForm true "Oauth信息"
// @Success 200 {object} response.Response{data=model.OauthList}
// @Failure 500 {object} response.Response
// @Router /admin/oauth/update [post]
// @Security token
func (o *Oauth) Update(c *gin.Context) {
	f := &admin.OauthForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	if f.Id == 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	u := f.ToOauth()
	existing := service.AllService.OauthService.InfoById(u.Id)
	if existing.Id == 0 {
		response.Fail(c, 101, "OAuth provider not found")
		return
	}
	if strings.TrimSpace(u.ClientSecret) == "" {
		u.ClientSecret = existing.ClientSecret
	}
	if _, err := service.AllService.GroupService.ValidateAutoGroupIDs(u.AutoGroupIds); err != nil {
		response.Fail(c, 101, err.Error())
		return
	}
	err := service.AllService.OauthService.Update(u)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Success(c, nil)
}

// Delete 删除
// @Tags Oauth
// @Summary Oauth删除
// @Description Oauth删除
// @Accept  json
// @Produce  json
// @Param body body admin.OauthForm true "Oauth信息"
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/oauth/delete [post]
// @Security token
func (o *Oauth) Delete(c *gin.Context) {
	f := &admin.OauthForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	id := f.Id
	errList := global.Validator.ValidVar(c, id, "required,gt=0")
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	u := service.AllService.OauthService.InfoById(f.Id)
	if u.Id > 0 {
		err := service.AllService.OauthService.Delete(u)
		if err == nil {
			response.Success(c, nil)
			return
		}
		response.Fail(c, 101, err.Error())
		return
	}
	response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
}
