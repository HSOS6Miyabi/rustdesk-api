package service

import (
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

func TestAccountAndDeviceEditsPreserveOmittedFields(t *testing.T) {
	defer setupGroupDB(t)()
	users := seedGroups(t)
	account := users["other"]
	if err := DB.Model(account).Updates(map[string]interface{}{"nickname":"old name","email":"member@example.test","remark":"old note"}).Error; err != nil { t.Fatal(err) }
	if err := (&UserService{}).Update(&model.User{IdModel:model.IdModel{Id:account.Id}}, "nickname", "remark"); err != nil { t.Fatal(err) }
	current := (&UserService{}).InfoById(account.Id)
	if current.Nickname != "" || current.Remark != "" || current.Email != "member@example.test" || current.Username != account.Username {
		t.Fatalf("incorrect account edit: %+v", current)
	}
	peer := model.Peer{Id:"desk", Uuid:"uuid", Hostname:"host", Alias:"old alias", Note:"old note", GroupId:7}
	if err := DB.Create(&peer).Error; err != nil { t.Fatal(err) }
	if err := (&PeerService{}).Update(&model.Peer{RowId:peer.RowId}, "alias", "note", "group_id"); err != nil { t.Fatal(err) }
	currentPeer := (&PeerService{}).InfoByRowId(peer.RowId)
	if currentPeer.Alias != "" || currentPeer.Note != "" || currentPeer.GroupId != 0 || currentPeer.Hostname != "host" || currentPeer.Uuid != "uuid" {
		t.Fatalf("incorrect device edit: %+v", currentPeer)
	}
}

func TestLastEnabledAdministratorRemainsAvailable(t *testing.T) {
	defer setupGroupDB(t)()
	users := seedGroups(t)
	admin := users["admin"]
	yes, no := true, false
	disabled := model.User{Username:"disabled-admin", GroupId:1, IsAdmin:&yes, Status:model.COMMON_STATUS_DISABLED}
	if err := DB.Create(&disabled).Error; err != nil { t.Fatal(err) }
	us := &UserService{}
	if err := us.Update(&model.User{IdModel:model.IdModel{Id:admin.Id}, Status:model.COMMON_STATUS_DISABLED}); err == nil {
		t.Fatal("last enabled administrator could be disabled")
	}
	if err := us.Update(&model.User{IdModel:model.IdModel{Id:admin.Id}, IsAdmin:&no}); err == nil {
		t.Fatal("last enabled administrator could be demoted")
	}
	if err := us.Delete(admin); err == nil {
		t.Fatal("last enabled administrator could be deleted")
	}
	if err := us.Update(&model.User{IdModel:model.IdModel{Id:admin.Id}, Nickname:"Updated"}); err != nil { t.Fatal(err) }
	if err := us.Update(&model.User{IdModel:model.IdModel{Id:disabled.Id}, Status:model.COMMON_STATUS_ENABLE}); err != nil { t.Fatal(err) }
	if err := us.Update(&model.User{IdModel:model.IdModel{Id:admin.Id}, Status:model.COMMON_STATUS_DISABLED}); err != nil { t.Fatal(err) }
	if err := us.Update(&model.User{IdModel:model.IdModel{Id:disabled.Id}, IsAdmin:&no}); err == nil {
		t.Fatal("remaining enabled administrator could be demoted")
	}
	if current := us.InfoById(admin.Id); current.Status != model.COMMON_STATUS_DISABLED || current.Nickname != "Updated" {
		t.Fatalf("unexpected administrator state: %+v", current)
	}
}
