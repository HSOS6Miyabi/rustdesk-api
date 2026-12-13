package service

import (
	"os"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type legacyDevicePolicyForDrivers struct {
	Id uint `gorm:"primaryKey"`
	Name string
	Status int
	IdWhitelist string
	IpWhitelist string
	EnableWebRTC bool
	TrustDurationDays int
	Revision int64
}
func (legacyDevicePolicyForDrivers) TableName() string { return "device_policies" }

type legacyAuditConnForDrivers struct {
	Id uint `gorm:"primaryKey"`
	PeerId string
	FromPeer string
	ConnId int64
}
func (legacyAuditConnForDrivers) TableName() string { return "audit_conns" }

type legacyPasswordResetForDrivers struct {
	model.IdModel
	UserId uint `gorm:"not null;index"`
	TokenHash string `gorm:"not null;uniqueIndex;size:64"`
	RequestedAt int64 `gorm:"not null;index"`
	ExpiresAt int64 `gorm:"not null;index"`
	UsedAt int64 `gorm:"not null;default:0"`
	model.TimeModel
}
func (legacyPasswordResetForDrivers) TableName() string { return "password_reset_tokens" }

type legacyTOTPChallengeForDrivers struct {
	model.IdModel
	UserId uint `gorm:"not null;index"`
	TokenHash string `gorm:"not null;uniqueIndex;size:64"`
	ExpiresAt int64 `gorm:"not null;index"`
	UsedAt int64 `gorm:"not null;default:0"`
	Attempts int `gorm:"not null;default:0"`
	model.TimeModel
}
func (legacyTOTPChallengeForDrivers) TableName() string { return "totp_login_challenges" }

type legacyEmailChallengeForDrivers struct {
	model.IdModel
	UserId uint `gorm:"not null;index"`
	Email string `gorm:"not null;size:253"`
	Purpose string `gorm:"not null;size:16;index"`
	TokenHash string `gorm:"not null;uniqueIndex;size:64"`
	CodeHash string `gorm:"not null;size:64"`
	IssuedAt int64 `gorm:"not null;index"`
	ExpiresAt int64 `gorm:"not null;index"`
	ConsumedAt int64 `gorm:"not null;default:0"`
	Attempts int `gorm:"not null;default:0"`
	model.TimeModel
}
func (legacyEmailChallengeForDrivers) TableName() string { return "email_code_challenges" }

func verifyAuthenticationChallengeMigration(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := db.AutoMigrate(&legacyPasswordResetForDrivers{}, &legacyTOTPChallengeForDrivers{}, &legacyEmailChallengeForDrivers{}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []interface{}{
		&legacyPasswordResetForDrivers{UserId:7,TokenHash:"previous-reset",ExpiresAt:4102444800},
		&legacyTOTPChallengeForDrivers{UserId:7,TokenHash:"previous-totp",ExpiresAt:4102444800,Attempts:2},
		&legacyEmailChallengeForDrivers{UserId:7,Email:"member@example.test",Purpose:"login",TokenHash:"previous-email",CodeHash:"previous-code",ExpiresAt:4102444800,Attempts:3},
	} {
		if err := db.Create(row).Error; err != nil { t.Fatal(err) }
	}
	if err := db.AutoMigrate(&model.PasswordResetToken{}, &model.TOTPLoginChallenge{}, &model.EmailCodeChallenge{}); err != nil {
		t.Fatal(err)
	}
	var reset model.PasswordResetToken
	if err := db.Where("token_hash = ?","previous-reset").Take(&reset).Error; err != nil || reset.UserId != 7 || reset.AccountState != "" {
		t.Fatalf("historical recovery row was changed: %+v (%v)",reset,err)
	}
	var totp model.TOTPLoginChallenge
	if err := db.Where("token_hash = ?","previous-totp").Take(&totp).Error; err != nil || totp.Attempts != 2 || totp.AccountState != "" {
		t.Fatalf("historical TOTP row was changed: %+v (%v)",totp,err)
	}
	var email model.EmailCodeChallenge
	if err := db.Where("token_hash = ?","previous-email").Take(&email).Error; err != nil || email.Email != "member@example.test" || email.Attempts != 3 || email.AccountState != "" {
		t.Fatalf("historical email challenge was changed: %+v (%v)",email,err)
	}
	for _, row := range []interface{}{&reset,&totp,&email} {
		if err := db.Model(row).Update("account_state","current-account-state").Error; err != nil { t.Fatal(err) }
		var state string
		if err := db.Model(row).Select("account_state").Row().Scan(&state); err != nil || state != "current-account-state" {
			t.Fatalf("new account state could not be persisted: %q (%v)",state,err)
		}
	}
}

func TestDatabaseMigrationAcrossDrivers(t *testing.T) {
	cases := []struct {
		name string
		open func() (*gorm.DB,error)
	}{
		{"sqlite",func()(*gorm.DB,error){
			return gorm.Open(sqlite.Open("file:drivers_upgrade?mode=memory&cache=shared"),&gorm.Config{})
		}},
	}
	if dsn:=os.Getenv("RUSTDESK_TEST_MYSQL_DSN");dsn!="" {
		cases=append(cases,struct{name string;open func()(*gorm.DB,error)}{
			"mysql",func()(*gorm.DB,error){return gorm.Open(mysql.Open(dsn),&gorm.Config{})},
		})
	}
	if dsn:=os.Getenv("RUSTDESK_TEST_POSTGRES_DSN");dsn!="" {
		cases=append(cases,struct{name string;open func()(*gorm.DB,error)}{
			"postgres",func()(*gorm.DB,error){return gorm.Open(postgres.Open(dsn),&gorm.Config{})},
		})
	}
	for _,tc:=range cases{
		t.Run(tc.name,func(t *testing.T){
			db,err:=tc.open()
			if err!=nil{t.Fatal(err)}
			connection,err:=db.DB()
			if err!=nil{t.Fatal(err)}
			defer connection.Close()
			connection.SetMaxOpenConns(1)
			verifyAuthenticationChallengeMigration(t,db)
			if err:=db.AutoMigrate(&legacyDevicePolicyForDrivers{},&legacyAuditConnForDrivers{},&legacyOAuthProvider{});err!=nil{
				t.Fatalf("old schema preparation failed: %v",err)
			}
			priorPolicy:=&legacyDevicePolicyForDrivers{
				Name:"Legacy policy",Status:1,IdWhitelist:"desk-one",IpWhitelist:"192.0.2.0/24",TrustDurationDays:30,
			}
			if err:=db.Create(priorPolicy).Error;err!=nil{t.Fatal(err)}
			if err:=db.Create(&legacyAuditConnForDrivers{Id:5,PeerId:"target",FromPeer:"source",ConnId:42}).Error;err!=nil{
				t.Fatal(err)
			}
			legacyProvider:=&legacyOAuthProvider{
				Op:"github", OauthType:model.OauthTypeGithub, ClientId:"legacy-client-id",
			}
			if err:=db.Create(legacyProvider).Error;err!=nil{t.Fatal(err)}
			if db.Migrator().HasColumn(&model.Oauth{},"display_name"){
				t.Fatal("old provider table unexpectedly has the display_name column")
			}
			if err:=db.AutoMigrate(&model.DevicePolicy{},&model.AuditConn{},&model.Oauth{},
				&model.NotificationSetting{},&model.NotificationDelivery{},
				&model.AuditRetentionPolicy{}, &model.ClientBuildProfile{},&model.ClientBuildTask{},
			);err!=nil{t.Fatalf("new schema migration failed: %v",err)}
			var provider model.Oauth
			if err:=db.Where("id = ?",legacyProvider.Id).First(&provider).Error;err!=nil{t.Fatal(err)}
			if provider.Op!="github"||provider.ClientId!="legacy-client-id"||provider.DisplayName!=""{
				t.Fatalf("historical OAuth provider changed during migration: %+v",provider)
			}
			if err:=db.Model(&provider).Update("display_name","工作 GitHub 登录").Error;err!=nil{t.Fatal(err)}
			if err:=db.First(&provider,legacyProvider.Id).Error;err!=nil||provider.DisplayName!="工作 GitHub 登录"{
				t.Fatalf("OAuth display name update failed after migration: %+v %v",provider,err)
			}
			var policy model.DevicePolicy
			if err:=db.Where("id = ?",priorPolicy.Id).First(&policy).Error;err!=nil{t.Fatal(err)}
			if policy.Name!="Legacy policy"||policy.IdWhitelist!="desk-one"||
				policy.IpWhitelist!="192.0.2.0/24"||policy.TrustDurationDays!=30||
				policy.ManagedClientKeys!=""||policy.AccessMode!=""{
				t.Fatalf("historical policy changed: %+v",policy)
			}
			var audit model.AuditConn
			if err:=db.Where("id = ?",5).First(&audit).Error;err!=nil{t.Fatal(err)}
			if audit.PeerId!="target"||audit.FromPeer!="source"||audit.ConnId!=42{
				t.Fatalf("historical audit changed: %+v",audit)
			}
			if err:=db.Model(&model.DevicePolicy{}).Where("id = ?",priorPolicy.Id).
				Updates(map[string]interface{}{"access_mode":"view","managed_client_keys":"access-mode"}).Error;err!=nil{
				t.Fatal(err)
			}
			if err:=db.Where("id = ?",priorPolicy.Id).First(&policy).Error;err!=nil||
				policy.AccessMode!="view"||policy.ManagedClientKeys!="access-mode"{
				t.Fatalf("extended security fields are unavailable: %+v %v",policy,err)
			}
			for _,table:=range []interface{}{
				&model.NotificationSetting{},&model.NotificationDelivery{},
				&model.AuditRetentionPolicy{}, &model.ClientBuildProfile{},&model.ClientBuildTask{},
			}{
				if !db.Migrator().HasTable(table){t.Fatalf("database migration missing table %T",table)}
			}
			profile:=&model.ClientBuildProfile{
				Name:"Support office",Platform:"windows-x64",Version:"1.5.1",
				Host:"desk.example.test",PublicKey:"test-only-public-key",
			}
			if err:=db.Create(profile).Error;err!=nil{t.Fatal(err)}
			task:=&model.ClientBuildTask{
				ProfileID:profile.Id,RequestedBy:3,Status:"pending",
				Platform:profile.Platform,Version:profile.Version,
				ConfigSnapshot:`{"host":"desk.example.test"}`,Filename:"test-client.exe",
			}
			if err:=db.Create(task).Error;err!=nil{t.Fatal(err)}
			var archived model.ClientBuildTask
			if err:=db.Where("id = ?",task.Id).First(&archived).Error;err!=nil||
				archived.ConfigSnapshot!=task.ConfigSnapshot||archived.Filename!=task.Filename {
				t.Fatalf("client build history was not persisted: %+v %v",archived,err)
			}
			if err:=db.AutoMigrate(&model.DevicePolicy{},&model.AuditConn{},&model.Oauth{},
				&model.NotificationSetting{},&model.NotificationDelivery{},
				&model.AuditRetentionPolicy{},
				&model.ClientBuildProfile{},&model.ClientBuildTask{});err!=nil{
				t.Fatalf("repeated migrations are not safe: %v",err)
			}
			var count int64
			if err:=db.Model(&model.AuditConn{}).Count(&count).Error;err!=nil||count!=1 {
				t.Fatalf("repeated migration changed historical audit: %d %v",count,err)
			}
			verifyLargeDirectoryQueriesAcrossDrivers(t,db)
		})
	}
}

func verifyLargeDirectoryQueriesAcrossDrivers(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err:=db.AutoMigrate(&model.Group{},&model.User{},&model.GroupMembership{},&model.GroupAnchor{},&model.Contact{},&model.Peer{},&model.DeviceActiveConnection{},&model.DeviceDisconnectRequest{});err!=nil{t.Fatal(err)}
	if !db.Migrator().HasIndex(&model.Peer{},"idx_peers_recent")||!db.Migrator().HasIndex(&model.DeviceDisconnectRequest{},"idx_disconnect_device_status"){t.Fatal("directory or session index is missing")}
	tx:=db.Begin()
	if tx.Error!=nil{t.Fatal(tx.Error)}
	defer tx.Rollback()
	oldDB,oldService:=DB,AllService
	DB,AllService=tx,&Service{GroupService:&GroupService{},PeerService:&PeerService{},UserService:&UserService{}}
	defer func(){DB,AllService=oldDB,oldService}()
	group:=model.Group{Name:"Driver directory",Type:model.GroupTypeShare}
	if err:=tx.Create(&group).Error;err!=nil{t.Fatal(err)}
	viewer:=model.User{Username:"driver-directory-viewer",GroupId:group.Id,Status:1}
	owner:=model.User{Username:"driver-directory-owner",GroupId:group.Id,Status:1}
	for _,user:=range []*model.User{&viewer,&owner}{if err:=tx.Create(user).Error;err!=nil{t.Fatal(err)}}
	if err:=tx.Create(&model.GroupMembership{GroupId:group.Id,UserId:owner.Id}).Error;err!=nil{t.Fatal(err)}
	if err:=tx.Create(&model.Peer{Id:"driver-directory-peer",UserId:owner.Id}).Error;err!=nil{t.Fatal(err)}
	page,err:=AllService.PeerService.SharedDeviceList(&viewer,1,10,"","all",0)
	if err!=nil||page.Total!=1||len(page.List)!=1||page.List[0].Id!="driver-directory-peer"{t.Fatalf("shared directory query: %+v %v",page,err)}
	roster,err:=AllService.GroupService.GroupRoster(group.Id,1,1,"owner",false)
	if err!=nil||roster.Total!=1||len(roster.Users)!=1||roster.Users[0].Id!=owner.Id{t.Fatalf("group roster query: %+v %v",roster,err)}
	if err:=EnrichGroupDirectory([]*model.Group{&group});err!=nil{t.Fatal(err)}
	if group.MemberCount!=2||group.DeviceCount!=1{t.Fatalf("group summary: %+v",group)}
}
