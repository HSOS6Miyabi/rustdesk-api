package model

import "time"

type ShareRecord struct {
	IdModel
	UserId       uint   `json:"user_id" gorm:"default:0;not null;index"`
	PeerId       string `json:"peer_id" gorm:"default:'';not null;index"`
	ShareToken   string `json:"share_token" gorm:"default:'';not null;index"`
	PasswordType string `json:"password_type" gorm:"default:'';not null;"`
	Password     string `json:"password" gorm:"default:'';not null;"`
	Expire       int64  `json:"expire" gorm:"default:0;not null;"`
	TimeModel
}

// Expired compares elapsed seconds without converting the configured lifetime
// to time.Duration, whose nanosecond representation has a much smaller range.
func (sr *ShareRecord) Expired(now time.Time) bool {
	if sr.Expire < 0 { return true }
	if sr.Expire == 0 { return false }
	created := time.Time(sr.CreatedAt)
	if created.IsZero() { return true }
	if now.Before(created) { return false }
	elapsed := uint64(now.Unix()) - uint64(created.Unix())
	return elapsed > uint64(sr.Expire) ||
		(elapsed == uint64(sr.Expire) && now.Nanosecond() >= created.Nanosecond())
}

// ShareRecordList 分享记录列表
type ShareRecordList struct {
	ShareRecords []*ShareRecord `json:"list"`
	Pagination
}
