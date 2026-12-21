package service

import (
	"errors"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

type TagService struct {
}

func (s *TagService) Info(id uint) *model.Tag {
	p := &model.Tag{}
	DB.Where("id = ?", id).First(p)
	return p
}
func (s *TagService) InfoByUserIdAndNameAndCollectionId(userid uint, name string, cid uint) *model.Tag {
	p := &model.Tag{}
	DB.Where("user_id = ? and name = ? and collection_id = ?", userid, name, cid).First(p)
	return p
}

func (s *TagService) ListByUserId(userId uint) (res *model.TagList) {
	res = s.List(1, 1000, func(tx *gorm.DB) {
		tx.Where("user_id = ?", userId)
	})
	return
}
func (s *TagService) ListByUserIdAndCollectionId(userId, cid uint) (res *model.TagList) {
	res = s.List(1, 1000, func(tx *gorm.DB) {
		tx.Where("user_id = ? and collection_id = ?", userId, cid)
		tx.Order("name asc")
	})
	return
}
func (s *TagService) UpdateTags(userID uint, tags map[string]uint) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		return syncDefaultTags(tx, userID, tags)
	})
}

func syncDefaultTags(tx *gorm.DB, userID uint, tags map[string]uint) error {
	if userID == 0 {
		return errors.New("user ID is required")
	}
	var saved []model.Tag
	if err := tx.Where("user_id = ? AND collection_id = 0", userID).Order("id ASC").Find(&saved).Error; err != nil {
		return err
	}
	seen := make(map[string]bool, len(saved))
	for _, tag := range saved {
		color, keep := tags[tag.Name]
		if !keep || seen[tag.Name] {
			if err := tx.Delete(&tag).Error; err != nil {
				return err
			}
			continue
		}
		seen[tag.Name] = true
		if color != tag.Color {
			if err := tx.Model(&tag).Update("color", color).Error; err != nil {
				return err
			}
		}
	}
	for name, color := range tags {
		if seen[name] {
			continue
		}
		if err := tx.Create(&model.Tag{UserId: userID, Name: name, Color: color}).Error; err != nil {
			return err
		}
	}
	return nil
}

// InfoById 根据用户id取用户信息
func (s *TagService) InfoById(id uint) *model.Tag {
	u := &model.Tag{}
	DB.Where("id = ?", id).First(u)
	return u
}

func (s *TagService) List(page, pageSize uint, where func(tx *gorm.DB), sort ...string) *model.TagList {
	res, _ := s.ListWithError(page, pageSize, where, sort...)
	return res
}

func (s *TagService) ListWithError(page, pageSize uint, where func(tx *gorm.DB), sort ...string) (*model.TagList, error) {
	page, pageSize = NormalizePagination(page, pageSize)
	res := &model.TagList{}
	res.Page, res.PageSize = int64(page), int64(pageSize)
	res.Tags = make([]*model.Tag, 0)
	tx := DB.Model(&model.Tag{})
	if where != nil {
		where(tx)
	}
	if err := tx.Count(&res.Total).Error; err != nil {
		return res, err
	}
	if err := tx.Order("id ASC").Scopes(Paginate(page, pageSize), SortScope(sort...)).Find(&res.Tags).Error; err != nil {
		return res, err
	}
	return res, nil
}

func validateTagCollection(tx *gorm.DB, tag *model.Tag) error {
	if tag == nil || tag.UserId == 0 {
		return errors.New("tag owner is required")
	}
	if tag.CollectionId == 0 {
		return nil
	}
	var collection model.AddressBookCollection
	return tx.Where("id = ? AND user_id = ?", tag.CollectionId, tag.UserId).First(&collection).Error
}

// Create 创建
func (s *TagService) Create(u *model.Tag) error {
	return s.CreateWithOperationAudit(u, nil)
}

const PersonalTagCreateAuditPath = "/api/admin/my/tag/create"

// CreateWithOperationAudit is limited to the canonical successful personal
// tag creation record, prepared by the already-authenticated HTTP middleware.
// A failed audit INSERT rolls back the ordinary tag creation.
func (s *TagService) CreateWithOperationAudit(u *model.Tag, audit *model.AuditOperation) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := validateTagCollection(tx, u); err != nil {
			return err
		}
		if audit != nil && (audit.Id != 0 || audit.UserId != u.UserId ||
			!audit.Success || audit.HttpStatus != 200 || audit.Method != "POST" ||
			audit.Path != PersonalTagCreateAuditPath) {
			return errors.New("invalid personal tag operation audit")
		}
		u.Id = 0
		if err := tx.Create(u).Error; err != nil {
			return err
		}
		if audit != nil {
			return tx.Create(audit).Error
		}
		return nil
	})
}
func (s *TagService) Delete(u *model.Tag) error {
	return DB.Delete(u).Error
}

// Update 更新
func (s *TagService) Update(u *model.Tag) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := validateTagCollection(tx, u); err != nil {
			return err
		}
		return tx.Model(u).Select("*").Omit("created_at").Updates(u).Error
	})
}
