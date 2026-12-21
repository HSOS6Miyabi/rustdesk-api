package service

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/internal/logrange"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/model/custom_types"
)

func TestSettingsLogCursorCompleteSameDate(t *testing.T) {
	defer setupGroupDB(t)()
	if err := DB.AutoMigrate(&model.SystemSettingHistory{}, &model.PushEventOutbox{}, &model.NotificationEventOutbox{}); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	from := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 0, 1)
	bounds, err := logrange.Parse("2026-12-15", "2026-12-15")
	if err != nil {
		t.Fatal(err)
	}
	create := func(v interface{}) {
		t.Helper()
		if err := DB.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	base := uint(100)
	if strconv.IntSize == 64 {
		large := uint64(9007199254741000)
		base = uint(large)
	}
	for i := uint(1); i <= 18; i++ {
		when := at
		if i == 1 {
			when = from
		} else if i == 18 {
			when = to.Add(-time.Second)
		}
		create(&model.SystemSettingHistory{ID: base + i, ActorID: 1, SettingKey: "fixture", Storage: "application", ChangedAt: when})
	}
	for i, when := range []time.Time{from.Add(-time.Second), to} {
		create(&model.SystemSettingHistory{ID: base + 100 + uint(i), ActorID: 1, SettingKey: "outside", Storage: "application", ChangedAt: when})
	}
	for i := uint(1); i <= 33; i++ {
		when := at
		if i == 1 {
			when = from
		} else if i == 33 {
			when = to.Add(-time.Second)
		}
		create(&model.PushEventOutbox{IdModel: model.IdModel{Id: base + i}, Payload: "synthetic nonpublic payload", Status: "failed", LastError: "fixture", TimeModel: model.TimeModel{CreatedAt: custom_types.AutoTime(when)}})
	}
	create(&model.PushEventOutbox{IdModel: model.IdModel{Id: base + 200}, Payload: "fixture", Status: "pending", TimeModel: model.TimeModel{CreatedAt: custom_types.AutoTime(at)}})
	for i, when := range []time.Time{from.Add(-time.Second), to} {
		create(&model.PushEventOutbox{IdModel: model.IdModel{Id: base + 210 + uint(i)}, Payload: "fixture", Status: "failed", TimeModel: model.TimeModel{CreatedAt: custom_types.AutoTime(when)}})
	}
	for i := uint(1); i <= 2; i++ {
		create(&model.NotificationEventOutbox{IdModel: model.IdModel{Id: base + i}, Event: "fixture", Reference: "private fixture", Description: "private fixture", Status: "failed", TimeModel: model.TimeModel{CreatedAt: custom_types.AutoTime(at)}})
	}
	ctx := context.Background()
	first, err := ListSettingHistoryCursor(ctx, logrange.CursorPage{Size: 15}, bounds)
	if err != nil {
		t.Fatal(err)
	}
	if first.Total != 18 || len(first.List) != 15 || !first.HasMore || first.NextBeforeID != strconv.FormatUint(uint64(base+4), 10) {
		t.Fatalf("unexpected first history page %+v", first)
	}
	before, _ := strconv.ParseUint(first.NextBeforeID, 10, 63)
	last, err := ListSettingHistoryCursor(ctx, logrange.CursorPage{Size: 15, BeforeID: before}, bounds)
	if err != nil {
		t.Fatal(err)
	}
	if last.Total != 18 || len(last.List) != 3 || last.HasMore || last.NextBeforeID != "" {
		t.Fatalf("unexpected second history page %+v", last)
	}
	all := append(first.List, last.List...)
	for i, row := range all {
		if row.ID != base+18-uint(i) {
			t.Fatalf("history id order/duplicate/missing at %d: %v", i, row.ID)
		}
	}
	legacy, err := ListSettingHistoryInRange(15, bounds)
	if err != nil || len(legacy) != 15 {
		t.Fatalf("legacy cap changed %d %v", len(legacy), err)
	}
	push := func(size int, before uint64) SettingsLogCursorPage[model.PushEventOutbox] {
		v, e := FailedOutboxEntriesCursor(ctx, "push", logrange.CursorPage{Size: size, BeforeID: before}, bounds)
		if e != nil {
			t.Fatal(e)
		}
		return v.(SettingsLogCursorPage[model.PushEventOutbox])
	}
	a := push(30, 0)
	if a.Total != 33 || len(a.List) != 30 || !a.HasMore || a.NextBeforeID != strconv.FormatUint(uint64(base+4), 10) {
		t.Fatalf("unexpected first failed batch %+v", a)
	}
	before, _ = strconv.ParseUint(a.NextBeforeID, 10, 63)
	b := push(30, before)
	if b.Total != 33 || len(b.List) != 3 || b.HasMore || b.NextBeforeID != "" {
		t.Fatalf("unexpected second failed batch %+v", b)
	}
	for i, row := range append(a.List, b.List...) {
		if row.Id != base+33-uint(i) || row.Status != "failed" || row.Payload != "" {
			t.Fatalf("outbox order/filter/projection changed %v", row)
		}
	}
	legacyOut, err := FailedOutboxEntriesInRange("push", 30, bounds)
	if err != nil || len(legacyOut.([]model.PushEventOutbox)) != 30 {
		t.Fatalf("legacy outbox cap changed %v", err)
	}
	notif, err := FailedOutboxEntriesCursor(ctx, "notification", logrange.CursorPage{Size: 1}, bounds)
	if err != nil {
		t.Fatal(err)
	}
	nm := notif.(SettingsLogCursorPage[model.NotificationEventOutbox])
	if nm.Total != 2 || len(nm.List) != 1 || !nm.HasMore || nm.List[0].Reference != "" || nm.List[0].Description != "" {
		t.Fatalf("notification category/projection changed %+v", nm)
	}
	emptyBounds, _ := logrange.Parse("2026-12-17", "2026-12-17")
	empty, err := ListSettingHistoryCursor(ctx, logrange.CursorPage{Size: 15}, emptyBounds)
	if err != nil || empty.Total != 0 || empty.List == nil || len(empty.List) != 0 || empty.HasMore || empty.NextBeforeID != "" {
		t.Fatalf("invalid empty page %+v %v", empty, err)
	}
	if _, err := ListSettingHistoryCursor(ctx, logrange.CursorPage{Size: 0}, bounds); err == nil {
		t.Fatal("unbounded invalid page accepted")
	}
	if _, err := FailedOutboxEntriesCursor(ctx, "unsupported", logrange.CursorPage{Size: 30}, bounds); err == nil {
		t.Fatal("unknown category accepted")
	}
}
