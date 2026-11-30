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

// anchorMemberQuery checks the account and both forms of group membership.
// The outer columns refer to the anchor table in the current database schema.
func anchorMemberQuery(db *gorm.DB) *gorm.DB {
	stmt := &gorm.Statement{DB: db}
	users := db.Model(&model.User{}).Select("1")
	if err := stmt.Parse(&model.GroupAnchor{}); err != nil {
		users.AddError(err)
		return users
	}
	group := clause.Column{Table: stmt.Schema.Table, Name: "group_id"}
	user := clause.Column{Table: stmt.Schema.Table, Name: "user_id"}
	additional := db.Model(&model.GroupMembership{}).Select("1").Where("group_id = ? AND user_id = ?", group, user)
	return users.Where("id = ?", user).Where("(group_id = ? OR EXISTS (?))", group, additional)
}

func validGroupAnchors(db *gorm.DB) *gorm.DB {
	return db.Model(&model.GroupAnchor{}).Where("EXISTS (?)", anchorMemberQuery(db)).
		Where("group_id IN (?)", db.Model(&model.Group{}).Select("id").Where("type = ?", model.GroupTypeAnchor))
}

// CleanGroupAnchors removes obsolete directory grants without enrolling accounts.
func CleanGroupAnchors(db *gorm.DB) error {
	return db.Where("NOT EXISTS (?) OR group_id NOT IN (?)", anchorMemberQuery(db),
		db.Model(&model.Group{}).Select("id").Where("type = ?", model.GroupTypeAnchor)).Delete(&model.GroupAnchor{}).Error
}
