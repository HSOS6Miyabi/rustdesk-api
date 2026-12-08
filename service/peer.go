package service

import (
	"errors"
	"slices"
	"strings"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
func validatePeerIdentifier(tx *gorm.DB, id string, except uint) error {
	if id != strings.TrimSpace(id) || !utils.ValidDeviceID(id) {
		return errors.New("请输入有效的设备 ID")
	}
	query := tx.Model(&model.Peer{}).Where("id = ?", id)
	if except != 0 { query = query.Where("row_id <> ?", except) }
	var count int64
	if err := query.Count(&count).Error; err != nil { return err }
	if count != 0 { return errors.New("设备 ID 已存在") }
	return nil
}

func (ps *PeerService) Create(u *model.Peer) error {
	if u == nil { return gorm.ErrInvalidData }
	u.Id = strings.TrimSpace(u.Id)
	u.RowId = 0
	unlock := lockDeviceSession(u.Id)
	defer unlock()
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := lockDeviceGroup(tx, u.GroupId); err != nil { return err }
		if err := validatePeerIdentifier(tx, u.Id, 0); err != nil { return err }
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

var ErrPeerManagementForbidden = errors.New("device is outside the permitted management scope")

// Update updates device information as a full administrator.
func (ps *PeerService) Update(u *model.Peer, fields ...string) error {
	return ps.updateInScope(u, AdminRoleAccess{Global:true}, false, fields)
}

// UpdateInScope checks the current owner and device identity while the row is locked.
// Explicit fields are required so omitted values cannot be accidentally cleared.
func (ps *PeerService) UpdateInScope(u *model.Peer, scope AdminRoleAccess, fields ...string) error {
	return ps.updateInScope(u, scope, true, fields)
}

func (ps *PeerService) updateInScope(u *model.Peer, scope AdminRoleAccess, explicit bool, fields []string) error {
	if u == nil || u.RowId == 0 { return gorm.ErrRecordNotFound }
	if !scope.Global && len(scope.UserIDs) == 0 { return ErrPeerManagementForbidden }
	selected := func(column, field string) bool {
		return (!explicit && len(fields) == 0) || slices.Contains(fields,column) || slices.Contains(fields,field)
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		// Group assignments and group deletion use the same group-first lock order.
		if u.GroupId != 0 && selected("group_id","GroupId") {
			if err := lockDeviceGroup(tx, u.GroupId); err != nil { return err }
		}
		var current model.Peer
		err := tx.Clauses(clause.Locking{Strength:"UPDATE"}).Where("row_id = ?", u.RowId).Take(&current).Error
		if errors.Is(err,gorm.ErrRecordNotFound) && !scope.Global { return ErrPeerManagementForbidden }
		if err != nil { return err }
		if !scope.Global {
			if !ScopeCanViewUser(scope,current.UserId) ||
				(selected("id","Id") && u.Id != current.Id) ||
				(selected("uuid","Uuid") && u.Uuid != current.Uuid) ||
				selected("user_id","UserId") {
				return ErrPeerManagementForbidden
			}
		}
		if explicit && len(fields) == 0 { return nil }
		if selected("id","Id") && (len(fields) > 0 || u.Id != "") && u.Id != current.Id {
			u.Id = strings.TrimSpace(u.Id)
			if err := validatePeerIdentifier(tx, u.Id, current.RowId); err != nil { return err }
		}
		query := tx.Model(&model.Peer{}).Where("row_id = ?", u.RowId)
		if !scope.Global { query = query.Where("user_id = ?",current.UserId) }
		if len(fields) > 0 { query = query.Select(fields) }
		return query.Updates(u).Error
	})
}
