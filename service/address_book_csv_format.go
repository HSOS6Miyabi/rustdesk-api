package service

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

const AddressBookCSVMaxEntries = 5000
const AddressBookCSVMaxBytes = 4 << 20

// addressBookCSVOutput bounds the encoded file, including its BOM and quoting.
// A failed export is discarded before any response body is written.
type addressBookCSVOutput struct {
	buffer bytes.Buffer
}

func (output *addressBookCSVOutput) Write(p []byte) (int, error) {
	if len(p) > AddressBookCSVMaxBytes-output.buffer.Len() {
		return 0, errors.New("CSV export exceeds the 4 MB import limit")
	}
	return output.buffer.Write(p)
}

var addressBookCSVColumns = []string{
	"id", "alias", "hostname", "username", "platform",
	"collection_id", "tags", "note", "force_always_relay",
}

const addressBookCSVTagsJSONColumn = "tags_json"

// encodeAddressBookCSVTags keeps simple labels readable and uses a JSON array
// for labels that cannot be represented losslessly with a semicolon separator.
func encodeAddressBookCSVTags(tags []string) (string, string, error) {
	structured := false
	for _, tag := range tags {
		if tag == "" || strings.TrimSpace(tag) != tag || strings.ContainsAny(tag, ";\r\n") {
			structured = true
		}
	}
	if !structured {
		return strings.Join(tags, ";"), "", nil
	}
	encoded, err := json.Marshal(tags)
	return "", string(encoded), err
}

// writeAddressBookCSVRows accepts the standard fields followed by the optional
// JSON tags field. Keep the original header when no row needs the extra field.
func writeAddressBookCSVRows(writer io.Writer, rows [][]string) error {
	includeJSONTags := false
	for _, row := range rows {
		if len(row) != len(addressBookCSVColumns)+1 {
			return errors.New("invalid CSV export row")
		}
		if row[len(addressBookCSVColumns)] != "" {
			includeJSONTags = true
		}
	}
	columns := append([]string(nil), addressBookCSVColumns...)
	if includeJSONTags {
		columns = append(columns, addressBookCSVTagsJSONColumn)
	}
	var output addressBookCSVOutput
	if _, err := io.WriteString(&output, "\ufeff"); err != nil {
		return err
	}
	csvWriter := csv.NewWriter(&output)
	if err := csvWriter.Write(columns); err != nil {
		return err
	}
	for _, row := range rows {
		values := make([]string, len(columns))
		for i := range values {
			values[i] = escapeSpreadsheetValue(row[i])
		}
		if err := csvWriter.Write(values); err != nil {
			return err
		}
	}
	csvWriter.Flush()
	if err := csvWriter.Error(); err != nil {
		return err
	}
	_, err := output.buffer.WriteTo(writer)
	return err
}

func decodeAddressBookCSVTags(legacy, structured string) ([]string, error) {
	tags := []string{}
	if strings.TrimSpace(structured) != "" {
		if strings.TrimSpace(legacy) != "" {
			return nil, errors.New("specify either tags or tags_json")
		}
		var values []*string
		if err := json.Unmarshal([]byte(structured), &values); err != nil || values == nil {
			return nil, errors.New("tags_json must be a JSON array of strings")
		}
		for _, value := range values {
			if value == nil {
				return nil, errors.New("tags_json must be a JSON array of strings")
			}
			tags = append(tags, *value)
		}
	} else {
		for _, part := range strings.Split(legacy, ";") {
			if tag := strings.TrimSpace(part); tag != "" {
				tags = append(tags, tag)
			}
		}
	}
	if len(tags) > 32 {
		return nil, errors.New("too many tags")
	}
	for _, tag := range tags {
		if !validCSVField(tag, 80) {
			return nil, errors.New("invalid tag")
		}
	}
	return tags, nil
}

type addressBookImportRow struct {
	ID, Alias, Hostname, Username, Platform, Note string
	CollectionID                                  uint
	Tags                                          []string
	ForceRelay                                    bool
	columns                                       map[string]int
}

func escapeSpreadsheetValue(value string) string {
	// Quote prefixes that would otherwise be consumed by the CSV decoder.
	check := strings.TrimLeft(strings.TrimLeft(value, "'"), " \t\r\n")
	if len(check) > 0 && strings.ContainsRune("=+-@", rune(check[0])) {
		return "'" + value
	}
	return value
}

func decodeSpreadsheetValue(value string) string {
	if strings.HasPrefix(value, "'") && escapeSpreadsheetValue(value[1:]) == value {
		return value[1:]
	}
	return value
}

func validCSVField(value string, limit int) bool {
	return utf8.RuneCountInString(value) <= limit && !strings.ContainsAny(value, "\x00")
}

func parseAddressBookCSV(reader io.Reader) ([]addressBookImportRow, error) {
	contents, err := io.ReadAll(io.LimitReader(reader, AddressBookCSVMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(contents) > AddressBookCSVMaxBytes {
		return nil, errors.New("CSV file must not exceed 4 MB")
	}
	if !utf8.Valid(contents) {
		return nil, errors.New("CSV file must use UTF-8 encoding")
	}
	// Remove the encoding marker before parsing quoted CSV fields.
	contents = bytes.TrimPrefix(contents, []byte("\ufeff"))
	csvReader := csv.NewReader(bytes.NewReader(contents))
	csvReader.FieldsPerRecord = -1
	csvReader.TrimLeadingSpace = false
	header, err := csvReader.Read()
	if err != nil {
		return nil, fmt.Errorf("cannot read CSV header: %w", err)
	}
	if len(header) > 0 {
		header[0] = strings.TrimPrefix(header[0], "\ufeff")
	}
	columns := make(map[string]int)
	allowed := make(map[string]bool)
	for _, key := range addressBookCSVColumns {
		allowed[key] = true
	}
	allowed[addressBookCSVTagsJSONColumn] = true
	for i, item := range header {
		name := strings.ToLower(strings.TrimSpace(item))
		if !allowed[name] || columns[name] != 0 {
			if !allowed[name] {
				return nil, fmt.Errorf("unknown CSV column: %s", name)
			}
			return nil, fmt.Errorf("duplicate CSV column: %s", name)
		}
		columns[name] = i + 1
	}
	if columns["id"] == 0 {
		return nil, errors.New("CSV must contain an id column")
	}
	data := make([]addressBookImportRow, 0)
	seen := make(map[string]bool)
	for {
		record, err := csvReader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("cannot read CSV row %d: %w", len(data)+2, err)
		}
		if len(data) >= AddressBookCSVMaxEntries {
			return nil, fmt.Errorf("one CSV import supports at most %d entries", AddressBookCSVMaxEntries)
		}
		if len(record) != len(header) {
			return nil, fmt.Errorf("CSV row %d has an unexpected number of columns", len(data)+2)
		}
		get := func(name string) string {
			idx := columns[name]
			if idx == 0 {
				return ""
			}
			return decodeSpreadsheetValue(record[idx-1])
		}
		row := addressBookImportRow{
			ID:    strings.TrimSpace(get("id")),
			Alias: get("alias"), Hostname: get("hostname"),
			Username: get("username"), Platform: get("platform"), Note: get("note"),
			Tags: []string{}, columns: columns,
		}
		if row.ID == "" || len(row.ID) > 253 || !validCSVField(row.ID, 253) ||
			strings.ContainsAny(row.ID, "\r\n\t") ||
			!validCSVField(row.Alias, 256) || !validCSVField(row.Hostname, 256) ||
			!validCSVField(row.Username, 256) || !validCSVField(row.Platform, 128) ||
			(utf8.RuneCountInString(row.Note) > 4096 || strings.ContainsRune(row.Note, 0)) {
			return nil, fmt.Errorf("invalid field in CSV row %d", len(data)+2)
		}
		if value := strings.TrimSpace(get("collection_id")); value != "" {
			n, err := strconv.ParseUint(value, 10, 32)
			if err != nil {
				return nil, fmt.Errorf("invalid collection ID in row %d", len(data)+2)
			}
			row.CollectionID = uint(n)
		}
		row.Tags, err = decodeAddressBookCSVTags(get("tags"), get(addressBookCSVTagsJSONColumn))
		if err != nil {
			return nil, fmt.Errorf("invalid tags in CSV row %d: %w", len(data)+2, err)
		}
		if value := strings.TrimSpace(get("force_always_relay")); value != "" {
			enabled, err := strconv.ParseBool(value)
			if err != nil {
				return nil, fmt.Errorf("invalid relay setting in row %d", len(data)+2)
			}
			row.ForceRelay = enabled
		}
		key := row.ID + "\x00" + strconv.FormatUint(uint64(row.CollectionID), 10)
		if seen[key] {
			return nil, fmt.Errorf("duplicate device ID in CSV row %d", len(data)+2)
		}
		seen[key] = true
		data = append(data, row)
	}
	if len(data) == 0 {
		return nil, errors.New("CSV contains no address book entries")
	}
	return data, nil
}

// updateValues distinguishes an omitted column from an explicitly empty value.
func (row addressBookImportRow) updateValues() (map[string]interface{}, error) {
	values := map[string]interface{}{
		"alias": row.Alias, "hostname": row.Hostname, "username": row.Username,
		"platform": row.Platform, "note": row.Note, "force_always_relay": row.ForceRelay,
	}
	if row.columns["tags"] != 0 || row.columns[addressBookCSVTagsJSONColumn] != 0 {
		encoded, err := json.Marshal(row.Tags)
		if err != nil {
			return nil, err
		}
		values["tags"] = string(encoded)
	}
	for key := range values {
		if row.columns[key] == 0 && !(key == "tags" && row.columns[addressBookCSVTagsJSONColumn] != 0) {
			delete(values, key)
		}
	}
	return values, nil
}
