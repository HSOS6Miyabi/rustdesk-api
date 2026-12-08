package utils

import "encoding/base64"

// NormalizeBase64 decodes a supported Base64 representation and returns standard padded Base64.
func NormalizeBase64(value string, minSize, maxSize int) (string, bool) {
	for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		decoded, err := encoding.DecodeString(value)
		if err == nil && len(decoded) >= minSize && len(decoded) <= maxSize {
			return base64.StdEncoding.EncodeToString(decoded), true
		}
	}
	return "", false
}
