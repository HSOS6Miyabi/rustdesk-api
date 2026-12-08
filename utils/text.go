package utils

import (
	"strings"
	"unicode/utf8"
)

// BoundedUTF8Text prepares text for database columns with a byte limit.
// PostgreSQL rejects embedded NUL and invalid UTF-8.
func BoundedUTF8Text(value string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	value = strings.ReplaceAll(strings.ToValidUTF8(value, "\uFFFD"), "\x00", "")
	if len(value) <= maxBytes {
		return value
	}
	end := maxBytes
	for end > 0 && !utf8.RuneStart(value[end]) {
		end--
	}
	return value[:end]
}
