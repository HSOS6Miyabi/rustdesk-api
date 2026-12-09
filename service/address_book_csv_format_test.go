package service

import (
	"reflect"
	"strings"
	"testing"
)

func TestAddressBookCSVRejectsOversizedInput(t *testing.T) {
	const limit = 4 << 20
	prefix := "id,alias\ndesk-001,first\n"
	// Blank lines are valid CSV separators. The next complete row must not
	// disappear merely because it starts after the byte limit.
	boundary := prefix + strings.Repeat("\n", limit-len(prefix))
	rows, err := parseAddressBookCSV(strings.NewReader(boundary))
	if err != nil || len(rows) != 1 {
		t.Fatalf("exact byte limit: got %d rows, %v", len(rows), err)
	}
	if rows, err := parseAddressBookCSV(strings.NewReader(boundary + "desk-002,second\n")); err == nil {
		t.Fatalf("oversized CSV returned %d rows", len(rows))
	}
}

func TestAddressBookCSVRejectsInvalidUTF8(t *testing.T) {
	if rows, err := parseAddressBookCSV(strings.NewReader("id,alias\ndesk-001,\xff\n")); err == nil {
		t.Fatalf("invalid UTF-8 returned %d rows", len(rows))
	}
}

func TestAddressBookCSVUpdatesOnlyPresentColumns(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  map[string]interface{}
	}{
		{"id\ndesk-001\n", map[string]interface{}{}},
		{"id,alias\ndesk-001,New name\n", map[string]interface{}{"alias": "New name"}},
		{"id,note,tags,force_always_relay\ndesk-001,,,false\n", map[string]interface{}{"note": "", "tags": "[]", "force_always_relay": false}},
		{"id,hostname,force_always_relay\ndesk-001,workstation,true\n", map[string]interface{}{"hostname": "workstation", "force_always_relay": true}},
	} {
		rows, err := parseAddressBookCSV(strings.NewReader(tc.input))
		if err != nil || len(rows) != 1 {
			t.Fatalf("%q: %v %v", tc.input, rows, err)
		}
		updates, err := rows[0].updateValues()
		if err != nil || !reflect.DeepEqual(updates, tc.want) {
			t.Fatalf("%q: updates %v, want %v (%v)", tc.input, updates, tc.want, err)
		}
	}
}

func TestAddressBookCSVQuotedHeaderWithUTF8BOM(t *testing.T) {
	rows, err := parseAddressBookCSV(strings.NewReader("\ufeff\"id\",\"alias\"\r\ndesk-001,\"办公室,电脑\"\r\n"))
	if err != nil || len(rows) != 1 || rows[0].ID != "desk-001" || rows[0].Alias != "办公室,电脑" {
		t.Fatalf("quoted CSV header: %+v (%v)", rows, err)
	}
}

func TestAddressBookCSVOutputByteLimit(t *testing.T) {
	var output addressBookCSVOutput
	payload := []byte(strings.Repeat("x", AddressBookCSVMaxBytes))
	if n, err := output.Write(payload); err != nil || n != len(payload) {
		t.Fatalf("exact limit: %d %v", n, err)
	}
	if n, err := output.Write([]byte("x")); err == nil || n != 0 {
		t.Fatalf("overflow: %d %v", n, err)
	}
	if output.buffer.Len() != AddressBookCSVMaxBytes {
		t.Fatalf("overflow changed output length to %d", output.buffer.Len())
	}
}

func TestAddressBookCSVSpreadsheetValueRoundTrip(t *testing.T) {
	for _, value := range []string{
		"", "Office", "'Office", "'+Office", "''+Office",
		"+Office", "'  +Office", "  +Office", "'-Office", "'@Office",
	} {
		encoded := escapeSpreadsheetValue(value)
		if decoded := decodeSpreadsheetValue(encoded); decoded != value {
			t.Errorf("round trip %q: encoded %q, decoded %q", value, encoded, decoded)
		}
	}
	if got := decodeSpreadsheetValue("'+Office"); got != "+Office" {
		t.Fatalf("legacy escaped value: %q", got)
	}
}
