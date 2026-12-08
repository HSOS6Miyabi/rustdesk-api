package model

import (
	"math"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model/custom_types"
)

func TestShareRecordExpiry(t *testing.T) {
	created := time.Unix(1700000000, 500000000).UTC()
	cases := []struct {
		name string
		expire int64
		now time.Time
		want bool
	}{
		{"unlimited", 0, created.Add(time.Hour), false},
		{"negative", -1, created, true},
		{"before creation", 1, created.Add(-time.Second), false},
		{"before deadline", 1, created.Add(time.Second-time.Nanosecond), false},
		{"at deadline", 1, created.Add(time.Second), true},
		{"after deadline", 1, created.Add(time.Second+time.Nanosecond), true},
		{"long lifetime", math.MaxInt64, created.Add(time.Hour), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := ShareRecord{Expire: tc.expire, TimeModel: TimeModel{CreatedAt: custom_types.AutoTime(created)}}
			if got := record.Expired(tc.now); got != tc.want {
				t.Fatalf("Expired() = %v, want %v", got, tc.want)
			}
		})
	}
	if !(&ShareRecord{Expire: 1}).Expired(created) { t.Fatal("accepted missing creation time") }
}
