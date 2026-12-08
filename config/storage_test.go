package config

import "testing"

func TestStorageSettingsRegistration(t *testing.T) {
	for _, key := range []string{"storage.type", "storage.local-dir", "storage.max-bytes", "storage.timeout-seconds", "storage.s3-endpoint", "storage.s3-region", "storage.s3-bucket", "storage.s3-prefix", "storage.s3-access-key-id", "storage.s3-secret-access-key", "storage.s3-session-token"} {
		info, ok := SettingInfo(key)
		if !ok || !info.Bootstrap || !info.RequiresRestart || info.Category != "文件存储" { t.Fatalf("invalid storage setting %s: %+v", key, info) }
	}
	for _, key := range []string{"storage.s3-access-key-id", "storage.s3-secret-access-key", "storage.s3-session-token"} {
		info, _ := SettingInfo(key)
		if !info.Sensitive { t.Fatalf("storage credential %s is not marked sensitive", key) }
	}
	var cfg Config
	for key, value := range map[string]string{"storage.type":"s3", "storage.max-bytes":"1048576", "storage.timeout-seconds":"25", "storage.s3-prefix":"app/files"} {
		if err := ApplySettingValue(&cfg, key, value); err != nil { t.Fatal(err) }
	}
	if cfg.Storage.Type != "s3" || cfg.Storage.MaxBytes != 1048576 || cfg.Storage.TimeoutSeconds != 25 || cfg.Storage.S3Prefix != "app/files" { t.Fatal("storage configuration not applied") }
	for key, value := range map[string]string{"storage.type":"unknown", "storage.max-bytes":"0", "storage.timeout-seconds":"601"} {
		if err := ValidateSettingValue(key, value); err == nil { t.Fatalf("invalid value accepted for %s", key) }
	}
}
