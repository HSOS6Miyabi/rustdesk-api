package service

import (
	"context"
	"errors"
	"hash/fnv"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type PushEvent struct {
	Code      string
	Reference string
	DeviceID  string
	PeerRowID uint
	FromPeer  string
	SourceIP  string
	ConnID    int64
	Detail    string
	UserID    uint
	AccountUsername string
	When      time.Time
	target *model.Peer
	source *model.Peer
	audit *model.AuditConn
}

const pushEventShardCount = 4
const pushEventShardCapacity = 1024

// Route events for the same device to the same worker, preserving order
// without serializing unrelated devices behind a single database worker.
var pushEventShards = func() [pushEventShardCount]chan PushEvent {
	var shards [pushEventShardCount]chan PushEvent
	for i := range shards {
		shards[i] = make(chan PushEvent, pushEventShardCapacity)
	}
	return shards
}()

func pushEventShard(event PushEvent) int {
	key := event.DeviceID
	if key == "" && event.PeerRowID != 0 { return int(event.PeerRowID % pushEventShardCount) }
	if key == "" { key = event.FromPeer }
	if key == "" { key = event.Reference }
	if key == "" { key = event.Code }
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(key))
	return int(hash.Sum32() % pushEventShardCount)
}

// Coalesce frequent heartbeats in memory before entering the database worker.
// Presence remains accurate because the stored deadline is much longer than
// this interval. No timer or periodic map scan is needed.
const pushHeartbeatWriteInterval = 15 * time.Second
const maxHeartbeatCoalesceEntries = 100000

type recentPushHeartbeat struct {
	Last time.Time
	IP   string
}

var pushHeartbeatGate = struct {
	sync.Mutex
	Entries map[uint]recentPushHeartbeat
}{Entries: make(map[uint]recentPushHeartbeat)}

func shouldPublishPushHeartbeat(rowID uint, ip string, now time.Time) bool {
	pushHeartbeatGate.Lock()
	defer pushHeartbeatGate.Unlock()
	if previous, ok := pushHeartbeatGate.Entries[rowID]; ok &&
		now.Sub(previous.Last) < pushHeartbeatWriteInterval &&
		previous.IP == ip {
		return false
	}
	if len(pushHeartbeatGate.Entries) >= maxHeartbeatCoalesceEntries {
		for id, item := range pushHeartbeatGate.Entries {
			if now.Sub(item.Last) >= pushHeartbeatWriteInterval {
				delete(pushHeartbeatGate.Entries, id)
			}
		}
		for id := range pushHeartbeatGate.Entries {
			if len(pushHeartbeatGate.Entries) <= 90000 { break }
			delete(pushHeartbeatGate.Entries, id)
		}
	}
	pushHeartbeatGate.Entries[rowID] = recentPushHeartbeat{Last: now, IP: ip}
	return true
}

var pushPresenceWake = make(chan struct{}, 1)

func wakePushPresence() {
	select { case pushPresenceWake <- struct{}{}: default: }
}

// Important events enter the durable outbox before they are accepted. The
// high-frequency presence heartbeat retains its bounded in-memory worker.
func PublishPushEvent(event PushEvent) {
	if event.Code != "device.heartbeat" && !hasPushSubscription(event.Code) { return }
	if event.When.IsZero() { event.When = time.Now() }
	eventAdmission.RLock()
	defer eventAdmission.RUnlock()
	if eventAdmission.closed { return }
	if event.Code != "device.heartbeat" {
		if err := persistPushEvent(event); err != nil {
			rejectedPushEvents.Add(1)
			if Logger != nil { Logger.WithError(err).Warn("cannot persist push event") }
		}
		return
	}
	worker := pushEventShards[pushEventShard(event)]
	pendingPushEvents.Add(1)
	select {
	case worker <- event:
	default:
		if err := processPushEvent(event); err != nil {
			rejectedPushEvents.Add(1)
			if Logger != nil { Logger.WithError(err).Warn("push heartbeat processing failed") }
		}
		pendingPushEvents.Done()
	}
}

func ReportPushHeartbeat(peer *model.Peer, ip string) {
	if peer == nil || peer.RowId == 0 { return }
	// Ordinary online status is already saved in peers. Preserve the more
	// frequent presence writes only when transition notifications are in use.
	if !hasPushSubscription("device.online") && !hasPushSubscription("device.offline") { return }
	now := time.Now()
	if !shouldPublishPushHeartbeat(peer.RowId, ip, now) { return }
	PublishPushEvent(PushEvent{
		Code: "device.heartbeat", PeerRowID: peer.RowId,
		DeviceID: peer.Id, SourceIP: ip, When: now,
	})
}

func pushEventName(code string) string {
	for _, option := range pushEventCatalog {
		if option.Code == code { return option.Name }
	}
	return ""
}

func startPushEventWorker() {
	for i := range pushEventShards {
		events := pushEventShards[i]
		launchServiceWorker(func(ctx context.Context) {
			for {
				select {
				case <-ctx.Done(): return
				case event := <-events:
					func() {
						defer pendingPushEvents.Done()
						if err := processPushEvent(event); err != nil {
							rejectedPushEvents.Add(1)
							if Logger != nil {
								Logger.WithError(err).Warn("push heartbeat processing failed")
							}
						}
					}()
				}
			}
		})
	}
	launchServiceWorker(runPushPresenceScheduler)
}

// The first authenticated heartbeat and every offline-to-online change
// generate an event. Subsequent heartbeats only refresh the last-seen time.
func processPushHeartbeat(event PushEvent) error {
	if event.PeerRowID == 0 || DB == nil { return nil }
	now := event.When.Unix()
	if now == 0 { now = time.Now().Unix() }
	// The common online heartbeat only needs one conditional update. First
	// sightings and offline-to-online changes retain transactional handling.
	update:=DB.Model(&model.PushPresence{}).
		Where("peer_row_id = ? AND online = ? AND last_seen_at <= ?",
			event.PeerRowID,true,now).
		Updates(map[string]interface{}{
			"device_id":event.DeviceID,
			"last_seen_at":now,
			"last_ip":event.SourceIP,
		})
	if update.Error!=nil {return update.Error}
	if update.RowsAffected==1 {return nil}
	online := false
	notifyOnline := hasPushSubscription("device.online")
	var persistedEvent *model.PushEventOutbox
	err := DB.Transaction(func(tx *gorm.DB) error {
		// An asynchronous heartbeat may arrive after the device was removed.
		// Coordinate with the registration row before recreating presence.
		var peer model.Peer
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("row_id").Where("row_id = ? AND id = ?", event.PeerRowID, event.DeviceID).Take(&peer).Error
		if errors.Is(err, gorm.ErrRecordNotFound) { return nil }
		if err != nil { return err }
		var old model.PushPresence
		err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("peer_row_id = ?", event.PeerRowID).Take(&old).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			online = true
			if err := tx.Create(&model.PushPresence{
				PeerRowId: event.PeerRowID, DeviceId: event.DeviceID,
				Online: true, LastSeenAt: now, LastIP: event.SourceIP,
			}).Error; err != nil { return err }
		} else {
			if err != nil { return err }
			// A queued heartbeat may arrive behind a newer write or a timeout.
			// Do not restore a stale IP or re-announce an expired observation.
			if old.LastSeenAt > now || (!old.Online && old.LastSeenAt == now) {
				return nil
			}
			online = !old.Online
			if err := tx.Model(&model.PushPresence{}).Where("peer_row_id = ?", event.PeerRowID).
				Updates(map[string]interface{}{
					"device_id": event.DeviceID, "online": true,
					"last_seen_at": now, "last_ip": event.SourceIP,
				}).Error; err != nil { return err }
		}
		if online && notifyOnline {
			event.Code = "device.online"
			event.Reference = fmt.Sprintf("online:%d:%d", event.PeerRowID, now)
			persistedEvent, err = persistPushEventRow(tx, event)
			if err != nil { return err }
		}
		return nil
	})
	if err != nil { return err }
	if online {
		wakePushPresence()
		if persistedEvent != nil { wakePushOutbox() }
	}
	return nil
}

// nextPushPresenceDeadline is evaluated when a heartbeat is accepted,
// when a deadline expires, and once on startup.
func nextPushPresenceDeadline() (time.Duration, bool, error) {
	var row struct {
		Seen *int64 `gorm:"column:seen"`
	}
	if err := DB.Model(&model.PushPresence{}).
		Select("MIN(last_seen_at) AS seen").
		Where("online = ?", true).
		Scan(&row).Error; err != nil {
		return 0, false, err
	}
	if row.Seen == nil { return 0, false, nil }
	// The strict expiry check uses <, so the deadline includes one extra second.
	delay := time.Until(time.Unix(*row.Seen+121, 0))
	if delay < 0 { delay = 0 }
	return delay, true, nil
}

func runPushPresenceScheduler(ctx context.Context) {
	for {
		if ctx.Err() != nil { return }
		delay, hasDeadline, err := nextPushPresenceDeadline()
		if err != nil {
			if Logger != nil { Logger.WithError(err).Warn("presence timer error") }
			if !waitForWorkContext(ctx, pushPresenceWake, 10*time.Second, true) { return }
			continue
		}
		if hasDeadline && delay <= 0 {
			if err := ProcessPushPresenceTimeouts(100); err != nil {
				if Logger != nil { Logger.WithError(err).Warn("presence expiration error") }
				if !waitForWorkContext(ctx, pushPresenceWake, 10*time.Second, true) { return }
			}
			continue
		}
		delay, hasDeadline = sharedDatabaseDeadline(delay, hasDeadline)
		if !waitForWorkContext(ctx, pushPresenceWake, delay, hasDeadline) { return }
	}
}

// Devices are declared offline after 120 seconds without an authenticated
// heartbeat. The conditional update prevents duplicate offline events.
func ProcessPushPresenceTimeouts(limit int) error {
	if DB == nil { return nil }
	if limit < 1 || limit > 500 { limit = 100 }
	cutoff := time.Now().Add(-120 * time.Second).Unix()
	var rows []model.PushPresence
	if err := DB.Where("online = ? AND last_seen_at < ?", true, cutoff).Limit(limit).Find(&rows).Error; err != nil {
		return err
	}
	notifyOffline := len(rows) > 0 && hasPushSubscription("device.offline")
	for _, presence := range rows {
		event := PushEvent{
			Code: "device.offline", PeerRowID: presence.PeerRowId,
			DeviceID: presence.DeviceId, SourceIP: presence.LastIP,
			Reference: fmt.Sprintf("offline:%d:%d", presence.PeerRowId, presence.LastSeenAt),
			Detail: "最后在线：" + time.Unix(presence.LastSeenAt, 0).Local().Format(time.RFC3339),
			When: time.Now(),
		}
		var persistedEvent *model.PushEventOutbox
		changed := false
		err := DB.Transaction(func(tx *gorm.DB) error {
			change := tx.Model(&model.PushPresence{}).Where(
				"peer_row_id = ? AND online = ? AND last_seen_at = ?",
				presence.PeerRowId, true, presence.LastSeenAt,
			).Update("online", false)
			if change.Error != nil { return change.Error }
			if change.RowsAffected != 1 { return nil }
			changed = true
			if notifyOffline {
				var err error
				persistedEvent, err = persistPushEventRow(tx, event)
				return err
			}
			return nil
		})
		if err != nil { return err }
		if changed && persistedEvent != nil { wakePushOutbox() }
	}
	return nil
}

func processPushEvent(event PushEvent) error {
	if event.Code == "device.heartbeat" { return processPushHeartbeat(event) }
	if pushEventName(event.Code) == "" || DB == nil || !hasPushSubscription(event.Code) { return nil }
	if event.When.IsZero() { event.When = time.Now() }
	participants := make([]uint, 0, 3)
	if event.UserID == 0 && event.AccountUsername != "" {
		var attempted model.User
		err := DB.Select("id").Where("username = ?", event.AccountUsername).Take(&attempted).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) { return err }
		if err == nil { event.UserID = attempted.Id }
	}
	if event.UserID != 0 { participants = append(participants, event.UserID) }
	var peer model.Peer
	if event.PeerRowID != 0 || event.DeviceID != "" {
		var err error
		if event.PeerRowID != 0 {
			err = DB.Where("row_id = ?", event.PeerRowID).Take(&peer).Error
		} else {
			err = DB.Where("id = ?", event.DeviceID).Order("last_online_time DESC, row_id DESC").Take(&peer).Error
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) { return err }
	}
	if peer.RowId != 0 { event.target = &peer }
	if peer.UserId != 0 { participants = append(participants, peer.UserId) }
	if event.FromPeer != "" {
		var source model.Peer
		err := DB.Where("id = ?", event.FromPeer).Order("last_online_time DESC, row_id DESC").Take(&source).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) { return err }
		if source.RowId != 0 { event.source = &source }
		if source.UserId != 0 { participants = append(participants, source.UserId) }
	}
	if strings.HasPrefix(event.Code, "connection.") && event.ConnID != 0 {
		var audit model.AuditConn
		if event.audit != nil {
			audit = *event.audit
		} else {
			err := DB.Where("peer_id = ? AND conn_id = ?", event.DeviceID, event.ConnID).
				Order("id DESC").Take(&audit).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) { return err }
		}
		if audit.Id != 0 {
			event.audit = &audit
			if audit.FromPeer != "" { event.FromPeer = audit.FromPeer }
			if audit.Ip != "" { event.SourceIP = audit.Ip }
			if event.Reference == "" { event.Reference = fmt.Sprintf("connection:%d:%s", audit.Id, event.Code) }
			if audit.FromUserId != 0 { participants = append(participants, audit.FromUserId) }
			if audit.ToUserId != 0 { participants = append(participants, audit.ToUserId) }
		}
	}
	if len(participants) == 0 { return nil }
	return QueuePushForUsers(event, participants)
}

func pushText(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r == '\u2028' || r == '\u2029' { return ' ' }
		return r
	}, s))
}

func pushShort(s string, n int) string {
	r := []rune(pushText(s))
	if len(r) <= n { return string(r) }
	return string(r[:n-1]) + "…"
}

func pushLabel(peer model.Peer, id string) string {
	name := peer.Alias
	if name == "" { name = peer.Hostname }
	if name == "" { name = id }
	name = pushShort(name, 55)
	if id == "" || name == id { return name }
	return name + " (" + pushShort(id, 70) + ")"
}

func formatPushMessage(event PushEvent) (string, string, error) {
	name := pushEventName(event.Code)
	if name == "" { return "", "", nil }
	var target, source model.Peer
	if event.target != nil {
		target = *event.target
	} else if event.DeviceID != "" {
		err := DB.Where("id = ?", event.DeviceID).Order("last_online_time DESC, row_id DESC").Take(&target).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) { return "", "", err }
	}
	if event.source != nil && event.source.Id == event.FromPeer {
		source = *event.source
	} else if event.FromPeer != "" {
		err := DB.Where("id = ?", event.FromPeer).Order("last_online_time DESC, row_id DESC").Take(&source).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) { return "", "", err }
	}
	userIDs := make([]uint, 0, 3)
	for _, id := range []uint{event.UserID, target.UserId, source.UserId} {
		if id != 0 { userIDs = append(userIDs, id) }
	}
	userNames := make(map[uint]string, len(userIDs))
	if len(userIDs) != 0 {
		var accounts []model.User
		if err := DB.Select("id", "username").Where("id IN ?", userIDs).Find(&accounts).Error; err != nil {
			return "", "", err
		}
		for _, account := range accounts { userNames[account.Id] = account.Username }
	}
	targetLabel := pushLabel(target, event.DeviceID)
	sourceLabel := pushLabel(source, event.FromPeer)
	title := "[RustDesk · " + name + "]"
	if event.AccountUsername != "" { title += " " + pushShort(event.AccountUsername, 65) }
	if targetLabel != "" { title += " " + targetLabel }
	if sourceLabel != "" && strings.HasPrefix(event.Code, "connection.") {
		title += " ← " + sourceLabel
	}
	if event.SourceIP != "" && len([]rune(title)) < 160 {
		title += " · " + pushShort(event.SourceIP, 42) + "（" + GeoIPDescription(event.SourceIP) + "）"
	}
	lines := make([]string, 0, 20)
	appendField := func(key, value string) {
		value = pushText(value)
		if value != "" { lines = append(lines, key+"："+pushShort(value, 2000)) }
	}
	appendField("事件", name)
	appendField("设备", targetLabel)
	if event.FromPeer != "" { appendField("连接方设备", sourceLabel) }
	ip := pushText(event.SourceIP)
	if ip != "" { appendField("来源 IP", ip+"（"+GeoIPDescription(ip)+"）") }
	if name, ok := userNames[event.UserID]; ok {
		appendField("关联账户", fmt.Sprintf("%s (ID %d)", name, event.UserID))
	}
	if name, ok := userNames[target.UserId]; ok {
		appendField("设备所有者", fmt.Sprintf("%s (ID %d)", name, target.UserId))
	}
	if name, ok := userNames[source.UserId]; ok {
		appendField("连接方账户", fmt.Sprintf("%s (ID %d)", name, source.UserId))
	}
	appendField("发生时间", event.When.Local().Format("2006-01-02 15:04:05 -07:00"))
	appendField("设备主机名", target.Hostname)
	appendField("设备登录用户", target.Username)
	appendField("操作系统", target.Os)
	appendField("客户端版本", target.Version)
	if target.LastOnlineIp != "" && target.LastOnlineIp != ip {
		appendField("设备最近 IP", target.LastOnlineIp+"（"+GeoIPDescription(target.LastOnlineIp)+"）")
	}
	appendField("连接方主机名", source.Hostname)
	appendField("连接方系统用户", source.Username)
	if event.ConnID != 0 { appendField("连接编号", strconv.FormatInt(event.ConnID, 10)) }
	if strings.HasPrefix(event.Code, "connection.") && event.ConnID != 0 {
		var audit model.AuditConn
		if event.audit != nil {
			audit = *event.audit
		} else {
			err := DB.Where("peer_id = ? AND conn_id = ?", event.DeviceID, event.ConnID).
				Order("id DESC").Take(&audit).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) { return "", "", err }
		}
		if audit.Id != 0 {
			appendField("连接方登录名称", audit.FromName)
			appendField("会话编号", audit.SessionId)
			appendField("连接关联编号", audit.ConnAuditRef)
			if audit.PrimaryAuth != 0 { appendField("认证方式编号", strconv.Itoa(audit.PrimaryAuth)) }
			if audit.TwoFactor != 0 { appendField("双重认证编号", strconv.Itoa(audit.TwoFactor)) }
			if audit.CloseTime != 0 && event.Code == "connection.ended" {
				appendField("连接结束时间", time.Unix(audit.CloseTime, 0).Local().Format(time.RFC3339))
			}
		}
	}
	appendField("事件详情", event.Detail)
	body := strings.Join(lines, "\n")
	if len(body) > 12000 {
		r := []rune(body)
		if len(r) > 2500 { r = r[:2500] }
		body = string(r)
	}
	return pushShort(title, 245), body, nil
}
