package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/lib/orm"
)

func databaseTargetChanged(current, proposed config.Config) bool {
	return current.Gorm.Type != proposed.Gorm.Type || current.Postgresql != proposed.Postgresql
}

func validateChangedDatabaseSettings(changes []SettingsChange, store config.BootstrapSettings) error {
	validate := false
	for _, entry := range changes {
		// Removing an override can change the actual target too.
		if entry.Key == "gorm.type" || strings.HasPrefix(entry.Key, "postgresql.") {
			validate = true
			break
		}
	}
	if !validate {
		return nil
	}
	effective := config.BaseConfigSnapshot()
	for key, entry := range store.Overrides {
		if entry.Enabled && !strings.HasPrefix(key, "mysql.") {
			if err := config.ApplySettingValue(&effective, key, entry.Value); err != nil {
				return err
			}
		}
	}
	if !databaseTargetChanged(global.Config, effective) {
		return nil
	}
	return verifyDatabaseTarget(effective)
}

func verifyDatabaseTarget(target config.Config) error {
	dsn, err := target.TimescaleDSN()
	if err != nil {
		return err
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return errors.New("无法验证目标数据库的连接参数")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), orm.TimescaleStartupTimeout)
	defer cancel()
	if err := orm.VerifyTimescaleDB(ctx, db); err != nil {
		return err
	}
	var version sql.NullInt64
	if err := db.QueryRowContext(ctx, "SELECT MAX(version) FROM versions").Scan(&version); err != nil {
		return errors.New("目标数据库缺少已有的 RustDesk API 数据，请先完成数据库迁移")
	}
	if !version.Valid || version.Int64 <= 0 {
		return fmt.Errorf("目标数据库没有有效的迁移版本，无法切换")
	}
	var usersExist bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM users)").Scan(&usersExist); err != nil || !usersExist {
		return errors.New("目标数据库缺少原有用户记录，请先完成数据库迁移")
	}
	return nil
}
