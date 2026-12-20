package api

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/request/api"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	apiResp "github.com/lejianwen/rustdesk-api/v2/http/response/api"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/lejianwen/rustdesk-api/v2/utils"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

type Oauth struct {
}

// OidcAuth
// @Tags Oauth
// @Summary OidcAuth
// @Description OidcAuth
// @Accept  json
// @Produce  json
// @Success 200 {object} apiResp.LoginRes
// @Failure 500 {object} response.ErrorResponse
// @Router /oidc/auth [post]
func (o *Oauth) OidcAuth(c *gin.Context) {
	f := &api.OidcAuthRequest{}
	err := c.ShouldBindJSON(&f)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}

	if f.DeviceInfo.Type == model.LoginLogClientWebAdmin || (f.Op == model.OauthTypeWebauth && (f.Id == "" || f.Uuid == "")) {
		response.Error(c, response.TranslateMsg(c, "ParamsError"))
		return
	}
	c.Header("Cache-Control", "no-store")
	oauthService := service.AllService.OauthService

	var providerFingerprint string
	err, state, verifier, nonce, url := oauthService.BeginAuth(f.Op, &providerFingerprint)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, err.Error()))
		return
	}

	if err := service.AllService.OauthService.SetOauthCache(state, &service.OauthCacheItem{
		Action:     service.OauthActionTypeLogin,
		Id:         f.Id,
		Op:         f.Op,
		Uuid:       f.Uuid,
		DeviceName: f.DeviceInfo.Name,
		DeviceOs:   f.DeviceInfo.Os,
		DeviceType: f.DeviceInfo.Type,
		Verifier:   verifier,
		Nonce:      nonce,
		ProviderFingerprint: providerFingerprint,
	}, 5*60); err != nil {
		response.Error(c, "无法保存授权状态，请重试")
		return
	}
	//fmt.Println("code url", code, url)
	c.JSON(http.StatusOK, gin.H{
		"code": state,
		"url":  url,
	})
}

func (o *Oauth) OidcAuthQueryPre(c *gin.Context, browser ...bool) (*model.User, *model.UserToken) {
	c.Header("Cache-Control", "no-store")
	var u *model.User
	var ut *model.UserToken
	q := &api.OidcAuthQuery{}

	// 解析查询参数并处理错误
	if err := c.ShouldBindQuery(q); err != nil {
		response.Error(c, response.TranslateMsg(c, "ParamsError")+": "+err.Error())
		return nil, nil
	}

	// 获取 OAuth 缓存
	v := service.AllService.OauthService.GetOauthCache(q.Code)
	if v == nil {
		response.Error(c, response.TranslateMsg(c, "OauthExpired"))
		return nil, nil
	}

	isBrowser := len(browser) != 0 && browser[0]
	if v.Action != service.OauthActionTypeLogin || isBrowser != (v.DeviceType == model.LoginLogClientWebAdmin) ||
		(!isBrowser && (q.Id != v.Id || q.Uuid != v.Uuid)) ||
		(v.Op == model.OauthTypeWebauth && !global.Config.App.WebSso) {
		response.Error(c, response.TranslateMsg(c, "ParamsError"))
		return nil, nil
	}

	if err := service.AllService.OauthService.ValidateProviderState(v); err != nil {
		response.Error(c, response.TranslateMsg(c, "OauthExpired"))
		return nil, nil
	}

	// 如果 UserId 为 0，说明还在授权中
	if v.UserId == 0 {
		//fix: 1.4.2 webclient oidc
		c.JSON(http.StatusOK, gin.H{"message": "Authorization in progress, please login and bind", "error": "No authed oidc is found"})
		return nil, nil
	}

	// 获取用户信息
	u = service.AllService.UserService.InfoById(v.UserId)
	if u == nil || u.Id == 0 {
		response.Error(c, response.TranslateMsg(c, "UserNotFound"))
		return nil, nil
	}

	if !service.AllService.UserService.CheckUserEnable(u) {
		response.Error(c, response.TranslateMsg(c, "UserDisabled"))
		return nil, nil
	}

	if v.Op != model.OauthTypeWebauth {
		bound, err := service.AllService.UserService.InfoByOauthIdWithError(v.Op, v.OpenId)
		if err != nil || bound == nil || bound.Id != u.Id {
			response.Error(c, response.TranslateMsg(c, "OauthExpired"))
			return nil, nil
		}
	}

	// 删除 OAuth 缓存
	if err := service.AllService.OauthService.ConsumeOauthCache(q.Code, v); err != nil {
		response.Error(c, response.TranslateMsg(c, "OauthExpired"))
		return nil, nil
	}

	// 创建登录日志并生成用户令牌
	ut = service.AllService.UserService.Login(u, &model.LoginLog{
		UserId:   u.Id,
		Client:   v.DeviceType,
		DeviceId: v.Id,
		Uuid:     v.Uuid,
		Ip:       model.LoginHostIP(c.ClientIP()),
		Type:     model.LoginLogTypeOauth,
		Platform: v.DeviceOs,
	})

	if ut == nil {
		response.Error(c, response.TranslateMsg(c, "LoginFailed"))
		return nil, nil
	}

	// 返回用户令牌
	return u, ut
}

// OidcAuthQuery
// @Tags Oauth
// @Summary OidcAuthQuery
// @Description OidcAuthQuery
// @Accept  json
// @Produce  json
// @Success 200 {object} apiResp.LoginRes
// @Failure 500 {object} response.ErrorResponse
// @Router /oidc/auth-query [get]
func (o *Oauth) OidcAuthQuery(c *gin.Context) {
	u, ut := o.OidcAuthQueryPre(c)
	if u == nil || ut == nil {
		return
	}
	c.JSON(http.StatusOK, apiResp.LoginRes{
		AccessToken: ut.Token,
		Type:        "access_token",
		User:        *(&apiResp.UserPayload{}).FromUser(u),
	})
}

func webAdminOAuthCompletionURL(state, returnTo string) string {
	params := url.Values{}
	params.Set("code", state)
	safe := service.SafeConsoleReturnPath(returnTo)
	if strings.HasPrefix(safe, "/_admin/#/oauth/") {
		params.Set("return", "authorization")
		params.Set("authorization", strings.TrimPrefix(safe, "/_admin/#"))
		return "/_admin/#/oidc/complete?" + params.Encode()
	}
	if safe != "" {
		params.Set("return", "webclient2")
		if parsed, err := url.Parse(safe); err == nil {
			for _, key := range []string{"id", "name"} {
				if value := parsed.Query().Get(key); value != "" {
					params.Set(key, value)
				}
			}
		}
	}
	return "/_admin/#/oidc/complete?" + params.Encode()
}

// OauthCallback 回调
// @Tags Oauth
// @Summary OauthCallback
// @Description OauthCallback
// @Accept  json
// @Produce  json
// @Success 200 {object} apiResp.LoginRes
// @Failure 500 {object} response.ErrorResponse
// @Router /oidc/callback [get]
func (o *Oauth) OauthCallback(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	state := c.Query("state")
	if state == "" {
		renderOAuthResult(c, false, gin.H{
			"message":     "ParamIsEmpty",
			"sub_message": "state",
		})
		return
	}
	cacheKey := state
	oauthService := service.AllService.OauthService
	//从缓存中获取
	oauthCache := oauthService.GetOauthCache(cacheKey)
	if oauthCache == nil {
		renderOAuthResult(c, false, gin.H{
			"message": "OauthExpired",
		})
		return
	}
	if oauthCache.Op == model.OauthTypeWebauth || (oauthCache.Action != service.OauthActionTypeLogin && oauthCache.Action != service.OauthActionTypeBind) ||
		(oauthCache.Action == service.OauthActionTypeLogin && (oauthCache.UserId != 0 || oauthCache.OpenId != "")) {
		renderOAuthResult(c, false, gin.H{"message": "OauthExpired"})
		return
	}
	if err := oauthService.ValidateProviderState(oauthCache); err != nil {
		renderOAuthResult(c, false, gin.H{"message": "OauthExpired"})
		return
	}
	nonce := oauthCache.Nonce
	op := oauthCache.Op
	action := oauthCache.Action
	verifier := oauthCache.Verifier
	oauthCache.Action = service.OauthActionTypeProcessing
	if err := oauthService.SetOauthCache(cacheKey, oauthCache, 0); err != nil {
		renderOAuthResult(c, false, gin.H{"message": "OauthExpired"})
		return
	}
	var user *model.User
	// 获取用户信息
	code := c.Query("code")
	err, oauthUser := oauthService.Callback(code, verifier, op, nonce, oauthCache.ProviderFingerprint)
	if err != nil {
		renderOAuthResult(c, false, gin.H{
			"message":     "OauthFailed",
			"sub_message": err.Error(),
		})
		return
	}
	if oauthUser == nil || oauthUser.OpenId == "" {
		renderOAuthResult(c, false, gin.H{"message": "OauthFailed"})
		return
	}
	if err := oauthService.ValidateProviderState(oauthCache); err != nil {
		renderOAuthResult(c, false, gin.H{"message": "OauthExpired"})
		return
	}
	oauthCache.Action = action
	oauthCache.UpdateFromOauthUser(oauthUser)
	userId := oauthCache.UserId
	openid := oauthUser.OpenId
	if action == service.OauthActionTypeBind {

		//fmt.Println("bind", ty, userData)
		// 检查此openid是否已经绑定过
		utr := oauthService.UserThirdInfo(op, openid)
		if utr.UserId > 0 {
			renderOAuthResult(c, false, gin.H{
				"message": "OauthHasBindOtherUser",
			})
			return
		}
		//绑定
		user = service.AllService.UserService.InfoById(userId)
		if user == nil || user.Id == 0 || !service.AllService.UserService.CheckUserEnable(user) {
			renderOAuthResult(c, false, gin.H{
				"message": "ItemNotFound",
			})
			return
		}
		if err := oauthService.ConsumeOauthCache(cacheKey, oauthCache); err != nil {
			renderOAuthResult(c, false, gin.H{"message": "OauthExpired"})
			return
		}
		//绑定
		err := oauthService.BindOauthUser(userId, oauthUser, op, oauthCache.ProviderFingerprint)
		if err != nil {
			renderOAuthResult(c, false, gin.H{
				"message": "BindFail",
			})
			return
		}
		renderOAuthResult(c, true, gin.H{
			"message": "BindSuccess",
		})
		return

	} else if action == service.OauthActionTypeLogin {
		//登录
		if userId != 0 {
			renderOAuthResult(c, false, gin.H{
				"message": "OauthHasBeenSuccess",
			})
			return
		}
		user, err = service.AllService.UserService.InfoByOauthIdWithError(op, openid)
		if err != nil { renderOAuthResult(c, false, gin.H{"message": "OauthFailed"}); return }
		if user == nil {
			oauthConfig := oauthService.InfoByOp(op)
			if oauthConfig.Id == 0 || oauthConfig.AutoRegister == nil || !*oauthConfig.AutoRegister {
				//c.String(http.StatusInternalServerError, "还未绑定用户，请先绑定")
				oauthCache.UpdateFromOauthUser(oauthUser)
				if err := oauthService.SetOauthCache(cacheKey, oauthCache, 0); err != nil {
					renderOAuthResult(c, false, gin.H{"message": "OauthExpired"})
					return
				}
				c.Redirect(http.StatusFound, "/_admin/#/oauth/bind/"+cacheKey)
				return
			}

		}
		// Synchronize the profile for both newly registered and bound accounts.
		err, user = service.AllService.UserService.RegisterByOauth(oauthUser, op, oauthCache.ProviderFingerprint)
		if err != nil {
			renderOAuthResult(c, false, gin.H{"message": err.Error()})
			return
		}
		if user == nil || user.Id == 0 || !service.AllService.UserService.CheckUserEnable(user) {
			renderOAuthResult(c, false, gin.H{"message": "UserDisabled"})
			return
		}
		if err := service.AllService.GroupService.AutoJoinOAuthGroups(user.Id, op); err != nil {
			renderOAuthResult(c, false, gin.H{"message": err.Error()})
			return
		}
		oauthCache.UserId = user.Id
		if err := oauthService.SetOauthCache(cacheKey, oauthCache, 0); err != nil {
			renderOAuthResult(c, false, gin.H{"message": "OauthExpired"})
			return
		}
		// 如果是webadmin，登录成功后跳转到webadmin
		if oauthCache.DeviceType == model.LoginLogClientWebAdmin {
			/*service.AllService.UserService.Login(u, &model.LoginLog{
				UserId:   u.Id,
				Client:   "webadmin",
				Uuid:     "", //must be empty
				Ip:       model.LoginHostIP(c.ClientIP()),
				Type:     model.LoginLogTypeOauth,
				Platform: oauthService.DeviceOs,
			})*/
			c.Redirect(http.StatusFound, webAdminOAuthCompletionURL(cacheKey, oauthCache.ReturnTo))
			return
		}
		renderOAuthResult(c, true, gin.H{
			"message": "OauthSuccess",
		})
		return
	} else {
		renderOAuthResult(c, false, gin.H{
			"message": "ParamsError",
		})
		return
	}

}

type MessageParams struct {
	Lang  string `json:"lang" form:"lang"`
	Title string `json:"title" form:"title"`
	Msg   string `json:"msg" form:"msg"`
}

func (o *Oauth) Message(c *gin.Context) {
	mp := &MessageParams{}
	if err := c.ShouldBindQuery(mp); err != nil {
		return
	}
	localizer := global.Localizer(mp.Lang)
	res := ""
	if mp.Title != "" {
		title, err := localizer.LocalizeMessage(&i18n.Message{
			ID: mp.Title,
		})
		if err == nil {
			res = utils.StringConcat(";title='", title, "';")
		}

	}
	if mp.Msg != "" {
		msg, err := localizer.LocalizeMessage(&i18n.Message{
			ID: mp.Msg,
		})
		if err == nil {
			res = utils.StringConcat(res, "msg = '", msg, "';")
		}
	}

	//返回js内容
	c.Header("Content-Type", "application/javascript")
	c.String(http.StatusOK, res)
}
