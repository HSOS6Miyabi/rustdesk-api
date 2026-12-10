package service

import (
	"bytes"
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

func TestAddressBookCSVPreservesComplexTagsAndLongNotes(t *testing.T) {
	tags := []string{"work;remote", " 前后空格 ", "", "line\r\nbreak", "普通标签"}
	note := strings.Repeat("设备备注", 1024)
	legacy, structured, err := encodeAddressBookCSVTags(tags)
	if err != nil || legacy != "" || structured == "" {
		t.Fatalf("complex tags: %q %q %v", legacy, structured, err)
	}
	var output bytes.Buffer
	rows := [][]string{
		{"desk-1", "", "", "", "", "0", legacy, note, "false", structured},
		{"desk-2", "", "", "", "", "0", "work;remote", "", "true", ""},
	}
	if err := writeAddressBookCSVRows(&output, rows); err != nil {
		t.Fatal(err)
	}
	parsed, err := parseAddressBookCSV(&output)
	if err != nil || len(parsed) != 2 {
		t.Fatalf("export/import: %+v %v", parsed, err)
	}
	if !reflect.DeepEqual(parsed[0].Tags, tags) || parsed[0].Note != note || !reflect.DeepEqual(parsed[1].Tags, []string{"work", "remote"}) {
		t.Fatal("export/import changed tags or note")
	}
	legacy, structured, err = encodeAddressBookCSVTags([]string{"work", "remote"})
	if err != nil || legacy != "work;remote" || structured != "" {
		t.Fatalf("simple tags: %q %q %v", legacy, structured, err)
	}
	output.Reset()
	if err := writeAddressBookCSVRows(&output, [][]string{rows[1]}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.SplitN(output.String(), "\n", 2)[0], addressBookCSVTagsJSONColumn) {
		t.Fatal("simple export changed the original CSV header")
	}
}

func TestAddressBookCSVJSONTagsColumnUpdatesAndValidation(t *testing.T) {
	rows, err := parseAddressBookCSV(strings.NewReader("id,tags_json\ndesk-1,\"[\"\"work;remote\"\"]\"\n"))
	if err != nil || len(rows) != 1 {
		t.Fatalf("JSON-only tags: %+v %v", rows, err)
	}
	updates, err := rows[0].updateValues()
	if err != nil || !reflect.DeepEqual(updates, map[string]interface{}{"tags": `["work;remote"]`}) {
		t.Fatalf("JSON-only updates: %v %v", updates, err)
	}
	rows, err = parseAddressBookCSV(strings.NewReader("id,tags_json\ndesk-1,[]\n"))
	if err != nil || len(rows) != 1 {
		t.Fatalf("empty array: %+v %v", rows, err)
	}
	updates, err = rows[0].updateValues()
	if err != nil || updates["tags"] != "[]" {
		t.Fatalf("clear tags: %v %v", updates, err)
	}
	for _, input := range []string{
		"id,tags_json\ndesk-1,null\n",
		"id,tags_json\ndesk-1,[1]\n",
		"id,tags_json\ndesk-1,[null]\n",
		"id,tags,tags_json\ndesk-1,work,[]\n",
		"id,note\ndesk-1," + strings.Repeat("字", 4097) + "\n",
	} {
		if _, err := parseAddressBookCSV(strings.NewReader(input)); err == nil {
			t.Fatalf("invalid CSV accepted (length %d)", len(input))
		}
	}
}

func TestAddressBookCSVUnicodeFieldLengths(t *testing.T) {
	alias := strings.Repeat("字", 256)
	hostname := strings.Repeat("机", 256)
	username := strings.Repeat("名", 256)
	platform := strings.Repeat("系", 128)
	tag := strings.Repeat("组", 80)
	var output bytes.Buffer
	legacy, structured, err := encodeAddressBookCSVTags([]string{tag})
	if err != nil {
		t.Fatal(err)
	}
	if err := writeAddressBookCSVRows(&output, [][]string{
		{"desk-1", alias, hostname, username, platform, "0", legacy, "", "false", structured},
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := parseAddressBookCSV(&output)
	if err != nil || len(rows) != 1 {
		t.Fatalf("Unicode CSV: %+v, %v", rows, err)
	}
	row := rows[0]
	if row.Alias != alias || row.Hostname != hostname || row.Username != username ||
		row.Platform != platform || !reflect.DeepEqual(row.Tags, []string{tag}) {
		t.Fatal("CSV changed Unicode fields")
	}
	for _, input := range []string{
		"id,alias\ndesk-1," + alias + "字\n",
		"id,hostname\ndesk-1," + hostname + "机\n",
		"id,username\ndesk-1," + username + "名\n",
		"id,platform\ndesk-1," + platform + "系\n",
		"id,tags\ndesk-1," + tag + "组\n",
		"id\n" + strings.Repeat("a", 254) + "\n",
	} {
		if _, err := parseAddressBookCSV(strings.NewReader(input)); err == nil {
			t.Fatalf("accepted field exceeding its limit: %q", input)
		}
	}
}
