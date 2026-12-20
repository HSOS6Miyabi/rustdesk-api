package api

import (
	"time"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/request/api"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	apiResp "github.com/lejianwen/rustdesk-api/v2/http/response/api"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"net/http"
)

type Login struct {
}

// Login 登录
// @Tags 登录
// @Summary 登录
// @Description 登录
// @Accept  json
// @Produce  json
// @Param body body api.LoginForm true "登录表单"
// @Success 200 {object} apiResp.LoginRes
// @Failure 500 {object} response.ErrorResponse
// @Router /login [post]
func (l *Login) Login(c *gin.Context) {
	if global.Config.App.DisablePwdLogin {
		response.Error(c, response.TranslateMsg(c, "PwdLoginDisabled"))
		return
	}

	// 检查登录限制
	loginLimiter := global.LoginLimiter
	clientIp := c.ClientIP()

	f := &api.LoginForm{}
	err := c.ShouldBindJSON(f)
	//fmt.Println(f)
	if err != nil {
		loginLimiter.RecordFailedAttempt(clientIp)
		global.Logger.Warn(fmt.Sprintf("Login Fail: %s %s %s", "ParamsError", c.RemoteIP(), c.ClientIP()))
		response.Error(c, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}


	if f.Type=="tfa_code"||f.Type=="email_code" {
		code:=f.TfaCode
		if code==""{code=f.VerificationCode}
		user,err:=service.CompleteSecondFactorLogin(f.Secret,f.Username,code)
		if err!=nil{
			loginLimiter.RecordFailedAttempt(clientIp)
			response.Error(c,"动态验证码、恢复码或验证请求无效")
			return
		}
		ref:=c.GetHeader("referer")
		if ref!=""{f.DeviceInfo.Type=model.LoginLogClientWeb}
		session:=service.AllService.UserService.Login(user,&model.LoginLog{
			UserId:user.Id,Client:f.DeviceInfo.Type,DeviceId:f.Id,
			Uuid:f.Uuid,Ip:model.LoginHostIP(clientIp),Type:model.LoginLogTypeAccount,Platform:f.DeviceInfo.Os,
		})
		if session == nil { response.Error(c, response.TranslateMsg(c, "LoginFailed")); return }
		loginLimiter.RemoveAttempts(clientIp)
		c.JSON(http.StatusOK,apiResp.LoginRes{
			AccessToken:session.Token,Type:"access_token",
			User:*(&apiResp.UserPayload{}).FromUser(user),
		})
		return
	}

	errList := global.Validator.ValidStruct(c, f)
	if len(errList) > 0 {
		loginLimiter.RecordFailedAttempt(clientIp)
		global.Logger.Warn(fmt.Sprintf("Login Fail: %s %s %s", "ParamsError", c.RemoteIP(), c.ClientIP()))
		response.Error(c, errList[0])
		return
	}

	u := service.AllService.UserService.InfoByUsernamePassword(f.Username, f.Password)

	if u.Id == 0 {
		loginLimiter.RecordFailedAttempt(clientIp)
		service.NotifyEvent("login.failure",fmt.Sprintf("%s:%s:%d",clientIp,f.Username,time.Now().Unix()/900),fmt.Sprintf("登录失败，来源 IP：%s，账户名：%q，客户端：api",clientIp,f.Username))
		global.Logger.Warn(fmt.Sprintf("Login Fail: %s %s %s", "UsernameOrPasswordError", c.RemoteIP(), c.ClientIP()))
		response.Error(c, response.TranslateMsg(c, "UsernameOrPasswordError"))
		return
	}

	if !service.AllService.UserService.CheckUserEnable(u) {
		response.Error(c, response.TranslateMsg(c, "UserDisabled"))
		return
	}


	totpEnabled,err:=service.TOTPEnabled(u.Id)
	if err!=nil{response.Error(c,"无法读取双重认证设置");return}
	if totpEnabled{
		challenge,err:=service.StartTOTPLoginChallenge(u)
		if err!=nil{response.Error(c,"无法创建双重认证请求");return}
		c.JSON(http.StatusOK,gin.H{
			"type":"email_check","tfa_type":"tfa_check","secret":challenge,
			"user":(&apiResp.UserPayload{}).FromUser(u),
		})
		return
	}


	emailEnabled,err:=service.EmailLoginEnabled(u.Id,u.Email)
	if err!=nil{response.Error(c,"无法读取邮箱验证设置");return}
	if emailEnabled{
		challenge,err:=service.BeginEmailLogin(u)
		if err!=nil{response.Error(c,"无法发送邮箱登录验证码");return}
		c.JSON(http.StatusOK,gin.H{
			"type":"email_check","tfa_type":"email_check","secret":challenge,
			"user":(&apiResp.UserPayload{}).FromUser(u),
		})
		return
	}

	//根据refer判断是webclient还是app
	ref := c.GetHeader("referer")
	if ref != "" {
		f.DeviceInfo.Type = model.LoginLogClientWeb
	}

	ut := service.AllService.UserService.Login(u, &model.LoginLog{
		UserId:   u.Id,
		Client:   f.DeviceInfo.Type,
		DeviceId: f.Id,
		Uuid:     f.Uuid,
		Ip:       model.LoginHostIP(c.ClientIP()),
		Type:     model.LoginLogTypeAccount,
		Platform: f.DeviceInfo.Os,
	})

	if ut == nil { response.Error(c, response.TranslateMsg(c, "LoginFailed")); return }
	loginLimiter.RemoveAttempts(clientIp)
	c.JSON(http.StatusOK, apiResp.LoginRes{
		AccessToken: ut.Token,
		Type:        "access_token",
		User:        *(&apiResp.UserPayload{}).FromUser(u),
	})
}

// LoginOptions
// @Tags 登录
// @Summary 登录选项
// @Description 登录选项
// @Accept  json
// @Produce  json
// @Success 200 {object} []string
// @Failure 500 {object} response.ErrorResponse
// @Router /login-options [get]
func (l *Login) LoginOptions(c *gin.Context) {
	ops := service.AllService.OauthService.GetOauthProviders()
	if global.Config.App.WebSso {
		ops = append(ops, model.OauthTypeWebauth)
	}
	var oidcItems []map[string]string
	labels := service.AllService.OauthService.GetOauthProviderDisplayNames()
	for _, v := range ops {
		label := labels[v]
		if label == "" { label = v }
		oidcItems = append(oidcItems, map[string]string{"name": v, "display_name": label})
	}
	common, err := json.Marshal(oidcItems)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, "SystemError")+err.Error())
		return
	}
	var res []string
	res = append(res, "common-oidc/"+string(common))
	for _, v := range ops {
		res = append(res, "oidc/"+v)
	}
	c.JSON(http.StatusOK, res)
}

// Logout
// @Tags 登录
// @Summary 登出
// @Description 登出
// @Accept  json
// @Produce  json
// @Success 200 {string} string
// @Failure 500 {object} response.ErrorResponse
// @Router /logout [post]
func (l *Login) Logout(c *gin.Context) {
	u := service.AllService.UserService.CurUser(c)
	token, ok := c.Get("token")
	accessToken, valid := token.(string)
	if !ok || !valid || accessToken == "" || u == nil || u.Id == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"}); return
	}
	if err := service.AllService.UserService.Logout(u, accessToken); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Unable to revoke login session"}); return
	}
	c.JSON(http.StatusOK, nil)

}
