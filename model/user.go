package model

import (
	"regexp"
	"strings"
	"unicode"
)

type User struct {
	IdModel
	Username string `json:"username" gorm:"default:'';not null;uniqueIndex"`
	Email    string `json:"email" gorm:"default:'';not null;index"`
	// Email	string     	`json:"email" `
	Password string     `json:"-" gorm:"default:'';not null;"`
	Nickname string     `json:"nickname" gorm:"default:'';not null;"`
	LDAPIdentity *string `json:"-" gorm:"column:ldap_identity;size:64;uniqueIndex"`
	LegacyLoginName string `json:"-" gorm:"default:'';not null;index"`
	Avatar   string     `json:"avatar" gorm:"default:'';not null;"`
	GroupId  uint       `json:"group_id" gorm:"default:0;not null;index"`
	IsAdmin  *bool      `json:"is_admin" gorm:"default:0;not null;"`
	Status   StatusCode `json:"status" gorm:"default:1;not null;"`
	Remark   string     `json:"remark" gorm:"default:'';not null;"`
	TimeModel
	DeviceCount int64 `json:"device_count" gorm:"-"`
}

// BeforeSave 钩子用于确保 email 字段有合理的默认值
//func (u *User) BeforeSave(tx *gorm.DB) (err error) {
//	// 如果 email 为空，设置为默认值
//	if u.Email == "" {
//		u.Email = fmt.Sprintf("%s@example.com", u.Username)
//	}
//	return nil
//}

type UserList struct {
	Users []*User `json:"list,omitempty"`
	Pagination
}

var UserRouteNames = []string{
	"MyTagList", "MyAddressBookList", "MyInfo", "MyAddressBookCollection", "MyPeer", "MyShareRecordList", "MyLoginLog",
}
var AdminRouteNames = []string{"*"}

var generatedProfileUsername = regexp.MustCompile("(?i)^(oauth_|account_)[a-z0-9]{16,}$")

// UsableProfileUsername applies to newly selected usernames. Existing names
// remain valid login identifiers until explicitly changed.
func UsableProfileUsername(value string) bool {
	if n := len([]rune(value)); n < 2 || n > 64 {
		return false
	}
	if generatedProfileUsername.MatchString(value) {
		return false
	}
	for _, ch := range value {
		if ch == '@' || unicode.IsSpace(ch) || unicode.IsControl(ch) {
			return false
		}
	}
	return true
}

func (u *User) NeedsProfileCompletion() bool {
	if u == nil { return false }
	name := strings.TrimSpace(u.Username)
	return name == "" || strings.Contains(name, "@") || generatedProfileUsername.MatchString(name)
}
