package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const apiTokenPrefix = "rdapi_"
var apiTokenPermissions = map[string]bool{
	"devices.assign": true,
	"devices.deploy": true,
	"devices.read": true,
	"devices.manage": true,
	"deployments.read": true,
	"deployments.manage": true,
	"relays.read": true,
	"relays.manage": true,
	"sessions.read": true,
	"sessions.disconnect": true,
	"control_roles.read": true,
	"control_roles.manage": true,
	"access_rules.read": true,
	"access_rules.manage": true,
	"policies.read": true,
	"policies.manage": true,
	"audits.read": true,
    "events.read": true,
}

func normalizeAPITokenPermissions(requested []string) (string,error) {
	if len(requested)==0{return "",errors.New("at least one permission is required")}
	unique:=make(map[string]bool)
	for _,raw:=range requested {
		value:=strings.TrimSpace(raw)
		if !apiTokenPermissions[value] {
			return "",errors.New("unknown API token permission: "+value)
		}
		unique[value]=true
	}
	out:=make([]string,0,len(unique))
	for value:=range unique{out=append(out,value)}
	sort.Strings(out)
	return strings.Join(out,","),nil
}

func apiTokenHash(value string) string {
	digest:=sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

var ErrAPITokenManagementForbidden = errors.New("API token management is not permitted for this account or permission")

// lockTokenAccounts serializes issuance with owner privilege changes and deletion.
func lockTokenAccounts(tx *gorm.DB, actorID, ownerID uint) (owner *model.User, administrator bool, err error) {
	ids := []uint{ownerID}
	if actorID != 0 && actorID != ownerID {
		ids = append(ids, actorID)
	}
	var accounts []model.User
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "status", "is_admin").
		Where("id IN ?", ids).Order("id ASC").Find(&accounts).Error; err != nil {
		return nil, false, err
	}
	var actor *model.User
	for i := range accounts {
		if accounts[i].Id == ownerID { owner = &accounts[i] }
		if accounts[i].Id == actorID { actor = &accounts[i] }
	}
	if owner == nil { return nil, false, gorm.ErrRecordNotFound }
	if actorID == 0 { return owner, true, nil }
	if actor == nil || actor.Status != model.COMMON_STATUS_ENABLE {
		return nil, false, ErrAPITokenManagementForbidden
	}
	administrator = (&UserService{}).IsAdmin(actor)
	if !administrator && (&UserService{}).IsAdmin(owner) {
		return nil, false, ErrAPITokenManagementForbidden
	}
	return owner, administrator, nil
}

// IssueAPIToken returns a plaintext secret exactly once; only its hash is saved.
func IssueAPIToken(userID uint, name string, scopes []string, days int) (*model.APIToken, string, error) {
	return issueAPIToken(0, userID, name, scopes, days)
}

// IssueManagedAPIToken enforces account and permission restrictions on delegated issuers.
func IssueManagedAPIToken(actorID, userID uint, name string, scopes []string, days int) (*model.APIToken, string, error) {
	if actorID == 0 { return nil, "", ErrAPITokenManagementForbidden }
	return issueAPIToken(actorID, userID, name, scopes, days)
}

func issueAPIToken(actorID, userID uint, name string, scopes []string, days int) (*model.APIToken, string, error) {
	name = strings.TrimSpace(name)
	if userID == 0 || len([]rune(name)) < 2 || len([]rune(name)) > 100 || days < 0 || days > 3650 {
		return nil, "", errors.New("invalid API token settings")
	}
	permissions, err := normalizeAPITokenPermissions(scopes)
	if err != nil { return nil, "", err }
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil { return nil, "", err }
	raw := apiTokenPrefix + base64.RawURLEncoding.EncodeToString(key)
	item := &model.APIToken{
		UserId: userID, Name: name, Prefix: raw[:14], TokenHash: apiTokenHash(raw),
		Permissions: permissions,
	}
	err = DB.Transaction(func(tx *gorm.DB) error {
		owner, administrator, err := lockTokenAccounts(tx, actorID, userID)
		if err != nil { return err }
		if owner.Status != model.COMMON_STATUS_ENABLE {
			return errors.New("active token owner was not found")
		}
		if !administrator {
			for _, scope := range strings.Split(permissions, ",") {
				switch scope {
				case "devices.assign", "devices.deploy", "events.read":
				default:
					return ErrAPITokenManagementForbidden
				}
			}
		}
		now := time.Now()
		var count int64
		if err := tx.Model(&model.APIToken{}).
			Where("user_id = ? AND revoked_at = 0 AND (expires_at = 0 OR expires_at > ?)", userID, now.Unix()).
			Count(&count).Error; err != nil { return err }
		if count >= 100 { return errors.New("this user has too many active API tokens") }
		if days > 0 { item.ExpiresAt = now.AddDate(0, 0, days).Unix() }
		return tx.Create(item).Error
	})
	if err != nil { return nil, "", err }
	return item, raw, nil
}

func AuthenticateAPIToken(raw, permission string) (*model.User, error) {
	if len(raw) != len(apiTokenPrefix)+43 || !strings.HasPrefix(raw, apiTokenPrefix) || !apiTokenPermissions[permission] {
		return nil, errors.New("invalid API token")
	}
	now := time.Now().Unix()
	// Read the token and its owner's current privileges in one database snapshot.
	// Separate reads can combine a revoked token with a newly promoted account.
	var record struct {
		model.User `gorm:"embedded"`
		TokenID uint `gorm:"column:api_token_id"`
		Permissions string `gorm:"column:api_token_permissions"`
		LastUsedAt int64 `gorm:"column:api_token_last_used_at"`
	}
	err := DB.Table("api_tokens AS tokens").
		Select("users.*, tokens.id AS api_token_id, tokens.permissions AS api_token_permissions, tokens.last_used_at AS api_token_last_used_at").
		Joins("JOIN users ON users.id = tokens.user_id").
		Where("tokens.token_hash = ? AND tokens.revoked_at = 0 AND (tokens.expires_at = 0 OR tokens.expires_at > ?) AND users.status = ?",
			apiTokenHash(raw), now, model.COMMON_STATUS_ENABLE).Take(&record).Error
	if err != nil || record.Id == 0 || record.TokenID == 0 {
		return nil, errors.New("API token or its account is unavailable")
	}
	allowed := false
	for _, scope := range strings.Split(record.Permissions, ",") {
		if scope == permission { allowed = true; break }
	}
	if !allowed { return nil, errors.New("API token does not have the required permission") }
	if now-record.LastUsedAt >= 60 {
		_ = DB.Model(&model.APIToken{}).
			Where("id = ? AND revoked_at = 0 AND last_used_at <= ?", record.TokenID, now-60).
			UpdateColumn("last_used_at", now).Error
	}
	return &record.User, nil
}

func revokeAPIToken(tx *gorm.DB, id uint) error {
	if id == 0 { return errors.New("token ID is required") }
	result := tx.Model(&model.APIToken{}).Where("id = ? AND revoked_at = 0", id).
		Update("revoked_at", time.Now().Unix())
	if result.Error != nil { return result.Error }
	if result.RowsAffected != 1 { return gorm.ErrRecordNotFound }
	return nil
}

func RevokeAPIToken(id uint) error {
	return revokeAPIToken(DB, id)
}

func RevokeManagedAPIToken(actorID, id uint) error {
	if actorID == 0 { return ErrAPITokenManagementForbidden }
	if id == 0 { return errors.New("token ID is required") }
	return DB.Transaction(func(tx *gorm.DB) error {
		var item model.APIToken
		if err := tx.Select("id", "user_id").Where("id = ?", id).Take(&item).Error; err != nil {
			return err
		}
		if _, _, err := lockTokenAccounts(tx, actorID, item.UserId); err != nil { return err }
		return revokeAPIToken(tx, id)
	})
}

// ListPushStreamTokens exposes only dedicated subscription keys owned by the user.
func ListPushStreamTokens(userID uint) ([]model.APIToken, error) {
    if userID == 0 { return nil, errors.New("user required") }
    keys := make([]model.APIToken, 0)
    err := DB.Where("user_id = ? AND permissions = ?", userID, "events.read").
        Clauses(clause.OrderBy{Expression: clause.Expr{
            SQL: "CASE WHEN revoked_at = 0 AND (expires_at = 0 OR expires_at > ?) THEN 0 ELSE 1 END, id DESC",
            Vars: []interface{}{time.Now().Unix()},
        }}).Limit(100).Find(&keys).Error
    return keys, err
}

// RevokePushStreamToken cannot modify another user's or a management key.
func RevokePushStreamToken(userID, id uint) error {
    if userID == 0 || id == 0 { return errors.New("invalid API key") }
    result := DB.Model(&model.APIToken{}).
        Where("id = ? AND user_id = ? AND permissions = ? AND revoked_at = 0", id, userID, "events.read").
        Update("revoked_at", time.Now().Unix())
    if result.Error != nil { return result.Error }
    if result.RowsAffected != 1 { return gorm.ErrRecordNotFound }
    return nil
}
