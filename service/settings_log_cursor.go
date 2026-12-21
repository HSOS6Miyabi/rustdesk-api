package service

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"github.com/lejianwen/rustdesk-api/v2/internal/logrange"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SettingsLogCursorPage returns the exact filtered total and bounded records
// from one read-only snapshot. The cursor is a string so large IDs remain exact
// in the browser. Changes between requests can still affect visible totals.
type SettingsLogCursorPage[T any] struct {
	List         []T    `json:"list"`
	Total        int64  `json:"total"`
	HasMore      bool   `json:"has_more"`
	NextBeforeID string `json:"next_before_id"`
}

func readSettingsLogCursorPage[T any](ctx context.Context, page logrange.CursorPage, query func(*gorm.DB) *gorm.DB, fields string, id func(T) uint) (SettingsLogCursorPage[T], error) {
	result := SettingsLogCursorPage[T]{List: []T{}}
	if !page.Valid() {
		return result, errors.New("无效的日志分页参数")
	}
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// The count excludes the before-ID continuation predicate: it is the
		// whole filtered date/category set, not just this cursor's suffix.
		if err := query(tx).Count(&result.Total).Error; err != nil {
			return err
		}
		q := query(tx)
		if page.BeforeID != 0 {
			q = q.Where(clause.Lt{Column: clause.Column{Table: clause.CurrentTable, Name: "id"}, Value: int64(page.BeforeID)})
		}
		if fields != "" {
			q = q.Select(fields)
		}
		if err := q.Order("id DESC").Limit(page.Size + 1).Find(&result.List).Error; err != nil {
			return err
		}
		if len(result.List) > page.Size {
			result.HasMore = true
			result.List = result.List[:page.Size]
			result.NextBeforeID = strconv.FormatUint(uint64(id(result.List[len(result.List)-1])), 10)
		}
		return nil
	}, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return SettingsLogCursorPage[T]{List: []T{}}, err
	}
	return result, nil
}

func ListSettingHistoryCursor(ctx context.Context, page logrange.CursorPage, bounds logrange.Range) (SettingsLogCursorPage[model.SystemSettingHistory], error) {
	return readSettingsLogCursorPage(ctx, page, func(tx *gorm.DB) *gorm.DB {
		return applyLogDateColumn(tx.Model(&model.SystemSettingHistory{}), bounds, "changed_at")
	}, "", func(row model.SystemSettingHistory) uint { return row.ID })
}

func FailedOutboxEntriesCursor(ctx context.Context, category string, page logrange.CursorPage, bounds logrange.Range) (interface{}, error) {
	// Preserve exactly the legacy public projection; never select payloads or leases.
	const columns = "id, status, attempts, last_error, created_at"
	switch category {
	case "push":
		return readSettingsLogCursorPage(ctx, page, func(tx *gorm.DB) *gorm.DB {
			return ApplyLogDateRange(tx.Model(&model.PushEventOutbox{}), bounds).Where("status = ?", "failed")
		}, columns, func(row model.PushEventOutbox) uint { return row.Id })
	case "notification":
		return readSettingsLogCursorPage(ctx, page, func(tx *gorm.DB) *gorm.DB {
			return ApplyLogDateRange(tx.Model(&model.NotificationEventOutbox{}), bounds).Where("status = ?", "failed")
		}, columns, func(row model.NotificationEventOutbox) uint { return row.Id })
	default:
		return nil, gorm.ErrInvalidData
	}
}
