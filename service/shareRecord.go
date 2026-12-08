package service

import (
	"errors"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

type ShareRecordService struct {
}

// InfoById 根据用户id取用户信息
func (srs *ShareRecordService) InfoById(id uint) *model.ShareRecord {
	u := &model.ShareRecord{}
	DB.Where("id = ?", id).First(u)
	return u
}

func (srs *ShareRecordService) List(page, pageSize uint, where func(tx *gorm.DB), sort ...string) *model.ShareRecordList {
	res, _ := srs.ListWithError(page, pageSize, where, sort...)
	return res
}

func (srs *ShareRecordService) ListWithError(page, pageSize uint, where func(tx *gorm.DB), sort ...string) (*model.ShareRecordList, error) {
	page, pageSize = NormalizePagination(page, pageSize)
	res := &model.ShareRecordList{ShareRecords: make([]*model.ShareRecord, 0)}
	res.Page, res.PageSize = int64(page), int64(pageSize)
	tx := DB.Model(&model.ShareRecord{})
	if where != nil { where(tx) }
	if err := tx.Count(&res.Total).Error; err != nil { return res, err }
	if err := tx.Order("id DESC").Scopes(Paginate(page, pageSize), SortScope(sort...)).Find(&res.ShareRecords).Error; err != nil {
		return res, err
	}
	return res, nil
}

// Create 创建
func (srs *ShareRecordService) Create(u *model.ShareRecord) error {
	res := DB.Create(u).Error
	return res
}
func (srs *ShareRecordService) Delete(u *model.ShareRecord) error {
	return DB.Delete(u).Error
}

// Update 更新
func (srs *ShareRecordService) Update(u *model.ShareRecord) error {
	return DB.Model(u).Updates(u).Error
}

func (srs *ShareRecordService) BatchDelete(ids []uint) error {
	return srs.deleteRecords(0, ids)
}

// DeleteOwned deletes only the specified account's records, atomically.
func (srs *ShareRecordService) DeleteOwned(userID uint, ids []uint) error {
	if userID == 0 { return errors.New("account ID is required") }
	return srs.deleteRecords(userID, ids)
}

func (srs *ShareRecordService) deleteRecords(userID uint, ids []uint) error {
	if len(ids) == 0 || len(ids) > MaxShareRecordBatchSize { return errors.New("invalid share record selection") }
	unique := make(map[uint]bool, len(ids))
	selected := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id == 0 { return errors.New("share record ID is required") }
		if !unique[id] { unique[id] = true; selected = append(selected, id) }
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		query := tx.Where("id IN ?", selected)
		if userID != 0 { query = query.Where("user_id = ?", userID) }
		result := query.Delete(&model.ShareRecord{})
		if result.Error != nil { return result.Error }
		if result.RowsAffected != int64(len(selected)) { return gorm.ErrRecordNotFound }
		return nil
	})
}

const MaxShareRecordBatchSize = 200
