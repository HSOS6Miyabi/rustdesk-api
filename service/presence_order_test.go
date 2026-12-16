package service

import (
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

func TestDelayedHeartbeatKeepsLatestPresence(t *testing.T) {
	defer setupPushTestDB(t)()
	peer := &model.Peer{Id: "presence-order"}
	if err := DB.Create(peer).Error; err != nil {
		t.Fatal(err)
	}
	sub, err := SubscribePushEvents(1, []string{"device.online"})
	if err != nil {
		t.Fatal(err)
	}
	defer UnsubscribePushEvents(sub)

	latest := time.Now().Add(-4 * time.Minute)
	current := PushEvent{Code: "device.heartbeat", DeviceID: peer.Id, PeerRowID: peer.RowId, SourceIP: "192.0.2.2", When: latest}
	older := current
	older.SourceIP, older.When = "192.0.2.1", latest.Add(-time.Minute)
	if err := processPushHeartbeat(current); err != nil {
		t.Fatal(err)
	}
	check := func(wantOnline bool, wantIP string, last time.Time, events int64) {
		t.Helper()
		var presence model.PushPresence
		if err := DB.Where("peer_row_id = ?", peer.RowId).Take(&presence).Error; err != nil {
			t.Fatal(err)
		}
		if presence.Online != wantOnline || presence.LastIP != wantIP || presence.LastSeenAt != last.Unix() {
			t.Fatalf("unexpected presence: online=%v ip=%s last=%d", presence.Online, presence.LastIP, presence.LastSeenAt)
		}
		var count int64
		if err := DB.Model(&model.PushEventOutbox{}).Count(&count).Error; err != nil || count != events {
			t.Fatalf("got %d online events, want %d: %v", count, events, err)
		}
	}
	if err := processPushHeartbeat(older); err != nil {
		t.Fatal(err)
	}
	check(true, current.SourceIP, latest, 1)
	if err := ProcessPushPresenceTimeouts(10); err != nil {
		t.Fatal(err)
	}
	for _, replay := range []PushEvent{older, current} {
		if err := processPushHeartbeat(replay); err != nil {
			t.Fatal(err)
		}
		check(false, current.SourceIP, latest, 1)
	}
	current.When = time.Now()
	if err := processPushHeartbeat(current); err != nil {
		t.Fatal(err)
	}
	check(true, current.SourceIP, current.When, 2)
}
