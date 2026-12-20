package admin

import (
	"time"
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/controller/api"
	"github.com/lejianwen/rustdesk-api/v2/http/request/admin"
	"github.com/lejianwen/rustdesk-api/v2/http/middleware"
	apiReq "github.com/lejianwen/rustdesk-api/v2/http/request/api"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	adResp "github.com/lejianwen/rustdesk-api/v2/http/response/admin"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
)

type Login struct {
}

// Login 登录
// @Tags 登录
// @Summary 登录
// @Description 登录
// @Accept  json
// @Produce  json
// @Param body body admin.Login true "登录信息"
// @Success 200 {object} response.Response{data=adResp.LoginPayload}
// @Failure 500 {object} response.Response
// @Router /admin/login [post]
// @Security token
func (ct *Login) Login(c *gin.Context) {
	if global.Config.App.DisablePwdLogin {
		response.Fail(c, 101, response.TranslateMsg(c, "PwdLoginDisabled"))
		return
	}

	// 检查登录限制
	loginLimiter := global.LoginLimiter
	clientIp := c.ClientIP()
	_, needCaptcha := loginLimiter.CheckSecurityStatus(clientIp)

	f := &admin.Login{}
	err := c.ShouldBindJSON(f)
	if err != nil {
		loginLimiter.RecordFailedAttempt(clientIp)
		global.Logger.Warn(fmt.Sprintf("Login Fail: %s %s %s", "ParamsError", c.RemoteIP(), clientIp))
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}


	if f.Type=="tfa_code" || f.Type=="email_code" {
		code:=f.TfaCode
		if code==""{code=f.VerificationCode}
		u,err:=service.CompleteSecondFactorLogin(f.Secret,f.Username,code)
		if err!=nil{
			loginLimiter.RecordFailedAttempt(clientIp)
			response.Fail(c,101,"动态验证码、恢复码或验证请求无效")
			return
		}
		session:=service.AllService.UserService.Login(u,&model.LoginLog{
			UserId:u.Id,Client:model.LoginLogClientWebAdmin,
			Ip:model.LoginHostIP(clientIp),Type:model.LoginLogTypeAccount,Platform:f.Platform,
		})
		if session == nil { response.Fail(c, 101, response.TranslateMsg(c, "LoginFailed")); return }
		loginLimiter.RemoveAttempts(clientIp)
		responseLoginSuccess(c,u,session.Token)
		return
	}

	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		loginLimiter.RecordFailedAttempt(clientIp)
		global.Logger.Warn(fmt.Sprintf("Login Fail: %s %s %s", "ParamsError", c.RemoteIP(), clientIp))
		response.Fail(c, 101, errList[0])
		return
	}

	// 检查是否需要验证码
	if needCaptcha {
		if f.CaptchaId == "" || f.Captcha == "" || !loginLimiter.VerifyCaptcha(f.CaptchaId, f.Captcha) {
			response.Fail(c, 101, response.TranslateMsg(c, "CaptchaError"))
			return
		}
	}

	u := service.AllService.UserService.InfoByUsernamePassword(f.Username, f.Password)

	if u.Id == 0 {
		global.Logger.Warn(fmt.Sprintf("Login Fail: %s %s %s", "UsernameOrPasswordError", c.RemoteIP(), clientIp))
		loginLimiter.RecordFailedAttempt(clientIp)
		service.NotifyEvent("login.failure",fmt.Sprintf("%s:%s:%d",clientIp,f.Username,time.Now().Unix()/900),fmt.Sprintf("登录失败，来源 IP：%s（%s），账户名：%q，客户端：admin",clientIp,service.GeoIPDescription(clientIp),f.Username))
		service.PublishPushEvent(service.PushEvent{
			Code:"login.failure",
			Reference:fmt.Sprintf("login-failed:%s:%s:%d",f.Username,clientIp,time.Now().Unix()/900),
			AccountUsername:f.Username,SourceIP:clientIp,Detail:"管理控制台密码验证失败",
		})
		if _, needCaptcha = loginLimiter.CheckSecurityStatus(clientIp); needCaptcha {
			response.Fail(c, 110, response.TranslateMsg(c, "UsernameOrPasswordError"))
		} else {
			response.Fail(c, 101, response.TranslateMsg(c, "UsernameOrPasswordError"))
		}
		return
	}

	if !service.AllService.UserService.CheckUserEnable(u) {
		if needCaptcha {
			response.Fail(c, 110, response.TranslateMsg(c, "UserDisabled"))
			return
		}
		response.Fail(c, 101, response.TranslateMsg(c, "UserDisabled"))
		return
	}


	totpEnabled,err:=service.TOTPEnabled(u.Id)
	if err!=nil{response.Fail(c,101,"无法读取双重认证设置");return}
	if totpEnabled {
		challenge,err:=service.StartTOTPLoginChallenge(u)
		if err!=nil{response.Fail(c,101,"无法创建双重认证请求");return}
		loginLimiter.RemoveAttempts(clientIp)
		response.Success(c,gin.H{
			"type":"tfa_check","tfa_type":"tfa_check","secret":challenge,
			"user":gin.H{"name":u.Username,"email":u.Email},
		})
		return
	}


	emailEnabled,err:=service.EmailLoginEnabled(u.Id,u.Email)
	if err!=nil{response.Fail(c,101,"无法读取邮箱验证设置");return}
	if emailEnabled{
		challenge,err:=service.BeginEmailLogin(u)
		if err!=nil{response.Fail(c,101,"无法发送邮箱登录验证码");return}
		loginLimiter.RemoveAttempts(clientIp)
		response.Success(c,gin.H{
			"type":"email_check","tfa_type":"email_check","secret":challenge,
			"user":gin.H{"name":u.Username,"email":u.Email},
		})
		return
	}

	ut := service.AllService.UserService.Login(u, &model.LoginLog{
		UserId:   u.Id,
		Client:   model.LoginLogClientWebAdmin,
		Uuid:     "", //must be empty
		Ip:       model.LoginHostIP(clientIp),
		Type:     model.LoginLogTypeAccount,
		Platform: f.Platform,
	})

	if ut == nil { response.Fail(c, 101, response.TranslateMsg(c, "LoginFailed")); return }
	// 登录成功，清除登录限制
	loginLimiter.RemoveAttempts(clientIp)
	responseLoginSuccess(c, u, ut.Token)
}
func (ct *Login) Captcha(c *gin.Context) {
	loginLimiter := global.LoginLimiter
	clientIp := c.ClientIP()
	banned, needCaptcha := loginLimiter.CheckSecurityStatus(clientIp)
	if banned {
		response.Fail(c, 101, response.TranslateMsg(c, "LoginBanned"))
		return
	}
	if !needCaptcha {
		response.Fail(c, 101, response.TranslateMsg(c, "NoCaptchaRequired"))
		return
	}
	err, captcha := loginLimiter.RequireCaptcha()
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "CaptchaError")+err.Error())
		return
	}
	err, b64 := loginLimiter.DrawCaptcha(captcha.Content)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "CaptchaError")+err.Error())
		return
	}
	response.Success(c, gin.H{
		"captcha": gin.H{
			"id":  captcha.Id,
			"b64": b64,
		},
	})
}

// Logout 登出
// @Tags 登录
// @Summary 登出
// @Description 登出
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /admin/logout [post]
func (ct *Login) Logout(c *gin.Context) {
	u := service.AllService.UserService.CurUser(c)
	value, ok := c.Get("token")
	accessToken, valid := value.(string)
	if !ok || !valid || accessToken == "" || u == nil || u.Id == 0 {
		response.Fail(c, 403, response.TranslateMsg(c, "NeedLogin"))
		return
	}
	if err := service.AllService.UserService.Logout(u, accessToken); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "OperationFailed")+err.Error())
		return
	}
	middleware.ClearWebClientSessionCookie(c)
	response.Success(c, nil)
}

// LoginOptions
// @Tags 登录
// @Summary 登录选项
// @Description 登录选项
// @Accept  json
// @Produce  json
// @Success 200 {object} []string
// @Failure 500 {object} response.ErrorResponse
// @Router /admin/login-options [post]
func (ct *Login) LoginOptions(c *gin.Context) {
	loginLimiter := global.LoginLimiter
	clientIp := c.ClientIP()
	banned, needCaptcha := loginLimiter.CheckSecurityStatus(clientIp)
	if banned {
		response.Fail(c, 101, response.TranslateMsg(c, "LoginBanned"))
		return
	}
	ops := service.AllService.OauthService.GetOauthProviders()
	response.Success(c, gin.H{
		"ops":          ops,
		"provider_names": service.AllService.OauthService.GetOauthProviderDisplayNames(),
		"register":     global.Config.App.Register,
		"need_captcha": needCaptcha,
		"disable_pwd":  global.Config.App.DisablePwdLogin,
		"auto_oidc":    global.Config.App.DisablePwdLogin && len(ops) == 1,
	})
}

// OidcAuth
// @Tags Oauth
// @Summary OidcAuth
// @Description OidcAuth
// @Accept  json
// @Produce  json
// @Router /admin/oidc/auth [post]
func (ct *Login) OidcAuth(c *gin.Context) {
	// o := &api.Oauth{}
	// o.OidcAuth(c)
	f := &apiReq.OidcAuthRequest{}
	err := c.ShouldBindJSON(f)
	if err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}

	if f.Op == model.OauthTypeWebauth {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError"))
		return
	}
	c.Header("Cache-Control", "no-store")
	var providerFingerprint string
	err, state, verifier, nonce, url := service.AllService.OauthService.BeginAuth(f.Op, &providerFingerprint)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, err.Error()))
		return
	}
	returnTo := service.SafeConsoleReturnPath(f.ReturnTo)

	if err := service.AllService.OauthService.SetOauthCache(state, &service.OauthCacheItem{
		Action:     service.OauthActionTypeLogin,
		Op:         f.Op,
		Id:         "webadmin",
		DeviceType: model.LoginLogClientWebAdmin,
		ReturnTo:   returnTo,
		// DeviceOs: ct.Platform(c),
		DeviceOs: f.DeviceInfo.Os,
		Uuid:     "",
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

// OidcAuthQuery
// @Tags Oauth
// @Summary OidcAuthQuery
// @Description OidcAuthQuery
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response{data=adResp.LoginPayload}
// @Failure 500 {object} response.Response
// @Router /admin/oidc/auth-query [get]
func (ct *Login) OidcAuthQuery(c *gin.Context) {
	pending := service.AllService.OauthService.GetOauthCache(c.Query("code"))
	if pending == nil || pending.DeviceType != model.LoginLogClientWebAdmin {
		response.Fail(c, 101, response.TranslateMsg(c, "OauthExpired"))
		return
	}
	o := &api.Oauth{}
	u, ut := o.OidcAuthQueryPre(c, true)
	if ut == nil {
		return
	}
	responseLoginSuccess(c, u, ut.Token)
}

func responseLoginSuccess(c *gin.Context, u *model.User, token string) {
	middleware.SetWebClientSessionCookie(c, token)
	lp := &adResp.LoginPayload{}
	lp.FromUser(u)
	lp.Token = token
	lp.RouteNames = service.AllService.UserService.RouteNames(u)
	response.Success(c, lp)
}
