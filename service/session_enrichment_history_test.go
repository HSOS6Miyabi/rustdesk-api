package service

import (
	"fmt"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

func TestEnrichActiveConnectionsKeepsLatestAuditPerConnection(t *testing.T) {
	cleanup := setupGroupDB(t)
	defer cleanup()
	if err := DB.AutoMigrate(&model.AuditConn{}); err != nil {
		t.Fatal(err)
	}
	add := func(device string, conn int64, source string, closed int64) {
		t.Helper()
		rec := model.AuditConn{PeerId: device, ConnId: conn, FromPeer: source, CloseTime: closed}
		if err := DB.Create(&rec).Error; err != nil {
			t.Fatal(err)
		}
	}
	// The first connection stays open while another device reconnects,
	// reusing the same connection number across multiple audit records.
	add("steady", 7, "original", 0)
	for i := 1; i <= 7; i++ {
		add("busy", 7, "past", int64(i))
	}
	add("busy", 7, "current", 0)
	page := []model.DeviceActiveConnection{
		{DeviceId: "steady", ConnId: 7},
		{DeviceId: "busy", ConnId: 7},
	}
	details, err := EnrichActiveConnections(page)
	if err != nil {
		t.Fatal(err)
	}
	if len(details) != 2 || !details[0].ParticipantRecorded || details[0].FromPeer != "original" ||
		!details[1].ParticipantRecorded || details[1].FromPeer != "current" {
		t.Fatalf("reconnect history displaced an active participant: %+v", details)
	}

	// A newer close must not revive a previous participant. Include a
	// missing connection and a full page to exercise both lookup boundaries.
	add("busy", 7, "closed", 8)
	page = append(page, model.DeviceActiveConnection{DeviceId: "busy", ConnId: 8})
	for i := 3; i < 100; i++ {
		source := fmt.Sprintf("source-%d", i)
		add("steady", int64(10+i), source, 0)
		page = append(page, model.DeviceActiveConnection{DeviceId: "steady", ConnId: int32(10 + i)})
	}
	details, err = EnrichActiveConnections(page)
	if err != nil {
		t.Fatal(err)
	}
	if len(details) != len(page) || details[0].FromPeer != "original" {
		t.Fatal("incomplete active connection page")
	}
	for _, i := range []int{1, 2} {
		if details[i].ParticipantRecorded || details[i].FromPeer != "" {
			t.Fatalf("unexpected participant at index %d: %+v", i, details[i])
		}
	}
	for i := 3; i < len(page); i++ {
		if !details[i].ParticipantRecorded || details[i].FromPeer != fmt.Sprintf("source-%d", i) {
			t.Fatalf("unexpected participant at index %d: %+v", i, details[i])
		}
	}
}
