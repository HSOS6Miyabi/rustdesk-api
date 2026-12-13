package admin

import (
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/service"
)

type EmailVerification struct{}

func (h *EmailVerification) Status(c *gin.Context) {
	userID:=currentTOTPUser(c)
	if userID==0{response.Error(c,"请先登录");return}
	status,err:=service.GetEmailVerificationStatus(userID)
	if err!=nil{response.Error(c,err.Error());return}
	response.Success(c,status)
}

func (h *EmailVerification) Setup(c *gin.Context) {
	userID:=currentTOTPUser(c)
	if userID==0{response.Error(c,"请先登录");return}
	secret,err:=service.BeginEmailVerification(userID)
	if err!=nil{response.Error(c,err.Error());return}
	response.Success(c,gin.H{"secret":secret,"expires_in_seconds":600})
}

func (h *EmailVerification) Enable(c *gin.Context) {
	var form struct {
		Secret string `json:"secret" binding:"required"`
		Code string `json:"code" binding:"required"`
	}
	if err:=c.ShouldBindJSON(&form);err!=nil{
		response.Error(c,"请填写邮箱验证码");return
	}
	userID:=currentTOTPUser(c)
	if userID==0{response.Error(c,"请先登录");return}
	if err:=service.ConfirmEmailVerification(userID,form.Secret,form.Code);err!=nil{
		response.Error(c,err.Error());return
	}
	response.Success(c,nil)
}

func (h *EmailVerification) Disable(c *gin.Context) {
	userID:=currentTOTPUser(c)
	if userID==0{response.Error(c,"请先登录");return}
	if err:=service.DisableEmailVerification(userID);err!=nil{
		response.Error(c,err.Error());return
	}
	response.Success(c,nil)
}

// ChangeBegin sends a code to a proposed email without modifying the account.
func (h *EmailVerification) ChangeBegin(c *gin.Context) {
	var form struct {
		Email string `json:"email" binding:"required"`
		CurrentPassword string `json:"current_password"`
	}
	if err:=c.ShouldBindJSON(&form);err!=nil{response.Error(c,"请输入有效的新邮箱");return}
	userID:=currentTOTPUser(c)
	if userID==0{response.Error(c,"请先登录");return}
	limiter:=global.LoginLimiter
	key:="email-change:"+strconv.FormatUint(uint64(userID),10)
	if limiter!=nil {
		banned,captcha:=limiter.CheckSecurityStatus(key)
		if banned||captcha{response.Error(c,"验证失败次数过多，请稍后重试");return}
	}
	secret,err:=service.BeginOwnEmailChange(userID,form.Email,form.CurrentPassword)
	if err!=nil{
		if errors.Is(err,service.ErrCurrentPasswordIncorrect) && limiter!=nil{limiter.RecordFailedAttempt(key)}
		response.Error(c,err.Error());return
	}
	if limiter!=nil{limiter.RemoveAttempts(key)}
	response.Success(c,gin.H{"secret":secret,"expires_in_seconds":600})
}

func (h *EmailVerification) ChangeConfirm(c *gin.Context) {
	var form struct {
		Secret string `json:"secret" binding:"required"`
		Code string `json:"code" binding:"required"`
	}
	if err:=c.ShouldBindJSON(&form);err!=nil{response.Error(c,"请填写邮箱验证码");return}
	userID:=currentTOTPUser(c)
	if userID==0{response.Error(c,"请先登录");return}
	email,err:=service.ConfirmOwnEmailChange(userID,form.Secret,form.Code)
	if err!=nil{response.Error(c,err.Error());return}
	response.Success(c,gin.H{"email":email})
}
