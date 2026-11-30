package service

import (
	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func lockMembershipGroup(tx *gorm.DB, id uint) (*model.Group, error) {
	var group model.Group
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&group).Error
	return &group, err
}

const anchorMemberExists = `EXISTS (SELECT 1 FROM users u WHERE u.id = group_anchors.user_id AND
    (u.group_id = group_anchors.group_id OR EXISTS (SELECT 1 FROM group_memberships m
        WHERE m.group_id = group_anchors.group_id AND m.user_id = u.id)))`

func validGroupAnchors(db *gorm.DB) *gorm.DB {
	return db.Model(&model.GroupAnchor{}).Where(anchorMemberExists).
		Where("group_id IN (?)", db.Model(&model.Group{}).Select("id").Where("type = ?", model.GroupTypeAnchor))
}

// CleanGroupAnchors removes obsolete directory grants without enrolling accounts.
func CleanGroupAnchors(tx *gorm.DB) error {
	return tx.Where("NOT ("+anchorMemberExists+") OR group_id NOT IN (?)",
		tx.Model(&model.Group{}).Select("id").Where("type = ?", model.GroupTypeAnchor)).Delete(&model.GroupAnchor{}).Error
}
