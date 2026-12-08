package service

import (
	"errors"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

func TestScopedDeviceUpdateChecksCurrentOwnerAndIdentity(t *testing.T) {
	defer setupGroupDB(t)()
	peer := &model.Peer{Id:"workstation",Uuid:"device-uuid",UserId:1,Alias:"before"}
	if err := DB.Create(peer).Error; err != nil { t.Fatal(err) }
	svc := &PeerService{}
	scope := AdminRoleAccess{UserIDs:[]uint{1}}
	if err := svc.UpdateInScope(&model.Peer{RowId:peer.RowId,Alias:"updated"},scope,"alias"); err != nil { t.Fatal(err) }
	for _, tc := range []struct{
		peer model.Peer
		fields []string
	}{
		{model.Peer{RowId:peer.RowId,Id:"another"},[]string{"id"}},
		{model.Peer{RowId:peer.RowId,Uuid:"another"},[]string{"uuid"}},
		{model.Peer{RowId:peer.RowId,UserId:2},[]string{"user_id"}},
	} {
		if err := svc.UpdateInScope(&tc.peer,scope,tc.fields...); !errors.Is(err,ErrPeerManagementForbidden) {
			t.Fatalf("identity or ownership modification was accepted: %v",err)
		}
	}
	if err := DB.Model(peer).Update("user_id",2).Error; err != nil { t.Fatal(err) }
	if err := svc.UpdateInScope(&model.Peer{RowId:peer.RowId,Alias:"unauthorized"},scope,"alias"); !errors.Is(err,ErrPeerManagementForbidden) {
		t.Fatalf("previous owner scope was accepted: %v",err)
	}
	if err := svc.UpdateInScope(&model.Peer{RowId:peer.RowId},scope); !errors.Is(err,ErrPeerManagementForbidden) {
		t.Fatalf("empty update did not check ownership: %v",err)
	}
	if err := svc.UpdateInScope(&model.Peer{RowId:peer.RowId},AdminRoleAccess{Global:true}); err != nil { t.Fatal(err) }
	var current model.Peer
	if err := DB.Where("row_id = ?",peer.RowId).Take(&current).Error; err != nil { t.Fatal(err) }
	if current.Id!="workstation" || current.Uuid!="device-uuid" || current.Alias!="updated" || current.UserId!=2 {
		t.Fatalf("unexpected device state: %+v",current)
	}
	if err := svc.UpdateInScope(&model.Peer{RowId:99999},AdminRoleAccess{Global:true}); !errors.Is(err,gorm.ErrRecordNotFound) {
		t.Fatalf("missing device: %v",err)
	}
}
