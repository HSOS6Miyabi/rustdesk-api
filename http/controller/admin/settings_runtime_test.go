package admin

import (
	"encoding/json"
	"testing"
)

// The new response fields are a pure snapshot. This test invokes no settings
// database and verifies that only counters and availability are serialized.
func TestSettingsRuntimeCountersSnapshot(t *testing.T) {
	raw, err := json.Marshal(settingsRuntimeCounters())
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Diagnostics struct {
			Available  bool   `json:"available"`
			Dropped    string `json:"dropped_entries"`
			SinkErrors string `json:"sink_errors"`
		} `json:"diagnostics"`
		Push         string `json:"push_rejected"`
		Notification string `json:"notification_rejected"`
	}
	if err = json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if result.Diagnostics.Dropped == "" || result.Diagnostics.SinkErrors == "" || result.Push == "" || result.Notification == "" {
		t.Fatal("missing process counter")
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(raw, &fields); err != nil || len(fields) != 3 {
		t.Fatal("unexpected runtime snapshot fields")
	}
	var diag map[string]json.RawMessage
	if err = json.Unmarshal(fields["diagnostics"], &diag); err != nil || len(diag) != 3 {
		t.Fatal("diagnostic snapshot contains unexpected details")
	}
}
