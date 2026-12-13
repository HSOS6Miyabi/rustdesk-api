package service

import (
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

func TestSessionManagementRejectsStaleAndInvalidRequests(t *testing.T) {
	cleanup:=setupGroupDB(t)
	defer cleanup()
	if err:=DB.AutoMigrate(&model.DeviceActiveConnection{},&model.DeviceDisconnectRequest{});err!=nil{t.Fatal(err)}
	peer:=&model.Peer{Id:"session-pc"}
	if err:=DB.Create(peer).Error;err!=nil{t.Fatal(err)}
	if _,err:=SynchronizeDeviceSessions(peer,make([]int32,maxConnectionsPerHeartbeat+1));err==nil{
		t.Fatal("oversized heartbeat was accepted")
	}
	if err:=RequestDeviceDisconnect(peer.Id,10,1);err==nil{
		t.Fatal("nonexistent active connection was accepted")
	}
	if err:=DB.Create(&model.DeviceActiveConnection{
		DeviceId:peer.Id,ConnId:10,LastSeenAt:time.Now().Unix()-sessionAliveSeconds-10,
	}).Error;err!=nil{t.Fatal(err)}
	if err:=RequestDeviceDisconnect(peer.Id,10,1);err==nil{
		t.Fatal("stale active connection was accepted")
	}
	rows,count,err:=ListActiveDeviceSessions(1,20)
	if err!=nil||count!=0||len(rows)!=0{t.Fatalf("stale session is visible: %v %v",rows,err)}
	for _,test:=range []struct{id string;conn int32;user uint}{
		{"",10,1},{"session-pc",0,1},{"session-pc",10,0},
	}{
		if err:=RequestDeviceDisconnect(test.id,test.conn,test.user);err==nil{
			t.Fatalf("invalid request accepted: %+v",test)
		}
	}
}

func TestOwnedDisconnectChecksCurrentDeviceAndDoesNotDuplicate(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.DeviceActiveConnection{}, &model.DeviceDisconnectRequest{}); err != nil { t.Fatal(err) }
	peer := model.Peer{Id:"owned-session-device", Uuid:"owned-session-uuid", UserId:7}
	if err := DB.Create(&peer).Error; err != nil { t.Fatal(err) }
	if _, err := SynchronizeDeviceSessions(&peer, []int32{21}); err != nil { t.Fatal(err) }
	if err := RequestOwnedDeviceDisconnect(8, peer.Id, 21); err == nil { t.Fatal("another account queued a disconnect") }
	for i:=0; i<2; i++ {
		if err := RequestOwnedDeviceDisconnect(7, peer.Id, 21); err != nil { t.Fatal(err) }
	}
	var count int64
	if err := DB.Model(&model.DeviceDisconnectRequest{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("duplicate or unauthorized request: %d %v", count, err)
	}
	if err := DB.Model(&peer).Update("user_id", 8).Error; err != nil { t.Fatal(err) }
	if err := RequestOwnedDeviceDisconnect(7, peer.Id, 21); err == nil { t.Fatal("former owner queued a disconnect") }
	if err := DB.Delete(&peer).Error; err != nil { t.Fatal(err) }
	if err := RequestDeviceDisconnect(peer.Id, 21, 8); err == nil { t.Fatal("orphaned session accepted") }
}

func TestSharedSessionHeartbeatsUsePersistedState(t *testing.T) {
	defer setupGroupDB(t)()
	t.Setenv("RUSTDESK_API_MULTI_INSTANCE_CACHE", "1")
	if err := DB.AutoMigrate(&model.DeviceActiveConnection{}, &model.DeviceDisconnectRequest{}); err != nil { t.Fatal(err) }
	peer := model.Peer{Id:"shared-session-device", Uuid:"shared-session-uuid"}
	if err := DB.Create(&peer).Error; err != nil { t.Fatal(err) }
	if _, err := SynchronizeDeviceSessions(&peer, []int32{31}); err != nil { t.Fatal(err) }
	// Another instance replaces the active session set.
	if err := DB.Where("device_id = ?", peer.Id).Delete(&model.DeviceActiveConnection{}).Error; err != nil { t.Fatal(err) }
	if err := DB.Create(&model.DeviceActiveConnection{DeviceId:peer.Id, ConnId:32, LastSeenAt:time.Now().Unix()}).Error; err != nil { t.Fatal(err) }
	if _, err := SynchronizeDeviceSessions(&peer, []int32{31}); err != nil { t.Fatal(err) }
	rows, count, err := ListActiveDeviceSessions(1, 20)
	if err != nil || count != 1 || len(rows) != 1 || rows[0].ConnId != 31 {
		t.Fatalf("local snapshot hid database changes: %v %d %v", rows, count, err)
	}
	if _, err := SynchronizeDeviceSessions(&peer, nil); err != nil { t.Fatal(err) }
	if err := DB.Create(&model.DeviceActiveConnection{DeviceId:peer.Id, ConnId:33, LastSeenAt:time.Now().Unix()}).Error; err != nil { t.Fatal(err) }
	if _, err := SynchronizeDeviceSessions(&peer, nil); err != nil { t.Fatal(err) }
	if _, count, err := ListActiveDeviceSessions(1, 20); err != nil || count != 0 {
		t.Fatalf("stale idle snapshot preserved closed sessions: %d %v", count, err)
	}
}

func TestSharedIdleHeartbeatsAvoidWriteTransactions(t *testing.T) {
	defer setupGroupDB(t)()
	t.Setenv("RUSTDESK_API_MULTI_INSTANCE_CACHE","1")
	if err:=DB.AutoMigrate(&model.DeviceActiveConnection{},&model.DeviceDisconnectRequest{});err!=nil{t.Fatal(err)}
	peer:=model.Peer{Id:"idle-shared-peer",Uuid:"idle-shared-uuid"}
	if err:=DB.Create(&peer).Error;err!=nil{t.Fatal(err)}
	deletes:=0
	key:="perf:shared_idle_delete"
	if err:=DB.Callback().Delete().Before("gorm:delete").Register(key,func(*gorm.DB){deletes++});err!=nil{t.Fatal(err)}
	defer DB.Callback().Delete().Remove(key)
	for i:=0;i<10;i++{if _,err:=SynchronizeDeviceSessions(&peer,nil);err!=nil{t.Fatal(err)}}
	if deletes!=0{t.Fatalf("idle devices issued %d DELETE operations",deletes)}
	if err:=DB.Create(&model.DeviceActiveConnection{DeviceId:peer.Id,ConnId:123,LastSeenAt:time.Now().Unix()}).Error;err!=nil{t.Fatal(err)}
	if _,err:=SynchronizeDeviceSessions(&peer,nil);err!=nil{t.Fatal(err)}
	if deletes!=1{t.Fatalf("persisted activity was not cleaned: %d",deletes)}
}
