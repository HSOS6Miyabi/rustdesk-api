package service

import (
	"errors"
	"strings"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// BeginOwnEmailChange verifies the existing local credential when present and
// sends a code to the new address. Existing profile fields remain unchanged.
func BeginOwnEmailChange(userID uint, email, currentPassword string) (string,error) {
	email=normalizeProfileEmail(email)
	if userID==0||email==""{return "",errors.New("请输入有效的新邮箱")}
	var user model.User
	if err:=DB.Where("id = ? AND status = ?",userID,model.COMMON_STATUS_ENABLE).First(&user).Error;err!=nil{return "",err}
	if user.Password!="" {
		if len(currentPassword)>72{return "",ErrCurrentPasswordIncorrect}
		ok,_,err:=utils.VerifyPassword(user.Password,currentPassword)
		if err!=nil||!ok{return "",ErrCurrentPasswordIncorrect}
	}
	return createEmailChallenge(userID,"change",&user,email)
}

// ConfirmOwnEmailChange binds a single-use code to the requesting account,
// proposed address and the credentials that were current when it was issued.
func ConfirmOwnEmailChange(userID uint,secret,code string) (string,error) {
	if userID==0||len(secret)!=43{return "",errors.New("邮箱验证请求无效")}
	tokenHash:=passwordResetHash(secret)
	var email string
	err:=DB.Transaction(func(tx *gorm.DB)error{
		var current model.User
		if err:=tx.Clauses(clause.Locking{Strength:"UPDATE"}).Where("id = ? AND status = ?",userID,model.COMMON_STATUS_ENABLE).First(&current).Error;err!=nil{return err}
		var challenge model.EmailCodeChallenge
		if err:=tx.Where("user_id = ? AND token_hash = ? AND purpose = ?",userID,tokenHash,"change").First(&challenge).Error;err!=nil{return errors.New("邮箱验证请求无效或已过期")}
		if challenge.AccountState!=accountCredentialState(&current,tokenHash){return errors.New("账户资料已变更，请重新验证")}
		email=normalizeProfileEmail(challenge.Email)
		if email==""{return errors.New("新邮箱无效")}
		available,err:=profileEmailAvailable(tx,email,userID)
		if err!=nil{return err}
		if !available{return errors.New("该邮箱已被其他账户使用")}
		verified,err:=consumeEmailChallenge(tx,secret,strings.TrimSpace(code),"change","")
		if err!=nil{return err}
		if verified.Id!=userID{return errors.New("邮箱验证请求不属于当前账户")}
		if err:=setVerifiedProfileEmail(tx,&current,email);err!=nil{return err}
		email=current.Email
		return nil
	})
	if err!=nil {
		_ = DB.Model(&model.EmailCodeChallenge{}).Where("user_id = ? AND token_hash = ? AND purpose = ? AND consumed_at = 0 AND expires_at > ?",userID,tokenHash,"change",time.Now().Unix()).Update("attempts",gorm.Expr("attempts + 1")).Error
		return "",err
	}
	return email,nil
}
