package admin

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestUpdateFormsDistinguishEmptyFromOmitted(t *testing.T) {
	var user UserUpdateForm
	if err := json.Unmarshal([]byte(`{"id":1,"username":"member","nickname":"","group_id":2,"status":1}`), &user); err != nil { t.Fatal(err) }
	record, fields := user.ToUpdate()
	if record.Nickname != "" || !slices.Contains(fields, "nickname") || slices.Contains(fields, "email") || slices.Contains(fields, "is_admin") {
		t.Fatalf("incorrect account fields: %v", fields)
	}
	var peer PeerUpdateForm
	if err := json.Unmarshal([]byte(`{"row_id":1,"alias":"","note":"","group_id":0}`), &peer); err != nil { t.Fatal(err) }
	device, fields := peer.ToUpdate()
	if device.GroupId != 0 || !slices.Contains(fields, "group_id") || !slices.Contains(fields, "alias") || !slices.Contains(fields, "note") || slices.Contains(fields, "hostname") {
		t.Fatalf("incorrect device fields: %v", fields)
	}
}
