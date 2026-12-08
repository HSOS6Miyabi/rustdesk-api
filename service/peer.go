package service

import (
	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

type PeerService struct {
}

// FindById 根据id查找
func (ps *PeerService) FindById(id string) *model.Peer {
	p := &model.Peer{}
	DB.Where("id = ?", id).First(p)
	return p
}
// FindHeartbeatPeerById reads only fields required by the heartbeat protocol.
func (ps *PeerService) FindHeartbeatPeerById(id string) *model.Peer {
    peer, _ := ps.FindHeartbeatPeerByIdWithError(id)
    return peer
}
func (ps *PeerService) FindHeartbeatPeerByIdWithError(id string) (*model.Peer,error) {
    peer:=&model.Peer{}
    err:=DB.Select("row_id", "id", "uuid", "user_id", "group_id", "last_online_time").
        Where("id = ?",id).Take(peer).Error
    return peer,err
}

func (ps *PeerService) FindByUuid(uuid string) *model.Peer {
	p := &model.Peer{}
	DB.Where("uuid = ?", uuid).First(p)
	return p
}
func (ps *PeerService) InfoByRowId(id uint) *model.Peer {
	p := &model.Peer{}
	DB.Where("row_id = ?", id).First(p)
	return p
}

// FindByUserIdAndUuid 根据用户id和uuid查找peer
func (ps *PeerService) FindByUserIdAndUuid(uuid string, userId uint) *model.Peer {
	p := &model.Peer{}
	DB.Where("uuid = ? and user_id = ?", uuid, userId).First(p)
	return p
}

// A regular client login may associate an unowned device with its account.
// Deployment and explicit assignment are authoritative for managed devices.
func bindLoginDevice(tx *gorm.DB, deviceID, uuid string, userID uint) error {
	if deviceID == "" || uuid == "" || userID == 0 ||
		(Config != nil && Config.App.RequireDeviceDeployment) { return nil }
	return tx.Model(&model.Peer{}).
		Where("id = ? AND uuid = ? AND user_id = ?", deviceID, uuid, 0).
		Update("user_id", userID).Error
}

func (ps *PeerService) UuidBindUserId(deviceId string, uuid string, userId uint) {
	if err := bindLoginDevice(DB, deviceId, uuid, userId); err != nil && Logger != nil {
		Logger.WithError(err).Warn("cannot associate device with account")
	}
}

// EraseUserId 清除用户id, 用于用户删除
func (ps *PeerService) EraseUserId(userId uint) error {
	return DB.Model(&model.Peer{}).Where("user_id = ?", userId).Update("user_id", 0).Error
}

// ListByUserIds 根据用户id取列表
func (ps *PeerService) ListByUserIds(userIds []uint, page, pageSize uint) (res *model.PeerList) {
	res = &model.PeerList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.Peer{})
	tx.Where("user_id in (?)", userIds)
	tx.Count(&res.Total)
	tx.Order("row_id ASC").Scopes(Paginate(page, pageSize))
	tx.Find(&res.Peers)
	return
}

func (ps *PeerService) List(page, pageSize uint, where func(tx *gorm.DB), sort ...string) *model.PeerList {
	res, _ := ps.ListWithError(page, pageSize, where, sort...)
	return res
}

func (ps *PeerService) ListWithError(page, pageSize uint, where func(tx *gorm.DB), sort ...string) (*model.PeerList, error) {
	page, pageSize = NormalizePagination(page, pageSize)
	res := &model.PeerList{}
	res.Page, res.PageSize = int64(page), int64(pageSize)
	res.Peers = make([]*model.Peer,0)
	tx := DB.Model(&model.Peer{})
	if where != nil { where(tx) }
	if err := tx.Count(&res.Total).Error; err != nil { return res, err }
	if err := tx.Order("row_id ASC").Scopes(Paginate(page,pageSize),SortScope(sort...)).Find(&res.Peers).Error; err != nil { return res, err }
	return res, nil
}

// ListFilterByUserId 根据用户id过滤Peer列表
func (ps *PeerService) ListFilterByUserId(page, pageSize uint, where func(tx *gorm.DB), userId uint) (res *model.PeerList) {
	userWhere := func(tx *gorm.DB) {
		tx.Where("user_id = ?", userId)
		// 如果还有额外的筛选条件，执行它
		if where != nil {
			where(tx)
		}
	}
	return ps.List(page, pageSize, userWhere)
}

// Create 创建
func (ps *PeerService) Create(u *model.Peer) error {
	if u == nil { return gorm.ErrInvalidData }
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := lockDeviceGroup(tx, u.GroupId); err != nil { return err }
		return tx.Create(u).Error
	})
}

// Delete 删除, 同时也应该删除token
func (ps *PeerService) Delete(u *model.Peer) error {
	if u == nil || u.RowId == 0 {
		return gorm.ErrRecordNotFound
	}
	return ps.DeleteInScope([]uint{u.RowId}, AdminRoleAccess{Global: true})
}

// GetUuidListByIDs 根据ids获取uuid列表
func (ps *PeerService) GetUuidListByIDs(ids []uint) ([]string, error) {
	var uuids []string
	err := DB.Model(&model.Peer{}).
		Where("row_id in (?)", ids).
		Pluck("uuid", &uuids).Error
	//过滤uuids中的空字符串
	var newUuids []string
	for _, uuid := range uuids {
		if uuid != "" {
			newUuids = append(newUuids, uuid)
		}
	}
	return newUuids, err
}

// BatchDelete 批量删除, 同时也应该删除token
func (ps *PeerService) BatchDelete(ids []uint) error {
	return ps.DeleteInScope(ids, AdminRoleAccess{Global: true})
}

// Update 更新
func (ps *PeerService) Update(u *model.Peer, fields ...string) error {
	if u == nil || u.RowId == 0 { return gorm.ErrRecordNotFound }
	return DB.Transaction(func(tx *gorm.DB) error {
		if u.GroupId != 0 {
			if err := lockDeviceGroup(tx, u.GroupId); err != nil { return err }
		}
		query := tx.Model(&model.Peer{}).Where("row_id = ?", u.RowId)
		if len(fields) > 0 { query = query.Select(fields) }
		result := query.Updates(u)
		if result.Error != nil { return result.Error }
		if result.RowsAffected == 0 {
			var count int64
			if err := tx.Model(&model.Peer{}).Where("row_id = ?", u.RowId).Count(&count).Error; err != nil { return err }
			if count == 0 { return gorm.ErrRecordNotFound }
		}
		return nil
	})
}
