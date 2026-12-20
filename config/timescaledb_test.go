package config

import (
	"errors"
	"net/url"
	"testing"
)

func TestTimescaleDSNRejectsUnsupportedRuntimeDialects(t *testing.T) {
	for _, dialect := range []string{"", TypeSqlite, TypeMysql, "anything-else"} {
		c := Config{Gorm: Gorm{Type: dialect}}
		if dsn, err := c.TimescaleDSN(); dsn != "" || !errors.Is(err, ErrTimescaleRequired) {
			t.Fatalf("dialect %q was not rejected", dialect)
		}
		if err := ValidateSettingValue("gorm.type", dialect); !errors.Is(err, ErrTimescaleRequired) {
			t.Fatalf("settings accepted dialect %q", dialect)
		}
	}
}

func TestTimescaleDSNPreservesEscapingIPv6AndTLS(t *testing.T) {
	cfg := Config{
		Gorm: Gorm{Type: TypePostgresql},
		Postgresql: Postgresql{
			Host: "[::1]", Port: "5432", User: "fixture@name", Password: "&'?# /秘密",
			Dbname: "fixture/name?#", Sslmode: "verify-full", TimeZone: "Asia/Shanghai",
		},
	}
	raw, err := cfg.TimescaleDSN()
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	pw, ok := u.User.Password()
	if u.Hostname() != "::1" || u.Path != "/"+cfg.Postgresql.Dbname ||
		u.User.Username() != cfg.Postgresql.User || !ok || pw != cfg.Postgresql.Password ||
		u.Query().Get("sslmode") != "verify-full" || u.Query().Get("TimeZone") != "Asia/Shanghai" {
		t.Fatal("connection settings were changed")
	}
}
