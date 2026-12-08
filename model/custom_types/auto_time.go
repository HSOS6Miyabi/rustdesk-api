package custom_types

import (
	"database/sql/driver"
	"encoding/json"
	"time"
)

// AutoTime 自定义时间格式
type AutoTime time.Time

func (mt AutoTime) Value() (driver.Value, error) {
	t := time.Time(mt)
	if t.IsZero() {
		return nil, nil
	}
	return t, nil
}

func (mt AutoTime) MarshalJSON() ([]byte, error) {
	b := time.Time(mt).AppendFormat([]byte{}, "\"2006-01-02 15:04:05\"")
	return b, nil
}

// UnmarshalJSON accepts the API's wall-clock time format and standard RFC3339 timestamps.
func (mt *AutoTime) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*mt = AutoTime(time.Time{})
		return nil
	}
	var value string
	if err := json.Unmarshal(b, &value); err != nil { return err }
	t, err := time.ParseInLocation("2006-01-02 15:04:05", value, time.Local)
	if err != nil { t, err = time.Parse(time.RFC3339Nano, value) }
	if err != nil { return err }
	*mt = AutoTime(t)
	return nil
}
