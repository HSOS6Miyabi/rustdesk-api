package service

import (
	"errors"
	"strings"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

// LoginSessionView exposes session details without returning the credential.
type LoginSessionView struct {
	ID           uint        `json:"id"`
	UserID       uint        `json:"user_id"`
	Username     string      `json:"username"`
	DeviceID     string      `json:"device_id"`
	DeviceUUID   string      `json:"device_uuid"`
	LoginIP      string      `json:"login_ip"`
	Client       string      `json:"client"`
	Platform     string      `json:"platform"`
	CreatedAt    interface{} `json:"created_at"`
	ExpiredAt    int64       `json:"expired_at"`
	Active       bool        `json:"active"`
	Current      bool        `json:"current"`
	OwnerIsAdmin bool        `json:"owner_is_admin"`
}

func ListLoginSessions(userID uint, all bool, currentToken string, page, size uint, sortBy, sortDir string) ([]LoginSessionView, int64, error) {
	var total int64
	query := DB.Table("user_tokens AS tokens")
	if !all {
		query = query.Where("tokens.user_id = ?", userID)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Prefer the latest login linked to the token and account. Legacy sessions
	// without a linked record use the latest login from the same device.
	linked := DB.Model(&model.LoginLog{}).Select("MAX(id)").
		Where("user_token_id = tokens.id AND user_id = tokens.user_id")
	byUUID := DB.Model(&model.LoginLog{}).Select("MAX(id)").
		Where("user_id = tokens.user_id AND uuid = tokens.device_uuid")
	byDevice := DB.Model(&model.LoginLog{}).Select("MAX(id)").
		Where("user_id = tokens.user_id AND device_id = tokens.device_id")
	query = query.Joins("LEFT JOIN users AS accounts ON accounts.id = tokens.user_id").
		Joins("LEFT JOIN login_logs AS logs ON logs.id = COALESCE((?), CASE WHEN tokens.device_uuid <> '' THEN (?) WHEN tokens.device_id <> '' THEN (?) ELSE NULL END)", linked, byUUID, byDevice)
	now := time.Now().Unix()
	currentExpression := "CASE WHEN tokens.token <> '' AND tokens.token = ? THEN 1 ELSE 0 END"
	activeExpression := "CASE WHEN tokens.expired_at > ? THEN 1 ELSE 0 END"
	order := query.Order("tokens.id DESC")
	loginIP := "COALESCE(logs.ip, '')"
	if DB.Dialector.Name() == "postgres" { loginIP = "COALESCE(logs.ip_display_override, host(logs.ip), '')" }
	sortColumns := map[string]string{
		"id": "tokens.id", "user_id": "tokens.user_id", "username": "COALESCE(accounts.username, '')",
		"device_id": "tokens.device_id", "device_uuid": "tokens.device_uuid",
		"login_ip": loginIP, "client": "COALESCE(logs.client, '')", "platform": "COALESCE(logs.platform, '')",
		"created_at": "tokens.created_at", "expired_at": "tokens.expired_at",
	}
	switch sortBy = strings.TrimSpace(sortBy); sortBy {
	case "active":
		ApplyComputedSort(order, activeExpression, []interface{}{now}, sortDir, "tokens.id")
	case "current":
		ApplyComputedSort(order, currentExpression, []interface{}{currentToken}, sortDir, "tokens.id")
	default:
		if column, ok := sortColumns[sortBy]; ok {
			stable := "tokens.id"
			if sortBy == "id" { stable = "" }
			ApplyComputedSort(order, column, nil, sortDir, stable)
		}
	}

	var records []struct {
		model.UserToken `gorm:"embedded"`
		Username string
		LoginIP string `gorm:"column:login_ip"`
		Client string
		Platform string
		CurrentSession bool
		OwnerIsAdmin bool
	}
	projection := "tokens.id, tokens.user_id, tokens.device_id, tokens.device_uuid, tokens.created_at, tokens.expired_at, " +
		"COALESCE(accounts.username, '') AS username, " + loginIP + " AS login_ip, " +
		"COALESCE(logs.client, '') AS client, COALESCE(logs.platform, '') AS platform, " +
		"COALESCE(accounts.is_admin, FALSE) AS owner_is_admin, " + currentExpression + " AS current_session"
	if err := order.Select(projection, currentToken).Scopes(Paginate(page,size)).Find(&records).Error; err != nil {
		return nil, 0, err
	}
	rows := make([]LoginSessionView, 0, len(records))
	for _, record := range records {
		rows = append(rows, LoginSessionView{
			ID:record.Id, UserID:record.UserId, Username:record.Username,
			DeviceID:record.DeviceId, DeviceUUID:record.DeviceUuid, LoginIP:record.LoginIP,
			Client:record.Client, Platform:record.Platform, CreatedAt:record.CreatedAt,
			ExpiredAt:record.ExpiredAt, Active:record.ExpiredAt > now, Current:record.CurrentSession,
			OwnerIsAdmin:record.OwnerIsAdmin,
		})
	}
	return rows, total, nil
}

func RevokeLoginSession(userID, id uint, all bool) (bool, error) {
	query := DB.Where("id = ?", id)
	if !all { query = query.Where("user_id = ?", userID) }
	result := query.Delete(&model.UserToken{})
	if result.Error != nil { return false, result.Error }
	if result.RowsAffected != 1 { return false, gorm.ErrRecordNotFound }
	return true, nil
}

// RevokeManagedLoginSessions applies the same account permissions to individual
// and batch revocations, rolling back if any requested session is unavailable.
func RevokeManagedLoginSessions(ids []uint, allowSystemAdministrators bool) error {
	if len(ids) == 0 || len(ids) > 1000 {
		return errors.New("select between 1 and 1000 login sessions")
	}
	seen := make(map[uint]bool, len(ids))
	unique := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id == 0 { return errors.New("invalid login session ID") }
		if !seen[id] { unique = append(unique, id); seen[id] = true }
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		query := tx.Where("id IN ?", unique)
		if !allowSystemAdministrators {
			accounts := tx.Model(&model.User{}).Select("id").Where("is_admin = ?", false)
			query = query.Where("user_id IN (?)", accounts)
		}
		result := query.Delete(&model.UserToken{})
		if result.Error != nil { return result.Error }
		if result.RowsAffected != int64(len(unique)) { return gorm.ErrRecordNotFound }
		return nil
	})
}
