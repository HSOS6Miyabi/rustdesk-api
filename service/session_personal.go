package service

import (
	"github.com/lejianwen/rustdesk-api/v2/internal/logrange"
    "errors"
    "time"

    "github.com/lejianwen/rustdesk-api/v2/model"
)

func ownedSessionDeviceIDs(userID uint) interface{} {
    return DB.Model(&model.Peer{}).Select("id").Where("user_id = ?",userID)
}

func ListOwnedActiveDeviceSessions(userID,page,size uint,sort ...string) ([]model.DeviceActiveConnection,int64,error) {
    rows:=[]model.DeviceActiveConnection{}
    var total int64
    q:=DB.Model(&model.DeviceActiveConnection{}).
        Where("device_id IN (?)",ownedSessionDeviceIDs(userID)).
        Where("last_seen_at >= ?",time.Now().Unix()-sessionAliveSeconds)
    if err:=q.Count(&total).Error;err!=nil{return nil,0,err}
    if err:=q.Order("last_seen_at DESC").Scopes(Paginate(page,size),SortScope(sort...)).Find(&rows).Error;err!=nil{return nil,0,err}
    return rows,total,nil
}

func ListOwnedDisconnectRequests(userID,page,size uint,sort ...string) ([]model.DeviceDisconnectRequest,int64,error) {
 return ListOwnedDisconnectRequestsInRange(userID,page,size,logrange.Range{},sort...)
}

func ListOwnedDisconnectRequestsInRange(userID,page,size uint, bounds logrange.Range,sort ...string) ([]model.DeviceDisconnectRequest,int64,error) {
    rows:=[]model.DeviceDisconnectRequest{}
    var total int64
    q:=DB.Model(&model.DeviceDisconnectRequest{}).Where(
        "(requested_by = ? OR device_id IN (?))",userID,ownedSessionDeviceIDs(userID))
	q = ApplyLogDateRange(q, bounds)
    if err:=q.Count(&total).Error;err!=nil{return nil,0,err}
    if err:=q.Order("id DESC").Scopes(Paginate(page,size),SortScope(sort...)).Find(&rows).Error;err!=nil{return nil,0,err}
    return rows,total,nil
}

func RequestOwnedDeviceDisconnect(userID uint,deviceID string,connID int32) error {
    if userID==0 || deviceID=="" {return errors.New("请选择自己名下的设备")}
    return requestDeviceDisconnect(deviceID,connID,userID,true)
}
