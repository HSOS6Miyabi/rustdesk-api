package admin

import (
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/request/admin"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	adResp "github.com/lejianwen/rustdesk-api/v2/http/response/admin"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/gorm"
	"strconv"
)

type User struct {
}

// Detail 管理员
// @Tags 用户
// @Summary 管理员详情
// @Description 管理员详情
// @Accept  json
// @Produce  json
// @Param id path int true "ID"
// @Success 200 {object} response.Response{data=model.User}
// @Failure 500 {object} response.Response
// @Router /admin/user/detail/{id} [get]
// @Security token
func (ct *User) Detail(c *gin.Context) {
	id := c.Param("id")
	iid, _ := strconv.Atoi(id)
	u := service.AllService.UserService.InfoById(uint(iid))
	if u.Id > 0 {
		if scopeAny,ok:=c.Get("adminRoleScope");ok {
			scope,valid:=scopeAny.(service.AdminRoleAccess)
			if !valid||!service.ScopeCanViewUser(scope,u.Id){
				response.Fail(c,403,"当前账户无权查看该记录")
				return
			}
		}
		response.Success(c, u)
		return
	}
	response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
	return
}

// Create 管理员
// @Tags 用户
// @Summary 创建管理员
// @Description 创建管理员
// @Accept  json
// @Produce  json
// @Param body body admin.UserForm true "管理员信息"
// @Success 200 {object} response.Response{data=model.User}
// @Failure 500 {object} response.Response
// @Router /admin/user/create [post]
// @Security token
func (ct *User) Create(c *gin.Context) {
	f := &admin.UserForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	if len(f.Password) < 8 || len(f.Password) > 72 {
		response.Fail(c, 101, "初始密码必须包含 8 至 72 个字符")
		return
	}
	if f.IsAdmin != nil && *f.IsAdmin && !service.AllService.UserService.IsAdmin(service.AllService.UserService.CurUser(c)) {
		response.Fail(c, 403, "只有系统管理员可以授予管理员权限")
		return
	}
	u := f.ToUser()
	u.Password = f.Password
	err := service.AllService.UserService.Create(u)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Success(c, nil)
}

// List 列表
// @Tags 用户
// @Summary 管理员列表
// @Description 管理员列表
// @Accept  json
// @Produce  json
// @Param page query int false "页码"
// @Param page_size query int false "页大小"
// @Param username query int false "账户"
// @Success 200 {object} response.Response{data=model.UserList}
// @Failure 500 {object} response.Response
// @Router /admin/user/list [get]
// @Security token
func (ct *User) List(c *gin.Context) {
	query := &admin.UserQuery{}
	if err := c.ShouldBindQuery(query); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	scope := service.AdminRoleAccess{Global: true}
	if value, exists := c.Get("adminRoleScope"); exists {
		var valid bool
		scope, valid = value.(service.AdminRoleAccess)
		if !valid || !scope.HasTargets() {
			response.Fail(c, 403, "当前账户无权查看该记录")
			return
		}
	}
	res, err := service.AllService.UserService.ListWithError(query.Page, query.PageSize, func(tx *gorm.DB) {
		if !scope.Global {
			service.ApplyAdminUserScope(tx, scope, "id")
		}
		service.DirectoryUserKeyword(tx,query.Keyword)
		if query.Username != "" {
			tx.Where("username like ?", "%"+query.Username+"%")
		}
	},query.SortBy,query.SortDir)
	if err != nil { response.Error(c, "数据库查询失败"); return }
	if err:=service.EnrichUserDeviceCounts(res.Users);err!=nil{response.Error(c,err.Error());return}
	response.Success(c, res)
}

// Update 编辑
// @Tags 用户
// @Summary 管理员编辑
// @Description 管理员编辑
// @Accept  json
// @Produce  json
// @Param body body admin.UserForm true "用户信息"
// @Success 200 {object} response.Response{data=model.User}
// @Failure 500 {object} response.Response
// @Router /admin/user/update [post]
// @Security token
func (ct *User) Update(c *gin.Context) {
	f := &admin.UserUpdateForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	if f.Id == 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	current := service.AllService.UserService.InfoById(f.Id)
	if !canModifyAccount(c, current) ||
		(f.IsAdmin != nil && *f.IsAdmin && !service.AllService.UserService.IsAdmin(service.AllService.UserService.CurUser(c))) ||
		(hasScopedManagementRole(c) && current.GroupId != f.GroupId) {
		response.Fail(c, 403, "当前账户无权修改此用户或变更其管理范围")
		return
	}
	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	u, fields := f.ToUpdate()
	err := service.AllService.UserService.Update(u, fields...)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Success(c, nil)
}

// Delete 删除
// @Tags 用户
// @Summary 管理员删除
// @Description 管理员编删除
// @Accept  json
// @Produce  json
// @Param body body admin.UserForm true "用户信息"
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/user/delete [post]
// @Security token
func (ct *User) Delete(c *gin.Context) {
	f := &admin.UserForm{}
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
	u := service.AllService.UserService.InfoById(f.Id)
	if u.Id != 0 && !canModifyAccount(c, u) {
		response.Fail(c, 403, "当前账户无权删除此用户")
		return
	}
	if u.Id > 0 {
		err := service.AllService.UserService.Delete(u)
		if err == nil {
			response.Success(c, nil)
			return
		}
		response.Fail(c, 101, err.Error())
		return
	}
	response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
}

// UpdatePassword 修改密码
// @Tags 用户
// @Summary 修改密码
// @Description 修改密码
// @Accept  json
// @Produce  json
// @Param body body admin.UserPasswordForm true "用户信息"
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/user/updatePassword [post]
// @Security token
func (ct *User) UpdatePassword(c *gin.Context) {
	f := &admin.UserPasswordForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	u := service.AllService.UserService.InfoById(f.Id)
	if u.Id == 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "ItemNotFound"))
		return
	}
	if !canModifyAccount(c, u) {
		response.Fail(c, 403, "当前账户无权重设此用户的密码")
		return
	}
	if f.Id == service.AllService.UserService.CurUser(c).Id {
		response.Fail(c, 101, "请在个人设置中修改自己的密码")
		return
	}
	err := service.AllService.UserService.UpdatePassword(u, f.Password)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Success(c, nil)
}

// Current 当前用户
// @Tags 用户
// @Summary 当前用户
// @Description 当前用户
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response{data=adResp.LoginPayload}
// @Failure 500 {object} response.Response
// @Router /admin/user/current [get]
// @Security token
func (ct *User) Current(c *gin.Context) {
	u := service.AllService.UserService.CurUser(c)
	token, _ := c.Get("token")
	t := token.(string)
	responseLoginSuccess(c, u, t)
}

// UpdateProfile changes only the authenticated account's profile.
func (ct *User) UpdateProfile(c *gin.Context) {
	var input struct {
		Username string `json:"username" binding:"required"`
		Nickname string `json:"nickname"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		response.Fail(c, 101, "请输入有效的用户名")
		return
	}
	current := service.AllService.UserService.CurUser(c)
	if current == nil || current.Id == 0 {
		response.Fail(c, 403, "请先登录")
		return
	}
	user, err := service.AllService.UserService.UpdateOwnProfile(current.Id, input.Username, input.Nickname)
	if err != nil {
		response.Fail(c, 101, err.Error())
		return
	}
	payload := &adResp.LoginPayload{}
	payload.FromUser(user)
	payload.RouteNames = service.AllService.UserService.RouteNames(user)
	response.Success(c, payload)
}

// ChangeCurPwd 修改当前用户密码
// @Tags 用户
// @Summary 修改当前用户密码
// @Description 修改当前用户密码
// @Accept  json
// @Produce  json
// @Param body body admin.ChangeCurPasswordForm true "用户信息"
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/user/changeCurPwd [post]
// @Security token
func (ct *User) ChangeCurPwd(c *gin.Context) {
	f := &admin.ChangeCurPasswordForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}

	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	u := service.AllService.UserService.CurUser(c)
	if u == nil || u.Id == 0 {
		response.Fail(c, 403, "请先登录")
		return
	}
	err := service.AllService.UserService.ChangeOwnPassword(u.Id, f.OldPassword, f.NewPassword)
	if errors.Is(err, service.ErrCurrentPasswordIncorrect) {
		response.Fail(c, 101, response.TranslateMsg(c, "OldPasswordError"))
		return
	}
	if errors.Is(err, service.ErrCurrentPasswordChanged) {
		response.Fail(c, 101, "账户密码已发生变化，请重新登录后再试")
		return
	}
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	response.Success(c, nil)
}

// MyOauth
// @Tags 用户
// @Summary 我的授权
// @Description 我的授权
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response{data=[]adResp.UserOauthItem}
// @Failure 500 {object} response.Response
// @Router /admin/user/myOauth [get]
// @Security token
func (ct *User) MyOauth(c *gin.Context) {
	u := service.AllService.UserService.CurUser(c)
	oal := service.AllService.OauthService.List(1, 100, nil)
	ops := make([]string, 0)
	for _, oa := range oal.Oauths {
		ops = append(ops, oa.Op)
	}
	uts := service.AllService.UserService.UserThirdsByUserId(u.Id)
	var res []*adResp.UserOauthItem
	for _, oa := range oal.Oauths {
		item := &adResp.UserOauthItem{
			Op: oa.Op,
		}
		for _, ut := range uts {
			if ut.Op == oa.Op {
				item.Status = 1
				break
			}
		}
		res = append(res, item)
	}
	response.Success(c, res)
}

// groupUsers
func (ct *User) GroupUsers(c *gin.Context) {
	var query admin.PageQuery
	if err := c.ShouldBindQuery(&query); err != nil { response.Fail(c,101,response.TranslateMsg(c,"ParamsError")); return }
	if query.PageSize == 0 { query.PageSize = service.MaxPageSize }
	user := service.AllService.UserService.CurUser(c)
	if user == nil || user.Id == 0 { response.Fail(c,403,response.TranslateMsg(c,"NeedLogin")); return }
	var where func(*gorm.DB)
	var groupWhere func(*gorm.DB)
	if !service.AllService.UserService.IsAdmin(user) {
		visible, err := service.AllService.GroupService.VisibleDirectoryUsers(user)
		if err != nil { response.Error(c,"数据库查询失败"); return }
		where = func(tx *gorm.DB) { tx.Where("users.id IN (?)",visible).Select("id","username","nickname","avatar","group_id","status") }
		groupWhere = func(tx *gorm.DB) { tx.Where("id IN (?)", service.DB.Model(&model.User{}).Select("group_id").Where("id IN (?)",visible)) }
	}
	aG, err := service.AllService.GroupService.ListWithError(query.Page, query.PageSize, groupWhere)
	if err != nil { response.Error(c,"数据库查询失败"); return }
	aU, err := service.AllService.UserService.ListWithError(query.Page, query.PageSize, where)
	if err != nil { response.Error(c,"数据库查询失败"); return }
	response.Success(c, gin.H{
		"groups": aG.Groups,
		"users":  aU.Users,
		"group_total": aG.Total,
		"user_total": aU.Total,
		"page": aU.Page,
		"page_size": aU.PageSize,
	})
}

// Register
func (ct *User) Register(c *gin.Context) {
	if !global.Config.App.Register {
		response.Fail(c, 101, response.TranslateMsg(c, "RegisterClosed"))
		return
	}
	f := &admin.RegisterForm{}
	if err := c.ShouldBindJSON(f); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		response.Fail(c, 101, errList[0])
		return
	}
	if f.Password != f.ConfirmPassword {
		response.Fail(c, 101, "两次输入的密码不一致")
		return
	}
	regStatus := model.StatusCode(global.Config.App.RegisterStatus)
	// 注册状态可能未配置，默认启用
	if regStatus != model.COMMON_STATUS_DISABLED && regStatus != model.COMMON_STATUS_ENABLE {
		regStatus = model.COMMON_STATUS_ENABLE
	}

	u := service.AllService.UserService.Register(f.Username, f.Email, f.Password, regStatus, f.Nickname)
	if u == nil || u.Id == 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed"))
		return
	}
	if regStatus == model.COMMON_STATUS_DISABLED {
		// 需要管理员审核
		response.Fail(c, 101, response.TranslateMsg(c, "RegisterSuccessWaitAdminConfirm"))
		return
	}
	// 注册成功后自动登录
	ut := service.AllService.UserService.Login(u, &model.LoginLog{
		UserId: u.Id,
		Client: model.LoginLogClientWebAdmin,
		Uuid:   "",
		Ip:     model.LoginHostIP(c.ClientIP()),
		Type:   model.LoginLogTypeAccount,
	})
	if ut == nil {
		response.Fail(c, 101, "账户已创建，自动登录失败，请使用新账户登录")
		return
	}
	responseLoginSuccess(c, u, ut.Token)
}
