package service

import (
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/lib/jwt"
	"github.com/lejianwen/rustdesk-api/v2/model"

	"github.com/lejianwen/rustdesk-api/v2/internal/mailtest"
)

func prepareEmailVerification(t *testing.T)(*model.User,func()) {
	t.Helper()
	cleanup:=setupGroupDB(t)
	if err:=DB.AutoMigrate(&model.SMTPSetting{},&model.EmailLoginSetting{},
		&model.EmailCodeChallenge{},&model.TOTPLoginChallenge{});err!=nil{
		cleanup()
		t.Fatal(err)
	}
	user:=seedGroups(t)["member"]
	user.Email="member@example.test"
	if err:=DB.Model(user).Update("email",user.Email).Error;err!=nil{
		cleanup()
		t.Fatal(err)
	}
	return user,cleanup
}

func oneTimeEmailCode(t *testing.T,received <-chan string)string{
	t.Helper()
	var body string
	select{
	case body=<-received:
	case <-time.After(5*time.Second):t.Fatal("email code was not delivered")
	}
	captured:=mailtest.Read(t,body)
	match:=regexp.MustCompile(`验证码：([0-9]{6})`).FindStringSubmatch(captured.Plain)
	if len(match)!=2{t.Fatalf("SMTP email does not contain the code: %q",body)}
	if captured.Subject!="RustDesk 邮箱验证码"||!strings.Contains(captured.HTML,match[1])||!strings.Contains(captured.HTML,"10 分钟"){t.Fatal("verification HTML did not preserve code and expiry")}
	return match[1]
}

func setUpEmailSMTP(t *testing.T)(<-chan string){
	t.Helper()
	oldJWT := Jwt
	Jwt = &jwt.Jwt{Key: []byte("synthetic-key-at-least-32-bytes-long")}
	t.Cleanup(func(){ Jwt = oldJWT })
	port,received:=startMockSMTP(t)
	if _,err:=SaveMailSettings(MailSettingsInput{
		Enabled:true,Host:"127.0.0.1",Port:port,Security:"none",
		SenderEmail:"team@example.test",BaseURL:"https://rustdesk.example.test",
	});err!=nil{t.Fatal(err)}
	return received
}

func oneAddressLink(t *testing.T,received <-chan string) string {
	t.Helper()
	var body string
	select { case body=<-received: case <-time.After(5*time.Second): t.Fatal("address link was not delivered") }
	captured:=mailtest.Read(t,body)
	match:=regexp.MustCompile(`https://[^\s]+/_admin/#/email-address\?token=[A-Za-z0-9._-]+`).FindString(captured.Plain)
	u,err:=url.Parse(match)
	if err!=nil||u==nil||u.Hostname()==""||captured.Subject!="RustDesk 邮箱确认"||!strings.Contains(captured.HTML,"24 小时") { t.Fatal("missing address link or expiry") }
	v,err:=url.ParseQuery(strings.TrimPrefix(u.Fragment,"/email-address?"))
	if err!=nil||v.Get("token")==""{t.Fatal("missing address link token")}
	return v.Get("token")
}

func TestEmailLoginEnrollmentAndVerification(t *testing.T){
	user,cleanup:=prepareEmailVerification(t)
	defer cleanup()
	initial,err:=GetEmailVerificationStatus(user.Id)
	if err!=nil||initial.Enabled{t.Fatalf("email login must be opt-in: %+v %v",initial,err)}
	if enabled,err:=EmailLoginEnabled(user.Id,user.Email);err!=nil||enabled{t.Fatal("email verification unexpectedly enabled")}
	received:=setUpEmailSMTP(t)
	if err:=SendAddressVerification(user.Id,"","");err!=nil{t.Fatal(err)}
	enrollment:=oneAddressLink(t,received)
	var count int64
	if err:=DB.Model(&model.EmailCodeChallenge{}).Count(&count).Error;err!=nil||count!=0 { t.Fatal("address link created a challenge row") }
	if _,_,err:=ConfirmAddressVerification(user.Id,enrollment+"x");err==nil{t.Fatal("tampered address link accepted")}
	if _,_,err:=ConfirmAddressVerification(user.Id,enrollment);err!=nil{t.Fatal(err)}
	if _,_,err:=ConfirmAddressVerification(user.Id,enrollment);err==nil{t.Fatal("enrollment link was reused")}
	status,err:=GetEmailVerificationStatus(user.Id)
	if err!=nil||!status.Enabled||status.Email!=user.Email||!status.MailConfigured{
		t.Fatalf("confirmed email verification status incorrect: %+v %v",status,err)
	}
	received=setUpEmailSMTP(t)
	loginSecret,err:=BeginEmailLogin(user)
	if err!=nil{t.Fatal(err)}
	loginCode:=oneTimeEmailCode(t,received)
	if _,err:=CompleteSecondFactorLogin(loginSecret,user.Username,"abcdef");err==nil{
		t.Fatal("malformed email code accepted")
	}
	verified,err:=CompleteSecondFactorLogin(loginSecret,user.Username,loginCode)
	if err!=nil||verified.Id!=user.Id{t.Fatalf("email challenge rejected: %+v %v",verified,err)}
	if _,err:=CompleteSecondFactorLogin(loginSecret,user.Username,loginCode);err==nil{
		t.Fatal("email verification was reused")
	}
	if err:=DisableEmailVerification(user.Id);err!=nil{t.Fatal(err)}
	if enabled,err:=EmailLoginEnabled(user.Id,user.Email);err!=nil||enabled{
		t.Fatal("email verification could not be disabled")
	}
	if _,err:=BeginEmailLogin(user);err==nil{
		t.Fatal("email login challenge was issued after disabling")
	}
}

func TestEmailLoginRespectsAccountEmailChangesAndRateLimits(t *testing.T) {
	user,cleanup:=prepareEmailVerification(t)
	defer cleanup()
	received:=setUpEmailSMTP(t)
	if err:=SendAddressVerification(user.Id,"","");err!=nil{t.Fatal(err)}
	secret:=oneAddressLink(t,received)
	if err:=DB.Model(user).Update("email","changed@example.test").Error;err!=nil{t.Fatal(err)}
	if _,_,err:=ConfirmAddressVerification(user.Id,secret);err==nil{t.Fatal("previous address link accepted")}
	if err:=DB.Model(user).Update("email","member@example.test").Error;err!=nil{t.Fatal(err)}
	if err:=DisableEmailVerification(user.Id);err!=nil{t.Fatal(err)}
	if _,_,err:=ConfirmAddressVerification(user.Id,secret);err==nil{t.Fatal("disabled enrollment link remained valid")}
	received=setUpEmailSMTP(t)
	if err:=SendAddressVerification(user.Id,"","");err!=nil{t.Fatal(err)}
	fresh:=oneAddressLink(t,received)
	if _,_,err:=ConfirmAddressVerification(user.Id,fresh);err!=nil{t.Fatal(err)}
	user.Email="member@example.test"
	if enabled,err:=EmailLoginEnabled(user.Id,"changed@example.test");err!=nil||enabled{
		t.Fatal("old verification still applies to changed email")
	}
	now:=time.Now().Unix()
	for i:=0;i<int(emailCodeHourlyLimit);i++ {
		row:=&model.EmailCodeChallenge{
			UserId:user.Id,Email:user.Email,Purpose:"login",
			TokenHash:strings.Repeat(string(rune('a'+i)),64),
			CodeHash:strings.Repeat(string(rune('1'+i)),64),
			IssuedAt:now,ExpiresAt:now+60,
		}
		if err:=DB.Create(row).Error;err!=nil{t.Fatal(err)}
	}
	if _,err:=BeginEmailLogin(user);err==nil{
		t.Fatal("email verification issue limit ignored")
	}
}

func TestEmailCodeChallengeAttemptLimit(t *testing.T) {
	user,cleanup:=prepareEmailVerification(t)
	defer cleanup()
	now:=time.Now().Unix()
	secret:=strings.Repeat("a",43)
	row:=&model.EmailCodeChallenge{
		UserId:user.Id,Email:user.Email,Purpose:"login",
		TokenHash:passwordResetHash(secret),AccountState:accountCredentialState(user,passwordResetHash(secret)),CodeHash:emailCodeHash(secret,"123456"),
		IssuedAt:now,ExpiresAt:now+600,
	}
	if err:=DB.Create(row).Error;err!=nil{t.Fatal(err)}
	if err:=DB.Create(&model.EmailLoginSetting{
		UserId:user.Id,VerifiedEmail:user.Email,Enabled:true,
	}).Error;err!=nil{t.Fatal(err)}
	for i:=0;i<emailCodeMaxAttempts;i++{
		if _,err:=CompleteEmailLogin(secret,user.Username,"000000x");err==nil{
			t.Fatal("malformed code was accepted")
		}
	}
	if _,err:=CompleteEmailLogin(secret,user.Username,"123456");err==nil{
		t.Fatal("verification request allowed more than five attempts")
	}
}

func TestEmailLoginChallengesRequireCurrentAccountCredentials(t *testing.T) {
	user, cleanup := prepareEmailVerification(t)
	defer cleanup()
	received := setUpEmailSMTP(t)
	if err := DB.Create(&model.EmailLoginSetting{UserId:user.Id,VerifiedEmail:user.Email,Enabled:true}).Error; err != nil { t.Fatal(err) }
	old, err := BeginEmailLogin(user)
	if err != nil { t.Fatal(err) }
	code := oneTimeEmailCode(t,received)
	if err := DB.Model(&model.User{}).Where("id = ?",user.Id).Update("password","changed-password-hash").Error; err != nil { t.Fatal(err) }
	if _, err := CompleteEmailLogin(old,user.Username,code); err == nil {
		t.Fatal("previous password challenge remained valid")
	}
	if _, err := BeginEmailLogin(user); err == nil {
		t.Fatal("stale password authentication could issue a challenge")
	}
	current := (&UserService{}).InfoById(user.Id)
	received = setUpEmailSMTP(t)
	fresh, err := BeginEmailLogin(current)
	if err != nil { t.Fatal(err) }
	code = oneTimeEmailCode(t,received)
	if verified, err := CompleteEmailLogin(fresh,current.Username,code); err != nil || verified.Id != user.Id {
		t.Fatalf("current email challenge rejected: %v",err)
	}
}
