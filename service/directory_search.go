package service

import (
	"strconv"
	"strings"

	"gorm.io/gorm"
)

// directoryKeyword adds one parenthesized condition to the caller's authorized query.
func directoryKeyword(tx *gorm.DB, value, numericColumn string, textColumns ...string) *gorm.DB {
	keyword := strings.ToLower(strings.TrimSpace(value))
	if keyword == "" {
		return tx
	}
	var conditions []string
	var args []interface{}
	if id, err := strconv.ParseUint(keyword, 10, 63); err == nil {
		conditions = append(conditions, numericColumn+" = ?")
		args = append(args, id)
	}
	pattern := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(keyword) + "%"
	for _, column := range textColumns {
		conditions = append(conditions, "LOWER("+column+") LIKE ? ESCAPE '!'")
		args = append(args, pattern)
	}
	return tx.Where("("+strings.Join(conditions, " OR ")+")", args...)
}

func DirectoryGroupKeyword(tx *gorm.DB, value string) *gorm.DB {
	return directoryKeyword(tx, value, "id", "name")
}

func DirectoryUserKeyword(tx *gorm.DB, value string) *gorm.DB {
	return directoryKeyword(tx, value, "id", "username", "nickname", "email")
}

func DirectoryAddressBookKeyword(tx *gorm.DB, value string) *gorm.DB {
	return directoryKeyword(tx, value, "row_id", "id", "alias", "hostname", "username", "platform", "note")
}

func DirectoryAddressBookCollectionKeyword(tx *gorm.DB, value string) *gorm.DB {
	return directoryKeyword(tx, value, "id", "name")
}

func DirectoryPeerKeyword(tx *gorm.DB, value string) *gorm.DB {
	return directoryPeerKeyword(tx, value, "")
}

func directoryPeerKeyword(tx *gorm.DB, value, prefix string) *gorm.DB {
	return directoryKeyword(tx, value, prefix+"user_id", prefix+"id", prefix+"alias",
		prefix+"hostname", prefix+"username", prefix+"os", prefix+"last_online_ip", prefix+"note")
}

// DirectoryPeerTime filters older devices for positive intervals and recent devices for negative ones.
func DirectoryPeerTime(tx *gorm.DB, seconds int, now int64) *gorm.DB {
	if seconds > 0 {
		return tx.Where("last_online_time < ?", now-int64(seconds))
	}
	if seconds < 0 {
		return tx.Where("last_online_time > ?", now+int64(seconds))
	}
	return tx
}

// DirectoryPeerUUIDs matches the comma-separated UUIDs supplied by the directory endpoints.
func DirectoryPeerUUIDs(tx *gorm.DB, raw string) *gorm.DB {
	if raw == "" {
		return tx
	}
	var values []string
	for _, part := range strings.Split(raw, ",") {
		if value := strings.TrimSpace(part); value != "" {
			values = append(values, value)
		}
	}
	if len(values) == 0 {
		return tx.Where("1 = 0")
	}
	return tx.Where("uuid IN ?", values)
}
