package service

import (
	"errors"
	"strings"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func profileUsernameAvailable(tx *gorm.DB, name string, userID uint) (bool, error) {
	if name == "" { return false, nil }
	var count int64
	value := strings.ToLower(name)
	err := tx.Model(&model.User{}).Where("(LOWER(username) = ? OR LOWER(legacy_login_name) = ?) AND id <> ?", value, value, userID).Count(&count).Error
	return count == 0, err
}

func temporaryProfileUsername(tx *gorm.DB) (string, error) {
	for i := 0; i < 10; i++ {
		name := "account_" + strings.ToLower(utils.RandomString(16))
		available, err := profileUsernameAvailable(tx, name, 0)
		if err != nil { return "", err }
		if available { return name, nil }
	}
	return "", errors.New("cannot allocate username")
}

func externalRealName(name string) string {
	runes := []rune(strings.TrimSpace(name))
	if len(runes) > 100 { runes = runes[:100] }
	return string(runes)
}

func rememberLegacyLogin(user *model.User, updates map[string]interface{}) {
	if user.LegacyLoginName == "" && strings.TrimSpace(user.Username) != "" {
		user.LegacyLoginName = user.Username
		updates["legacy_login_name"] = user.Username
	}
}

func syncExternalProfile(tx *gorm.DB, user *model.User, username, nickname string) error {
	updates := map[string]interface{}{}
	if model.UsableProfileUsername(username) && !strings.EqualFold(username, user.Username) {
		available, err := profileUsernameAvailable(tx, username, user.Id)
		if err != nil { return err }
		if available {
			rememberLegacyLogin(user, updates)
			updates["username"] = username
			user.Username = username
		}
	}
	if strings.TrimSpace(user.Username) == "" {
		name, err := temporaryProfileUsername(tx)
		if err != nil { return err }
		updates["username"] = name
		user.Username = name
	}
	if name := externalRealName(nickname); name != "" && name != user.Nickname {
		updates["nickname"] = name
		user.Nickname = name
	}
	if len(updates) == 0 { return nil }
	return tx.Model(&model.User{}).Where("id = ?", user.Id).Updates(updates).Error
}

func ensureAccountUsername(user *model.User) error {
	if strings.TrimSpace(user.Username) != "" { return nil }
	return DB.Transaction(func(tx *gorm.DB) error {
		var current model.User
		if err := tx.Clauses(clause.Locking{Strength:"UPDATE"}).First(&current, user.Id).Error; err != nil { return err }
		if !sameAccountCredentials(user, &current) || current.Status != model.COMMON_STATUS_ENABLE {
			return errors.New("account credentials have changed")
		}
		if err := syncExternalProfile(tx, &current, "", ""); err != nil { return err }
		*user = current
		return nil
	})
}

func (us *UserService) UpdateOwnProfile(userID uint, username, nickname string) (*model.User, error) {
	username = strings.TrimSpace(username)
	nickname = strings.TrimSpace(nickname)
	if userID == 0 || username == "" || len([]rune(nickname)) > 100 {
		return nil, errors.New("请输入用户名，真实姓名最多 100 个字符")
	}
	current := us.InfoById(userID)
	if current.Id == 0 { return nil, gorm.ErrRecordNotFound }
	if username != current.Username {
		username = strings.ToLower(username)
		if !model.UsableProfileUsername(username) {
			return nil, errors.New("用户名必须包含 2 至 64 个字符，不能使用邮箱或空白字符")
		}
		if Config != nil && Config.Ldap.Enable && AllService.LdapService.IsUsernameExists(username) {
			return nil, errors.New("该用户名已被使用")
		}
	}
	var user model.User
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength:"UPDATE"}).First(&user, userID).Error; err != nil { return err }
		if !us.CheckUserEnable(&user) { return errors.New("账户已停用") }
		if user.NeedsProfileCompletion() && !model.UsableProfileUsername(username) {
			return errors.New("请设置有效的用户名")
		}
		updates := map[string]interface{}{"username":username, "nickname":nickname}
		if username != user.Username {
			if !user.NeedsProfileCompletion() { return errors.New("当前用户名已设置") }
			available, err := profileUsernameAvailable(tx, username, user.Id)
			if err != nil { return err }
			if !available { return errors.New("该用户名已被使用") }
			rememberLegacyLogin(&user, updates)
		}
		if err := tx.Model(&user).Updates(updates).Error; err != nil { return err }
		user.Username, user.Nickname = username, nickname
		return nil
	})
	if err != nil { return nil, err }
	return &user, nil
}
