package config

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Keep the existing driver name and setting keys: it is the PostgreSQL wire
// protocol, but the target database must have TimescaleDB enabled.
var ErrTimescaleRequired = errors.New("RustDesk API requires TimescaleDB; set gorm.type to postgresql and migrate existing SQLite/MySQL data before starting")

func (c Config) TimescaleDSN() (string, error) {
	if c.Gorm.Type != TypePostgresql {
		return "", ErrTimescaleRequired
	}
	pg := c.Postgresql
	host, port := strings.TrimSpace(pg.Host), strings.TrimSpace(pg.Port)
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return "", errors.New("TimescaleDB 端口需要填写 1 至 65535 之间的整数")
	}
	if host == "" || strings.TrimSpace(pg.User) == "" || strings.TrimSpace(pg.Dbname) == "" {
		return "", errors.New("请填写 TimescaleDB 地址、数据库账号和数据库名称")
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	dsn := url.URL{
		Scheme:  "postgres",
		Host:    net.JoinHostPort(host, port),
		Path:    "/" + pg.Dbname,
		RawPath: "/" + url.PathEscape(pg.Dbname),
		User:    url.UserPassword(pg.User, pg.Password),
	}
	query := dsn.Query()
	if strings.HasPrefix(host, "/") {
		// pgx accepts Unix socket directories as query parameters, not URL
		// hostnames. A comma would turn one local path into multiple hosts.
		if strings.ContainsAny(host, ",\x00") {
			return "", errors.New("TimescaleDB Unix socket 路径不合法")
		}
		dsn.Host = ""
		query.Set("host", host)
		query.Set("port", port)
	}
	if pg.Sslmode != "" {
		query.Set("sslmode", pg.Sslmode)
	}
	if pg.TimeZone != "" {
		query.Set("TimeZone", pg.TimeZone)
	}
	dsn.RawQuery = query.Encode()
	return dsn.String(), nil
}
