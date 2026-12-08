package custom_types

import (
	"encoding/json"
	"testing"
	"time"
)

func TestAutoTimeJSONRoundTrip(t *testing.T) {
	want := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.Local)
	b, err := json.Marshal(AutoTime(want))
	if err != nil { t.Fatal(err) }
	var got AutoTime
	if err := json.Unmarshal(b, &got); err != nil { t.Fatal(err) }
	if !time.Time(got).Equal(want) { t.Fatalf("unexpected time: %v", time.Time(got)) }
	if err := json.Unmarshal([]byte(`"2026-01-02T03:04:05Z"`), &got); err != nil { t.Fatal(err) }
	if time.Time(got).Location() != time.UTC { t.Fatal("RFC3339 timezone was lost") }
	if err := json.Unmarshal([]byte(`"not a timestamp"`), &got); err == nil { t.Fatal("invalid time accepted") }
	if err := json.Unmarshal([]byte("null"), &got); err != nil { t.Fatal(err) }
	if value, err := got.Value(); err != nil || value != nil { t.Fatalf("zero timestamp: %v %v", value, err) }
}

func TestAutoJSONNullableDatabaseValue(t *testing.T) {
	var value AutoJson
	if err := value.Scan([]byte(`{"id":1}`)); err != nil { t.Fatal(err) }
	if err := value.Scan(nil); err != nil { t.Fatal(err) }
	if value.String() != "[]" { t.Fatalf("NULL did not reset JSON: %s", value.String()) }
}
