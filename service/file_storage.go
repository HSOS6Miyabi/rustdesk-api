package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/lib/storage"
)

// FileStorage is initialized once from the effective startup configuration.
// Business services store private content here and implement their own access rules.
var FileStorage *storage.Store

func ConfigureFileStorage(opts storage.Options) error {
	store, err := storage.New(opts)
	if err != nil { return fmt.Errorf("initialize file storage: %w", err) }
	if FileStorage != nil { FileStorage.Close() }
	FileStorage = store
	return nil
}

func validateChangedStorageSettings(changes []SettingsChange, overrides config.BootstrapSettings) error {
	changed := false
	for _, change := range changes {
		if strings.HasPrefix(change.Key, "storage.") { changed = true; break }
	}
	if !changed { return nil }
	effective := config.BaseConfigSnapshot()
	for key, value := range overrides.Overrides {
		if value.Enabled {
			if err := config.ApplySettingValue(&effective, key, value.Value); err != nil { return err }
		}
	}
	if effective.Storage == global.Config.Storage { return nil }
	store, err := storage.New(effective.Storage)
	if err != nil { return fmt.Errorf("文件存储配置无效：%w", err) }
	defer store.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := store.Verify(ctx); err != nil { return fmt.Errorf("文件存储读写检查失败：%w", err) }
	return nil
}
