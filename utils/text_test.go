package utils

import "testing"

func TestBoundedUTF8Text(t *testing.T) {
	for _, tc := range []struct {
		input string
		limit int
		want string
	}{
		{"普通文字", 12, "普通文字"},
		{"a中文", 5, "a中"},
		{"😀a", 3, ""},
		{"😀a", 4, "😀"},
		{"a\x00b", 3, "ab"},
		{"a\xffb", 4, "a\uFFFD"},
		{"abc", 0, ""},
		{"abc", -1, ""},
	} {
		if got := BoundedUTF8Text(tc.input, tc.limit); got != tc.want {
			t.Errorf("BoundedUTF8Text(%q, %d) = %q, want %q", tc.input, tc.limit, got, tc.want)
		}
	}
}
