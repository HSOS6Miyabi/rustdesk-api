package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const addressLinkTTL = 24 * time.Hour
const addressAudience = "rustdesk-email-address"
const addressEnroll = "enroll-address"
const addressChange = "change-address"

var errAddressLink = errors.New("邮箱确认链接无效或已过期")

type addressLinkClaims struct {
	jwt.RegisteredClaims
	Purpose string `json:"purpose"`
	Current string `json:"current"`
	Destination string `json:"destination"`
	Revision int32 `json:"revision"`
	Credentials string `json:"credential_state"`
}

func addressLinkKey() ([]byte,error) {
	secret:=[]byte(os.Getenv("RUSTDESK_API_EMAIL_ADDRESS_LINK_KEY"))
	if len(secret)==0 && Jwt!=nil { secret=[]byte(Jwt.Key) }
	if len(secret)<32 { return nil,errors.New("邮箱确认链接需要至少 32 字节的签名密钥") }
	m := hmac.New(sha256.New,secret)
	m.Write([]byte("rustdesk/email-address-signing/v1"))
	return m.Sum(nil),nil
}

func addressLinkBase(raw string) (*url.URL,error) {
	u,err := url.Parse(strings.TrimSpace(raw))
	if err!=nil || u.Hostname()=="" || u.User!=nil || u.RawQuery!="" || u.Fragment!="" || u.Opaque!="" { return nil,errors.New("请配置有效的邮件站点地址") }
	ip:=net.ParseIP(u.Hostname())
	if u.Scheme!="https" && !(u.Scheme=="http" && (u.Hostname()=="localhost" || (ip!=nil&&ip.IsLoopback()))) { return nil,errors.New("邮件站点地址必须使用 HTTPS") }
	u.Path=strings.TrimRight(u.Path,"/")
	u.RawPath=""
	return u,nil
}

func addressCredentialBinding(key []byte,user *model.User) []byte {
	m:=hmac.New(sha256.New,key)
	m.Write([]byte(accountCredentialState(user,"rustdesk/email-address/v1")))
	m.Write([]byte(fmt.Sprint(user.UpdatedAt)))
	return m.Sum(nil)
}

func makeAddressLink(key []byte, issuer string, u *model.User, purpose, destination string, revision int32, now time.Time) (string,error) {
	claims := addressLinkClaims{
		RegisteredClaims:jwt.RegisteredClaims{Issuer:issuer,Audience:jwt.ClaimStrings{addressAudience},
			Subject:strconv.FormatUint(uint64(u.Id),10),IssuedAt:jwt.NewNumericDate(now),ExpiresAt:jwt.NewNumericDate(now.Add(addressLinkTTL))},
		Purpose:purpose,Current:u.Email,Destination:destination,Revision:revision,
		Credentials:hex.EncodeToString(addressCredentialBinding(key,u)),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256,claims).SignedString(key)
}

func readAddressLink(key []byte, issuer string, id uint, raw string, now time.Time) (*addressLinkClaims,error) {
	if id==0 || len(raw)>4096 || len(raw)<40 { return nil,errAddressLink }
	c:=&addressLinkClaims{}
	p,err:=jwt.ParseWithClaims(raw,c,func(_ *jwt.Token)(interface{},error){return key,nil},
		jwt.WithValidMethods([]string{"HS256"}),jwt.WithIssuer(issuer),jwt.WithAudience(addressAudience),
		jwt.WithExpirationRequired(),jwt.WithIssuedAt(),jwt.WithTimeFunc(func()time.Time{return now}))
	if err!=nil||p==nil||!p.Valid||c.Subject!=strconv.FormatUint(uint64(id),10)||c.IssuedAt==nil||c.ExpiresAt==nil||
		c.ExpiresAt.Sub(c.IssuedAt.Time)>addressLinkTTL||c.Revision<0||
		(c.Purpose!=addressEnroll&&c.Purpose!=addressChange)||normalizeProfileEmail(c.Destination)!=c.Destination||c.Destination=="" {
		return nil,errAddressLink
	}
	return c,nil
}

func addressSettings(tx *gorm.DB,id uint,create bool) (*model.EmailLoginSetting,error) {
	s:=&model.EmailLoginSetting{}
	err:=tx.Where("user_id = ?",id).First(s).Error
	if errors.Is(err,gorm.ErrRecordNotFound) && create {
		s.UserId=id
		err=tx.Create(s).Error
	}
	return s,err
}

// SendAddressVerification requires an authenticated owning session. Change
// additionally verifies the existing local password before sending anything.
func SendAddressVerification(id uint,newAddress,currentPassword string) error {
	key,err:=addressLinkKey();if err!=nil{return err}
	mail,err:=currentMailSettings();if err!=nil{return err}
	if !mail.Enabled{return errors.New("邮件服务未启用")}
	base,err:=addressLinkBase(mail.BaseURL);if err!=nil{return err}
	purpose:=addressEnroll
	if newAddress!=""{purpose=addressChange}
	var checked model.User
	if err=DB.Where("id = ? AND status = ?",id,model.COMMON_STATUS_ENABLE).First(&checked).Error;err!=nil{return err}
	if purpose==addressChange && checked.Password!="" {
		if len(currentPassword)>72{return ErrCurrentPasswordIncorrect}
		ok,_,e:=utils.VerifyPassword(checked.Password,currentPassword)
		if e!=nil||!ok{return ErrCurrentPasswordIncorrect}
	}
	now:=time.Now()
	var raw,recipient string
	err=DB.Transaction(func(tx *gorm.DB)error{
		var user model.User
		if e:=tx.Clauses(clause.Locking{Strength:"UPDATE"}).Where("id = ? AND status = ?",id,model.COMMON_STATUS_ENABLE).First(&user).Error;e!=nil{return e}
		if !sameAccountCredentials(&checked,&user){return errAddressLink}
		recipient=normalizeProfileEmail(user.Email)
		if purpose==addressChange {
			recipient=normalizeProfileEmail(newAddress)
			if recipient==""||strings.EqualFold(recipient,user.Email){return errors.New("请输入不同的有效新邮箱")}
			available,e:=profileEmailAvailable(tx,recipient,id)
			if e!=nil{return e};if !available{return errors.New("该邮箱已被其他账户使用")}
		}
		if recipient==""{return errors.New("请先设置有效的邮箱")}
		s,e:=addressSettings(tx,id,true);if e!=nil{return e}
		if purpose==addressEnroll && s.Enabled&&s.VerifiedEmail==user.Email{return errors.New("邮箱登录验证已启用")}
		window,count:=s.AddressSendWindow,s.AddressSendCount
		if now.Unix()-window>=3600||window>now.Unix(){window,count=now.Unix(),0}
		if count>=6{return errors.New("邮箱确认请求过多，请稍后重试")}
		// Rate metadata is per account; no token, nonce, challenge or link
		// is persisted, and previously issued links don't depend on this count.
		if e=tx.Model(s).Updates(map[string]interface{}{"address_send_window":window,"address_send_count":count+1}).Error;e!=nil{return e}
		raw,e=makeAddressLink(key,base.String(),&user,purpose,recipient,s.AddressRevision,now)
		return e
	});if err!=nil{return err}
	link:=*base
	link.Path+="/_admin/"
	link.Fragment="/email-address?token="+url.QueryEscape(raw)
	body:=fmt.Sprintf("请在 24 小时内打开以下链接，使用当前 RustDesk 账户确认邮箱操作。如果不是你发起的，请忽略。\n\n%s",link.String())
	return sendSMTP(mail,recipient,"RustDesk 邮箱确认",body,mailPresentation{
		Category:"账户安全",Heading:"确认邮箱",Intro:"请在 24 小时内使用原账户确认此操作。",
		ActionLabel:"确认邮箱",ActionURL:link.String(),Note:"如果不是你发起的，请忽略。",
	})
}

func ConfirmAddressVerification(id uint,raw string)(string,string,error) {
	key,err:=addressLinkKey();if err!=nil{return "","",err}
	mail,err:=currentMailSettings();if err!=nil{return "","",err}
	base,err:=addressLinkBase(mail.BaseURL);if err!=nil{return "","",err}
	c,err:=readAddressLink(key,base.String(),id,raw,time.Now());if err!=nil{return "","",err}
	err=DB.Transaction(func(tx *gorm.DB)error{
		var user model.User
		if e:=tx.Clauses(clause.Locking{Strength:"UPDATE"}).Where("id = ? AND status = ?",id,model.COMMON_STATUS_ENABLE).First(&user).Error;e!=nil{return errAddressLink}
		s,e:=addressSettings(tx,id,false);if e!=nil{return errAddressLink}
		if s.AddressRevision!=c.Revision||user.Email!=c.Current||
			!hmac.Equal([]byte(hex.EncodeToString(addressCredentialBinding(key,&user))),[]byte(c.Credentials)){return errAddressLink}
		if c.Purpose==addressEnroll {
			if normalizeProfileEmail(user.Email)!=c.Destination{return errAddressLink}
			if e=tx.Model(s).Updates(map[string]interface{}{"verified_email":user.Email,"enabled":true}).Error;e!=nil{return e}
		} else {
			ok,e:=profileEmailAvailable(tx,c.Destination,id)
			if e!=nil{return e};if !ok{return errors.New("该邮箱已被其他账户使用")}
			if e=setVerifiedProfileEmail(tx,&user,c.Destination);e!=nil{return e}
		}
		r:=tx.Model(s).Where("address_revision = ?",c.Revision).UpdateColumn("address_revision",gorm.Expr("address_revision + 1"))
		if r.Error!=nil{return r.Error};if r.RowsAffected!=1{return errAddressLink}
		return nil
	});if err!=nil{return "","",err}
	return c.Destination,c.Purpose,nil
}
