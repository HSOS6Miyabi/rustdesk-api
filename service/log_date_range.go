package service

import (
	"github.com/lejianwen/rustdesk-api/v2/internal/logrange"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func ApplyLogDateRange(tx *gorm.DB, r logrange.Range) *gorm.DB {
	return applyLogDateColumn(tx, r, "created_at")
}

func applyLogDateColumn(tx *gorm.DB, r logrange.Range, name string) *gorm.DB {
	column := clause.Column{Table: clause.CurrentTable, Name: name}
	if r.FromSet {
		tx = tx.Where(clause.Gte{Column: column, Value: r.From})
	}
	if r.ToSet {
		tx = tx.Where(clause.Lt{Column: column, Value: r.To})
	}
	return tx
}
