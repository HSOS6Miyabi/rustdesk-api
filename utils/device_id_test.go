package utils

import (
	"strings"
	"testing"
)

func TestValidDeviceID(t *testing.T) {
	for _, value := range []string{"123456","office-pc","desk@server:21116","  office-pc  "} {
		if !ValidDeviceID(value){t.Fatalf("valid ID rejected: %q",value)}
	}
	for _, value := range []string{"","     ","short","bad id","desk/path",strings.Repeat("a",254)} {
		if ValidDeviceID(value){t.Fatalf("invalid ID accepted: %q",value)}
	}
}
