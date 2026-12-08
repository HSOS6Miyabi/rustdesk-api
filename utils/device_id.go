package utils

import (
	"regexp"
	"strings"
)

var deviceIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._@:-]*$`)

func ValidDeviceID(value string) bool {
	value = strings.TrimSpace(value)
	return len(value) >= 6 && len(value) <= 253 && deviceIDPattern.MatchString(value)
}
