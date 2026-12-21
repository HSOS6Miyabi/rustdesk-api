package logrange

import (
	"net/url"
	"testing"
)

func TestSettingsLogCursorQueryBounds(t *testing.T) {
	legacy, enabled, err := ParseCursorPage(url.Values{"limit": {"15"}})
	if enabled || err != nil || legacy.Size != 0 {
		t.Fatalf("legacy limit changed: %+v %v %v", legacy, enabled, err)
	}
	for _, input := range []struct {
		q      url.Values
		size   int
		before uint64
	}{
		{url.Values{"page_size": {"15"}}, 15, 0},
		{url.Values{"page_size": {"30"}, "before_id": {"9007199254740993"}}, 30, 9007199254740993},
		{url.Values{"page_size": {"100"}, "before_id": {"9223372036854775807"}}, 100, 9223372036854775807},
	} {
		p, paged, err := ParseCursorPage(input.q)
		if err != nil || !paged || p.Size != input.size || p.BeforeID != input.before || !p.Valid() {
			t.Fatalf("valid query %v: %+v %v %v", input.q, p, paged, err)
		}
	}
	for _, q := range []url.Values{
		{"before_id": {"1"}}, {"page_size": {"0"}}, {"page_size": {"101"}}, {"page_size": {"-1"}}, {"page_size": {"01"}}, {"page_size": {"15", "30"}},
		{"page_size": {"15"}, "before_id": {""}}, {"page_size": {"15"}, "before_id": {"0"}}, {"page_size": {"15"}, "before_id": {"+1"}},
		{"page_size": {"15"}, "before_id": {"9223372036854775808"}}, {"page_size": {"15"}, "before_id": {"1", "2"}},
	} {
		_, paged, err := ParseCursorPage(q)
		if !paged || err == nil {
			t.Fatalf("invalid cursor accepted: %v", q)
		}
	}
}
