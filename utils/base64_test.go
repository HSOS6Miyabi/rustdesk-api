package utils

import (
	"encoding/base64"
	"testing"
)

func TestNormalizeBase64(t *testing.T) {
	data := []byte{0xfb, 0xff, 0x01, 2, 3, 4, 5, 6}
	want := base64.StdEncoding.EncodeToString(data)
	for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		input := encoding.EncodeToString(data)
		if got, ok := NormalizeBase64(input, 8, 128); !ok || got != want {
			t.Errorf("NormalizeBase64(%q) = %q, %v; want %q, true", input, got, ok, want)
		}
	}
	for _, input := range []string{"", "invalid!", base64.StdEncoding.EncodeToString(make([]byte, 7)), base64.StdEncoding.EncodeToString(make([]byte, 129))} {
		if got, ok := NormalizeBase64(input, 8, 128); ok || got != "" {
			t.Errorf("unexpected valid Base64 %q: %q, %v", input, got, ok)
		}
	}
}
