package model

import (
	"crypto/sha256"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
)

var errClientBuildDigest = errors.New("invalid client package checksum")

// ClientBuildDigest is a nullable binary SHA-256 storage value. The admin
// API still exposes its hexadecimal string, or an empty string if unset.
type ClientBuildDigest []byte

func ParseClientBuildDigest(value string) (ClientBuildDigest, error) {
	if len(value) != 2*sha256.Size {
		return nil, errClientBuildDigest
	}
	raw, err := hex.DecodeString(value)
	if err != nil {
		return nil, errClientBuildDigest
	}
	return ClientBuildDigest(raw), nil
}

func (ClientBuildDigest) GormDataType() string { return "bytes" }

func (d ClientBuildDigest) Value() (driver.Value, error) {
	if len(d) == 0 {
		return nil, nil
	}
	if len(d) != sha256.Size {
		return nil, errClientBuildDigest
	}
	return []byte(d), nil
}

func (d *ClientBuildDigest) Scan(value any) error {
	*d = nil
	if value == nil {
		return nil
	}
	raw, ok := value.([]byte)
	if !ok || len(raw) != sha256.Size {
		return errClientBuildDigest
	}
	*d = append(ClientBuildDigest(nil), raw...)
	return nil
}

func (d ClientBuildDigest) MarshalJSON() ([]byte, error) {
	if len(d) != 0 && len(d) != sha256.Size {
		return nil, errClientBuildDigest
	}
	return json.Marshal(hex.EncodeToString(d))
}
