package logrange

import "testing"

func TestRangeCalendarBoundariesAndBadInputs(t *testing.T) {
	for _, c := range []struct {
		start, end, from, to string
		invalid              bool
	}{
		{"2024-02-29", "2024-02-29", "2024-02-29", "2024-03-01", false},
		{"2024-03-10", "2024-03-10", "2024-03-10", "2024-03-11", false},
		{"", "2026-12-31", "", "2027-01-01", false},
		{" 2026-12-01 ", "", "2026-12-01", "", false},
		{"", "", "", "", false},
		{"2026-12-02", "2026-12-01", "", "", true},
		{"2026-2-03", "", "", "", true},
		{"2026-02-03T00:00:00Z", "", "", "", true},
		{"2025-02-29", "", "", "", true},
		{"0000-01-01", "", "", "", true},
		{"0001-01-01", "0001-01-01", "0001-01-01", "0001-01-02", false},
	} {
		r, err := Parse(c.start, c.end)
		if (err != nil) != c.invalid {
			t.Fatalf("range %q–%q: %v", c.start, c.end, err)
		}
		if c.invalid {
			continue
		}
		from, to := "", ""
		if r.FromSet {
			from = r.From.Format(layout)
		}
		if r.ToSet {
			to = r.To.Format(layout)
		}
		if from != c.from || to != c.to {
			t.Fatalf("range %q–%q got %q–%q", c.start, c.end, from, to)
		}
	}
}
