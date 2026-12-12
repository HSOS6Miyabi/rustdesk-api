package model

const (
	GroupRoleMember = iota
	GroupRoleAdmin
	GroupRoleSeniorAdmin
	GroupRoleOwner
)

// GroupMembership represents an additional membership and its delegated group role.
type GroupMembership struct {
	GroupId uint `json:"group_id" gorm:"primaryKey;not null"`
	UserId uint `json:"user_id" gorm:"primaryKey;not null;index:idx_group_membership_user"`
	GroupRole int `json:"group_role" gorm:"not null;default:0"`
}

// GroupAnchor identifies public users visible to members of an anchor group.
type GroupAnchor struct {
	GroupId uint `json:"group_id" gorm:"primaryKey;not null"`
	UserId uint `json:"user_id" gorm:"primaryKey;not null"`
}
