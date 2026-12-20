package admin

import (
    "encoding/json"
    "errors"
    "net/http"
    "strings"

    "github.com/gin-gonic/gin"
    "github.com/lejianwen/rustdesk-api/v2/http/response"
    "github.com/lejianwen/rustdesk-api/v2/model"
    "github.com/lejianwen/rustdesk-api/v2/service"
    "gorm.io/gorm"
)

type Passkey struct {}

func passkeyError(c *gin.Context,err error){
    if err==nil{return}
    response.Fail(c,101,strings.NewReplacer("Passkey","通行密钥","passkey","通行密钥").Replace(err.Error()))
}

func (h *Passkey) List(c *gin.Context){
    current:=service.AllService.UserService.CurUser(c)
    if current==nil||current.Id==0 {response.Fail(c,403,"请先登录");return}
    rows,err:=service.ListAccountPasskeys(current.Id,c.Query("sort"))
    if err!=nil{passkeyError(c,err);return}
    response.Success(c,gin.H{"list":rows,"total":len(rows),"default_name":service.PasskeyDefaultName(c.Request.UserAgent())})
}

func (h *Passkey) RegisterBegin(c *gin.Context){
    current:=service.AllService.UserService.CurUser(c)
    if current==nil||current.Id==0{response.Fail(c,403,"请先登录");return}
    options,session,err:=service.BeginPasskeyRegistration(
        current.Id,c.GetHeader("Origin"),c.Request.Host,c.ClientIP())
    if err!=nil{passkeyError(c,err);return}
    response.Success(c,gin.H{"options":options,"session_id":session})
}

func (h *Passkey) RegisterFinish(c *gin.Context){
    var form struct{
        SessionID string `json:"session_id" binding:"required"`
        Name string `json:"name"`
        Credential json.RawMessage `json:"credential" binding:"required"`
    }
    c.Request.Body=http.MaxBytesReader(c.Writer,c.Request.Body,32768)
    if err:=c.ShouldBindJSON(&form);err!=nil{
        response.Fail(c,101,"请提交有效的通行密钥注册信息");return
    }
    current:=service.AllService.UserService.CurUser(c)
    if current==nil||current.Id==0{response.Fail(c,403,"请先登录");return}
    if strings.TrimSpace(form.Name)==""{form.Name=service.PasskeyDefaultName(c.Request.UserAgent())}
    row,err:=service.FinishPasskeyRegistration(
        current.Id,c.GetHeader("Origin"),c.Request.Host,form.SessionID,form.Name,form.Credential)
    if err!=nil{passkeyError(c,err);return}
    response.Success(c,gin.H{"id":row.Id,"name":row.Name})
}

func (h *Passkey) Rename(c *gin.Context) {
    current := service.AllService.UserService.CurUser(c)
    if current == nil || current.Id == 0 {
        response.Fail(c, 403, "请先登录")
        return
    }
    var form struct {
        ID uint `json:"id" binding:"required"`
        Name string `json:"name" binding:"required"`
    }
    c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
    if err := c.ShouldBindJSON(&form); err != nil {
        response.Fail(c, 101, "请填写需要改名的通行密钥及其名称")
        return
    }
    name, err := service.RenameAccountPasskey(current.Id, form.ID, form.Name)
    if errors.Is(err, gorm.ErrRecordNotFound) {
        response.Fail(c, 101, "通行密钥不存在或已被移除")
        return
    }
    if err != nil {
        passkeyError(c, err)
        return
    }
    response.Success(c, gin.H{"id": form.ID, "name": name})
}

func (h *Passkey) Revoke(c *gin.Context){
    var form struct{ID uint `json:"id" binding:"required"`}
    if err:=c.ShouldBindJSON(&form);err!=nil{
        response.Fail(c,101,"请选择需要移除的通行密钥");return
    }
    current:=service.AllService.UserService.CurUser(c)
    if current==nil||current.Id==0{response.Fail(c,403,"请先登录");return}
    if err:=service.RevokeAccountPasskey(current.Id,form.ID);err!=nil{
        if errors.Is(err, service.ErrLastPasskey) {
            passkeyError(c,err)
        } else {
            response.Fail(c,101,"通行密钥不存在或已被移除")
        }
        return
    }
    response.Success(c,nil)
}

func (h *Passkey) LoginBegin(c *gin.Context){
    options,session,err:=service.BeginPasskeyLogin(
        c.GetHeader("Origin"),c.Request.Host,c.ClientIP())
    if err!=nil{passkeyError(c,err);return}
    response.Success(c,gin.H{"options":options,"session_id":session})
}

func (h *Passkey) LoginFinish(c *gin.Context){
    var form struct{
        SessionID string `json:"session_id" binding:"required"`
        Credential json.RawMessage `json:"credential" binding:"required"`
    }
    c.Request.Body=http.MaxBytesReader(c.Writer,c.Request.Body,32768)
    if err:=c.ShouldBindJSON(&form);err!=nil{
        response.Fail(c,101,"请提交有效的通行密钥登录信息");return
    }
    user,err:=service.FinishPasskeyLogin(
        c.GetHeader("Origin"),c.Request.Host,form.SessionID,c.ClientIP(),form.Credential)
    if err!=nil{
        response.Fail(c,101,"通行密钥验证失败，请重新尝试");return
    }
    session:=service.AllService.UserService.Login(user,&model.LoginLog{
        UserId:user.Id,Client:model.LoginLogClientWebAdmin,
        Ip:model.LoginHostIP(c.ClientIP()),Type:"passkey",Platform:"web",
    })
    if session == nil { response.Fail(c, 101, response.TranslateMsg(c, "LoginFailed")); return }
    responseLoginSuccess(c,user,session.Token)
}
