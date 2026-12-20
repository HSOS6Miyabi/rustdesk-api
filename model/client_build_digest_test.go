package model

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestClientBuildDigestStorageAndWire(t *testing.T) {
	var unset ClientBuildDigest
	wire, err := json.Marshal(ClientBuildTask{Sha256: unset})
	if err != nil || !strings.Contains(string(wire), `"sha256":""`) {
		t.Fatalf("missing public empty checksum: %s %v", wire, err)
	}
	if value, err := unset.Value(); err != nil || value != nil {
		t.Fatalf("empty checksum is not a SQL NULL: %T %v", value, err)
	}
	value := strings.Repeat("A1", 32)
	digest, err := ParseClientBuildDigest(value)
	if err != nil {
		t.Fatal(err)
	}
	wire, err = json.Marshal(ClientBuildTask{Sha256: digest})
	if err != nil || !strings.Contains(string(wire), `"sha256":"`+strings.ToLower(value)+`"`) {
		t.Fatalf("changed public checksum representation: %s %v", wire, err)
	}
	valueDB, err := digest.Value()
	raw, ok := valueDB.([]byte)
	if err != nil || !ok || len(raw) != 32 || !bytes.Equal(raw, digest) {
		t.Fatal("digest does not persist as exactly 32 binary bytes")
	}
	var scanned ClientBuildDigest
	if err := scanned.Scan(raw); err != nil || !bytes.Equal(scanned, digest) {
		t.Fatal("scanner failed to preserve the stored bytes")
	}
	if err := scanned.Scan(raw[:31]); err == nil || scanned != nil {
		t.Fatal("scanner did not fail closed on invalid or stale digest")
	}
	if err := scanned.Scan(value); err == nil {
		t.Fatal("scanner accepted legacy text as a binary checksum")
	}
	if _, err := ParseClientBuildDigest(strings.Repeat("gg", 32)); err == nil {
		t.Fatal("non-hex checksum accepted")
	}
}
