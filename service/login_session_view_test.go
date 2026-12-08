package service

import (
	"errors"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

func TestLoginSessionViewSortsAcrossPagesAndResolvesLegacyRecords(t *testing.T) {
	defer setupGroupDB(t)()
	users := seedGroups(t)
	if err := DB.AutoMigrate(&model.UserToken{}, &model.LoginLog{}); err != nil { t.Fatal(err) }
	now := time.Now().Unix()
	tokens := []model.UserToken{
		{UserId:users["other"].Id, Token:"first", DeviceId:"desktop", ExpiredAt:now+3600},
		{UserId:users["contact"].Id, Token:"second", DeviceUuid:"legacy-uuid", ExpiredAt:now-3600},
		{UserId:users["admin"].Id, Token:"third", DeviceId:"admin-desk", ExpiredAt:now+3600},
	}
	if err := DB.Create(&tokens).Error; err != nil { t.Fatal(err) }
	logs := []model.LoginLog{
		{UserId:tokens[0].UserId, UserTokenId:tokens[0].Id, Ip:"192.0.2.20", Client:"web", Platform:"windows"},
		{UserId:tokens[1].UserId, Uuid:tokens[1].DeviceUuid, Ip:"192.0.2.10", Client:"app", Platform:"linux"},
		{UserId:tokens[2].UserId, UserTokenId:tokens[2].Id, Ip:"192.0.2.30", Client:"webadmin", Platform:"web"},
		{UserId:tokens[2].UserId, UserTokenId:tokens[0].Id, Ip:"wrong-account", Client:"wrong"},
	}
	if err := DB.Create(&logs).Error; err != nil { t.Fatal(err) }
	for _, sort := range []struct{
		field string
		want uint
	}{
		{"username",tokens[2].Id}, {"login_ip",tokens[1].Id}, {"client",tokens[1].Id},
		{"platform",tokens[1].Id}, {"active",tokens[1].Id}, {"current",tokens[1].Id},
	} {
		rows,total,err := ListLoginSessions(0,true,tokens[0].Token,1,1,sort.field,"asc")
		if err != nil || total != 3 || len(rows) != 1 || rows[0].ID != sort.want {
			t.Fatalf("sort %s: %+v, total %d, error %v",sort.field,rows,total,err)
		}
	}
	rows,total,err := ListLoginSessions(tokens[0].UserId,false,tokens[0].Token,1,10,"id","asc")
	if err != nil || total != 1 || len(rows) != 1 || rows[0].LoginIP != "192.0.2.20" || !rows[0].Current || !rows[0].Active {
		t.Fatalf("owned session view: %+v, total %d, error %v", rows,total,err)
	}
	rows,total,err = ListLoginSessions(0,true,"",2,1,"login_ip","asc")
	if err != nil || total != 3 || len(rows) != 1 || rows[0].ID != tokens[0].Id { t.Fatalf("second page: %+v %v",rows,err) }
	rows,_,err = ListLoginSessions(0,true,"",3,1,"login_ip","asc")
	if err != nil || len(rows) != 1 || !rows[0].OwnerIsAdmin { t.Fatalf("administrator session: %+v %v",rows,err) }
}

func TestManagedSessionRevocationIsAtomic(t *testing.T) {
	defer setupGroupDB(t)()
	users := seedGroups(t)
	if err := DB.AutoMigrate(&model.UserToken{}); err != nil { t.Fatal(err) }
	tokens := []model.UserToken{
		{UserId:users["other"].Id,Token:"ordinary"},
		{UserId:users["admin"].Id,Token:"protected"},
	}
	if err := DB.Create(&tokens).Error; err != nil { t.Fatal(err) }
	if err := RevokeManagedLoginSessions([]uint{tokens[0].Id,tokens[1].Id},false); !errors.Is(err,gorm.ErrRecordNotFound) { t.Fatalf("mixed revocation: %v",err) }
	var count int64
	if err := DB.Model(&model.UserToken{}).Count(&count).Error; err != nil || count != 2 { t.Fatalf("partial revocation: %d %v",count,err) }
	if err := RevokeManagedLoginSessions([]uint{tokens[0].Id,tokens[0].Id},false); err != nil { t.Fatal(err) }
	if err := RevokeManagedLoginSessions([]uint{tokens[1].Id},true); err != nil { t.Fatal(err) }
	if err := DB.Model(&model.UserToken{}).Count(&count).Error; err != nil || count != 0 { t.Fatalf("remaining sessions: %d %v",count,err) }
}
