package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/utils"
)

func TestOwnEmailChangeVerifiesBeforeSavingAndPreservesSecondFactor(t *testing.T) {
	user,cleanup:=prepareEmailVerification(t)
	defer cleanup()
	if err:=DB.AutoMigrate(&model.PasswordResetToken{},&model.UserToken{});err!=nil{t.Fatal(err)}
	hash,err:=utils.EncryptPassword("current-password")
	if err!=nil{t.Fatal(err)}
	if err:=DB.Model(user).Update("password",hash).Error;err!=nil{t.Fatal(err)}
	user.Password=hash
	if err:=DB.Create(&model.EmailLoginSetting{UserId:user.Id,VerifiedEmail:user.Email,Enabled:true}).Error;err!=nil{t.Fatal(err)}
	now:=time.Now().Unix()
	resetHash:=passwordResetHash(strings.Repeat("r",43))
	if err:=DB.Create(&model.PasswordResetToken{UserId:user.Id,TokenHash:resetHash,AccountState:accountCredentialState(user,resetHash),RequestedAt:now,ExpiresAt:now+600}).Error;err!=nil{t.Fatal(err)}
	received:=setUpEmailSMTP(t)
	if err:=SendAddressVerification(user.Id,"new@example.test","wrong");!errors.Is(err,ErrCurrentPasswordIncorrect){t.Fatalf("incorrect password accepted: %v",err)}
	occupied:=&model.User{Username:"occupied-email",Email:"occupied@example.test"}
	if err:=DB.Create(occupied).Error;err!=nil{t.Fatal(err)}
	if err:=SendAddressVerification(user.Id,"OCCUPIED@example.test","current-password");err==nil{t.Fatal("duplicate email accepted")}
	if err:=SendAddressVerification(user.Id,"NEW@example.test","current-password");err!=nil{t.Fatal(err)}
	secret:=oneAddressLink(t,received)
	us:=&UserService{}
	if got:=us.InfoById(user.Id);got.Email!=user.Email{t.Fatal("email changed before verification")}
	if _,_,err:=ConfirmAddressVerification(occupied.Id,secret);err==nil{t.Fatal("another account consumed challenge")}
	if _,_,err:=ConfirmAddressVerification(user.Id,secret+"x");err==nil{t.Fatal("tampered link accepted")}
	if got:=us.InfoById(user.Id);got.Email!=user.Email{t.Fatal("incorrect code changed email")}
	email,_,err:=ConfirmAddressVerification(user.Id,secret)
	if err!=nil||email!="new@example.test"{t.Fatalf("verified email: %q %v",email,err)}
	if _,_,err:=ConfirmAddressVerification(user.Id,secret);err==nil{t.Fatal("verification code reused")}
	current:=us.InfoById(user.Id)
	if current.Email!=email||current.Username!=user.Username||current.Password!=hash||current.GroupId!=user.GroupId{t.Fatalf("profile changed incorrectly: %+v",current)}
	status,err:=GetEmailVerificationStatus(user.Id)
	if err!=nil||!status.Verified||!status.Enabled||status.Email!=email{t.Fatalf("verification status: %+v %v",status,err)}
	var reset model.PasswordResetToken
	if err:=DB.Where("token_hash = ?",resetHash).First(&reset).Error;err!=nil||reset.UsedAt==0{t.Fatalf("previous recovery request remained valid: %+v %v",reset,err)}
	if got:=us.InfoByUsernamePassword(email,"current-password");got.Id!=user.Id{t.Fatal("new email cannot be used for password login")}
}

func TestEmailChangeForPasswordlessAccountDoesNotEnableEmailLogin(t *testing.T) {
	user,cleanup:=prepareEmailVerification(t)
	defer cleanup()
	if err:=DB.Model(user).Update("email","").Error;err!=nil{t.Fatal(err)}
	received:=setUpEmailSMTP(t)
	if err:=SendAddressVerification(user.Id,"first@example.test","");err!=nil{t.Fatal(err)}
	secret:=oneAddressLink(t,received)
	if _,_,err:=ConfirmAddressVerification(user.Id,secret);err!=nil{t.Fatal(err)}
	status,err:=GetEmailVerificationStatus(user.Id)
	if err!=nil||!status.Verified||status.Enabled||status.Email!="first@example.test"{t.Fatalf("unexpected email status: %+v %v",status,err)}
}
