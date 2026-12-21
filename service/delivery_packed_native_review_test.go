package service

// Test-only PG18/Timescale experiment. It never sends email or push and never
// uses any application/production connection. The existing model, claim and
// directory functions are used; no product model or schema migration is edited.
import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/internal/logrange"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/model/custom_types"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const reviewSeed = 20000
const reviewWrites = 800
const reviewFactor int64 = 100000000
const reviewOffset int64 = 50000000

var reviewClock = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// Explicit typed variant ID, NOT a parser of old freeform history.
// The fixed format also distinguishes the two HTTP providers and SMTP stage.
type reviewReason struct {
	Variant int64
	Status  int64
	Text    string
}

func reviewPacked(r reviewReason) *int32 {
	if r.Variant < 1 || r.Variant > 15 || r.Status < -reviewOffset || r.Status >= reviewOffset {
		return nil
	}
	integer := int32(r.Variant*reviewFactor + r.Status + reviewOffset)
	return &integer
}
func reviewReasons(mail bool, i int) reviewReason {
	if i%13 == 0 {
		return reviewReason{0, 0, "投递失败（无已分类的错误详情）"}
	}
	if i%17 == 0 {
		return reviewReason{8, 999999999, "Server酱返回错误码 999999999"}
	}
	common := []reviewReason{
		{1, 0, "DNS 解析失败"}, {2, 0, "请求超时"}, {3, 0, "TLS 验证或协商失败"},
		{4, 0, "无法连接"}, {11, 0, "请求已取消"},
	}
	if mail {
		common = append(common, reviewReason{9, 550, "SMTP 拒绝（状态 550）"}, reviewReason{12, 0, "SMTP 不支持 STARTTLS"}, reviewReason{15, 0, "SMTP 邮件服务未启用"})
	} else {
		common = append(common, reviewReason{5, 503, "MessagePusher HTTP 503"}, reviewReason{6, 429, "Server酱 HTTP 429"}, reviewReason{7, 502, "webhook HTTP 502"}, reviewReason{8, -17, "Server酱返回错误码 -17"}, reviewReason{10, 0, "目标端口无效"}, reviewReason{13, 0, "目标地址不符合策略"}, reviewReason{14, 0, "未配置 SMTP"})
	}
	return common[i%len(common)]
}

const reviewExpr = `CASE WHEN delivery_result IS NULL THEN last_error_legacy ELSE CASE delivery_result/100000000
 WHEN 1 THEN 'DNS 解析失败' WHEN 2 THEN '请求超时' WHEN 3 THEN 'TLS 验证或协商失败' WHEN 4 THEN '无法连接'
 WHEN 5 THEN 'MessagePusher HTTP '||(delivery_result%100000000-50000000)::text
 WHEN 6 THEN 'Server酱 HTTP '||(delivery_result%100000000-50000000)::text
 WHEN 7 THEN 'webhook HTTP '||(delivery_result%100000000-50000000)::text
 WHEN 8 THEN 'Server酱返回错误码 '||(delivery_result%100000000-50000000)::text
 WHEN 9 THEN 'SMTP 拒绝（状态 '||(delivery_result%100000000-50000000)::text||'）'
 WHEN 10 THEN '目标端口无效' WHEN 11 THEN '请求已取消' WHEN 12 THEN 'SMTP 不支持 STARTTLS'
 WHEN 13 THEN '目标地址不符合策略' WHEN 14 THEN '未配置 SMTP' WHEN 15 THEN 'SMTP 邮件服务未启用'
 ELSE last_error_legacy END END`

// In the candidate shape the old external read field is generated, not written.
// A concrete wrapper tests GORM schema/mapping without editing product types.
type reviewPush struct {
	model.PushDelivery `gorm:"embedded"`
	LastError          string `json:"last_error" gorm:"column:last_error;->;-:migration"`
	Legacy             string `json:"-" gorm:"column:last_error_legacy;type:text;not null;default:''"`
	Result             *int32 `json:"-" gorm:"column:delivery_result;type:integer"`
}

func (reviewPush) TableName() string { return "push_deliveries" }

type reviewMail struct {
	model.NotificationDelivery `gorm:"embedded"`
	LastError                  string `json:"last_error" gorm:"column:last_error;->;-:migration"`
	Legacy                     string `json:"-" gorm:"column:last_error_legacy;type:text;not null;default:''"`
	Result                     *int32 `json:"-" gorm:"column:delivery_result;type:integer"`
}

func (reviewMail) TableName() string { return "notification_deliveries" }

func reviewMust(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func reviewGorm(t *testing.T, raw string) *gorm.DB {
	t.Helper()
	db, e := gorm.Open(postgres.Open(raw), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent), NowFunc: func() time.Time { return reviewClock }})
	reviewMust(t, e)
	pool, e := db.DB()
	reviewMust(t, e)
	pool.SetMaxOpenConns(8)
	pool.SetMaxIdleConns(8)
	return db
}
func reviewTable(mail bool) (string, interface{}, int) {
	if mail {
		return "notification_deliveries", &model.NotificationDelivery{}, 3
	}
	return "push_deliveries", &model.PushDelivery{}, pushMaxAttempts
}
func reviewTime() model.TimeModel {
	return model.TimeModel{CreatedAt: custom_types.AutoTime(reviewClock), UpdatedAt: custom_types.AutoTime(reviewClock)}
}
func reviewSeedTables(t *testing.T, db *gorm.DB, rate int) {
	t.Helper()
	reviewMust(t, db.AutoMigrate(&model.PushDelivery{}, &model.NotificationDelivery{}))
	ps := make([]model.PushDelivery, reviewSeed)
	ms := make([]model.NotificationDelivery, reviewSeed)
	for i := 1; i <= reviewSeed; i++ {
		status, detail, attempt, locked := "sent", "", 1, int64(0)
		if i <= reviewWrites {
			status = "sending"
			attempt = 0
			locked = reviewClock.Unix()
			if i%2 == 0 {
				attempt = pushMaxAttempts - 1
			}
		}
		if i > reviewWrites && i%5 == 0 {
			status = "failed"
			detail = "旧记录：未分类，原值 ✨"
			attempt = pushMaxAttempts
		}
		if i > reviewWrites && i%97 == 0 {
			status = "failed"
			detail = "请求超时"
			attempt = pushMaxAttempts
		}
		base := model.IdModel{Id: uint(i)}
		ps[i-1] = model.PushDelivery{IdModel: base, ChannelId: uint(i%4 + 1), UserId: 1, EventType: "synthetic", EventKey: fmt.Sprint(i), Title: "synthetic title", Body: "synthetic delivery body", Status: status, Attempts: attempt, NextAttemptAt: reviewClock.Unix(), LockedAt: locked, LastError: detail, TimeModel: reviewTime()}
		if i <= reviewWrites && i%2 == 0 {
			attempt = 2
		}
		if i > reviewWrites && status == "failed" {
			attempt = 3
		}
		ms[i-1] = model.NotificationDelivery{IdModel: base, EventType: "synthetic", EventKey: fmt.Sprint(i), Recipient: "fixture@example.invalid", Subject: "synthetic subject", Body: "synthetic delivery body", Status: status, Attempts: attempt, NextAttemptAt: reviewClock.Unix(), LockedAt: locked, LastError: detail, TimeModel: reviewTime()}
	}
	reviewMust(t, db.CreateInBatches(&ps, 250).Error)
	reviewMust(t, db.CreateInBatches(&ms, 250).Error)
}
func reviewMigration(t *testing.T, db *gorm.DB) {
	t.Helper()
	for _, mail := range []bool{false, true} {
		table, _, _ := reviewTable(mail)
		var beforeHash string
		reviewMust(t, db.Raw("SELECT md5(string_agg(ROW(id,last_error)::text,E'\\n' ORDER BY id)) FROM "+table).Scan(&beforeHash).Error)
		reviewMust(t, db.Transaction(func(tx *gorm.DB) error {
			for _, q := range []string{
				"ALTER TABLE " + table + " RENAME COLUMN last_error TO last_error_legacy",
				"ALTER TABLE " + table + " ALTER COLUMN last_error_legacy SET DEFAULT ''",
				"ALTER TABLE " + table + " ADD COLUMN delivery_result integer",
				"ALTER TABLE " + table + " ADD COLUMN last_error text GENERATED ALWAYS AS (" + reviewExpr + ") VIRTUAL",
				"ALTER TABLE " + table + " ADD CONSTRAINT packed_review_valid CHECK (delivery_result IS NULL OR (delivery_result/100000000 BETWEEN 1 AND 15 AND last_error_legacy=''))",
				"CREATE VIEW " + table + "_packed_readable WITH (security_invoker=true) AS SELECT id,delivery_result/100000000 AS variant,last_error FROM " + table,
			} {
				if r := tx.Exec(q); r.Error != nil {
					return r.Error
				}
			}
			return nil
		}))
		var count int64
		reviewMust(t, db.Raw("SELECT count(*) FROM "+table+" WHERE delivery_result IS NOT NULL OR last_error IS DISTINCT FROM last_error_legacy").Scan(&count).Error)
		if count != 0 {
			t.Fatal("historical values guessed or changed")
		}
		var afterHash string
		reviewMust(t, db.Raw("SELECT md5(string_agg(ROW(id,last_error)::text,E'\\n' ORDER BY id)) FROM "+table).Scan(&afterHash).Error)
		if beforeHash != afterHash {
			t.Fatal("legacy text read digest differs")
		}
	}
	for _, m := range []interface{}{&reviewPush{}, &reviewMail{}} {
		stmt := &gorm.Statement{DB: db}
		reviewMust(t, stmt.Parse(m))
		field := stmt.Schema.LookUpField("LastError")
		if field == nil || !field.Readable || field.Creatable || field.Updatable || !field.IgnoreMigration {
			t.Fatal("GORM generated field mapping not compatible")
		}
	}
	reviewMust(t, db.AutoMigrate(&reviewPush{}, &reviewMail{}))
	for _, mail := range []bool{false, true} {
		table, _, _ := reviewTable(mail)
		var kind string
		reviewMust(t, db.Raw("SELECT attgenerated::text FROM pg_attribute WHERE attrelid=?::regclass AND attname='last_error'", table).Scan(&kind).Error)
		if kind != "v" {
			t.Fatal("GORM migration changed virtual field")
		}
	}
}

// The fresh new enqueue is normal GORM creation; named old SQL reads still
// reproduce the previous text, while legacy direct SQL writing cannot continue.
func reviewEnqueue(t *testing.T, db *gorm.DB, packed bool) {
	t.Helper()
	p := model.PushDelivery{IdModel: model.IdModel{Id: reviewSeed + 1}, ChannelId: 1, UserId: 1, EventType: "synthetic", EventKey: "fresh", Title: "synthetic", Body: "fresh", Status: "pending", TimeModel: reviewTime()}
	m := model.NotificationDelivery{IdModel: model.IdModel{Id: reviewSeed + 1}, EventType: "synthetic", EventKey: "fresh", Recipient: "fixture@example.invalid", Subject: "synthetic", Body: "fresh", Status: "pending", TimeModel: reviewTime()}
	if packed {
		reviewMust(t, db.Create(&reviewPush{PushDelivery: p}).Error)
		reviewMust(t, db.Create(&reviewMail{NotificationDelivery: m}).Error)
	} else {
		reviewMust(t, db.Create(&p).Error)
		reviewMust(t, db.Create(&m).Error)
	}
	for _, mail := range []bool{false, true} {
		table, _, _ := reviewTable(mail)
		var text string
		reviewMust(t, db.Raw("SELECT last_error FROM "+table+" WHERE id=?", reviewSeed+1).Scan(&text).Error)
		if text != "" {
			t.Fatal("fresh enqueue error not empty")
		}
		if packed {
			if e := db.Exec("UPDATE "+table+" SET last_error='' WHERE id=?", reviewSeed+1).Error; e == nil {
				t.Fatal("old direct writer unexpectedly accepted")
			}
		}
	}
}

type reviewStats struct {
	Calls int64
	WAL   int64
	Exec  float64
	Hit   int64
	Read  int64
}

func reviewCounters(t *testing.T, db *gorm.DB, table string, reads bool) reviewStats {
	t.Helper()
	var v reviewStats
	pattern := "UPDATE \"" + table + "\"%"
	if reads {
		pattern = "SELECT %FROM \"" + table + "\"%"
	}
	reviewMust(t, db.Raw("SELECT COALESCE(sum(calls),0)::bigint AS calls,COALESCE(sum(wal_bytes),0)::bigint AS wal,COALESCE(sum(total_exec_time),0)::double precision AS exec,COALESCE(sum(shared_blks_hit),0)::bigint AS hit,COALESCE(sum(shared_blks_read),0)::bigint AS read FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database()) AND query LIKE ?", pattern).Scan(&v).Error)
	return v
}
func reviewDiff(a, b reviewStats) reviewStats {
	return reviewStats{a.Calls - b.Calls, a.WAL - b.WAL, a.Exec - b.Exec, a.Hit - b.Hit, a.Read - b.Read}
}
func reviewEqualHash(value interface{}) string {
	b, e := json.Marshal(value)
	if e != nil {
		panic(e)
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func reviewErrorValues(values map[string]interface{}, packed bool, reason *reviewReason, previousPacked bool) {
	detail := ""
	var code *int32
	if reason != nil {
		detail = reason.Text
		if packed {
			code = reviewPacked(*reason)
			if code != nil {
				detail = ""
			}
		}
	}
	if packed {
		values["last_error_legacy"] = detail
		if code != nil || previousPacked {
			values["delivery_result"] = code
		}
	} else {
		values["last_error"] = detail
	}
}
func reviewOne(t *testing.T, db *gorm.DB, mail, packed bool, rate int) map[string]interface{} {
	t.Helper()
	table, _, max := reviewTable(mail)
	// Synthetic new prior failures only; never parse or reclassify seeded old history.
	for i := 10; i <= reviewWrites; i += 10 {
		r := reviewReasons(mail, i)
		values := map[string]interface{}{}
		reviewErrorValues(values, packed, &r, false)
		_, m, _ := reviewTable(mail)
		reviewMust(t, db.Model(m).Where("id = ?", i).Updates(values).Error)
	}
	reviewMust(t, db.Exec("VACUUM (ANALYZE) "+table).Error)
	before := reviewCounters(t, db, table, false)
	times := make([]float64, reviewWrites)
	failed := []uint{}
	var retryMu sync.Mutex
	errs := make(chan error, 4)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for worker := 0; worker < 4; worker++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			<-start
			for i := w + 1; i <= reviewWrites; i += 4 {
				attempts := 0
				if i%2 == 0 {
					attempts = max - 1
				}
				values := map[string]interface{}{"attempts": attempts + 1, "locked_at": int64(0)}
				var reason *reviewReason
				// Deterministic equal distribution and terminal/retry state in both arms.
				if (i*37)%100 < rate {
					r := reviewReasons(mail, i)
					reason = &r
					if attempts+1 >= max {
						values["status"] = "failed"
						retryMu.Lock()
						failed = append(failed, uint(i))
						retryMu.Unlock()
					} else {
						values["status"] = "retry"
						if mail {
							values["next_attempt_at"] = reviewClock.Unix() + int64(60*(attempts+1))
						} else {
							values["next_attempt_at"] = reviewClock.Unix() + int64(10*(1<<attempts))
						}
					}
				} else {
					values["status"] = "sent"
					values["sent_at"] = reviewClock.Unix()
				}
				prev := i%10 == 0 && reviewPacked(reviewReasons(mail, i)) != nil
				reviewErrorValues(values, packed, reason, prev)
				_, m, _ := reviewTable(mail)
				at := time.Now()
				r := activeDeliveryClaim(m, uint(i), attempts, reviewClock.Unix()).Updates(values)
				times[i-1] = float64(time.Since(at).Nanoseconds()) / 1e6
				if r.Error != nil || r.RowsAffected != 1 {
					errs <- fmt.Errorf("terminal update count=%d error=%v", r.RowsAffected, r.Error)
					return
				}
			}
		}(worker)
	}
	close(start)
	wg.Wait()
	close(errs)
	for e := range errs {
		reviewMust(t, e)
	}
	sort.Slice(failed, func(i, j int) bool { return failed[i] < failed[j] })
	// Include manual retries on real new classified failed rows, and legacy rows.
	if len(failed) > 40 {
		failed = failed[:40]
	}
	for i := reviewWrites + 1; len(failed) < 40 && i <= reviewSeed; i++ {
		if i%5 == 0 || i%97 == 0 {
			failed = append(failed, uint(i))
		}
	}
	if len(failed) != 40 {
		t.Fatal("missing ordinary retry fixtures")
	}
	retryTimes := make([]float64, 0, len(failed))
	for _, id := range failed {
		values := map[string]interface{}{"status": "pending", "attempts": 0, "next_attempt_at": int64(0)}
		if mail {
			values["next_attempt_at"] = reviewClock.Unix()
		}
		prev := id <= reviewWrites && reviewPacked(reviewReasons(mail, int(id))) != nil
		reviewErrorValues(values, packed, nil, prev)
		_, m, _ := reviewTable(mail)
		q := db.Model(m).Where("id = ? AND status = ?", id, "failed")
		if !mail {
			q = q.Where("user_id = ?", 1)
		}
		at := time.Now()
		r := q.Updates(values)
		retryTimes = append(retryTimes, float64(time.Since(at).Nanoseconds())/1e6)
		reviewMust(t, r.Error)
		if r.RowsAffected != 1 {
			t.Fatal("manual retry count")
		}
	}
	after := reviewCounters(t, db, table, false)
	cost := reviewDiff(after, before)
	if cost.Calls != reviewWrites+int64(len(failed)) {
		t.Fatalf("exact UPDATE calls: %+v", cost)
	}
	var stored int64
	reviewMust(t, db.Raw("SELECT pg_total_relation_size(?::regclass)", table).Scan(&stored).Error)
	var count int64
	reviewMust(t, db.Table(table).Count(&count).Error)
	if count != reviewSeed+1 {
		t.Fatal("row count")
	}
	var digest string
	reviewMust(t, db.Raw("SELECT md5(string_agg(ROW(id,status,attempts,next_attempt_at,locked_at,sent_at,last_error)::text,E'\\n' ORDER BY id)) FROM "+table).Scan(&digest).Error)
	readBefore := reviewCounters(t, db, table, true)
	readTimes := map[string][]float64{}
	readHash := map[string]string{}
	bounds := logrange.Range{FromSet: true, ToSet: true, From: reviewClock.Add(-time.Hour), To: reviewClock.Add(time.Hour)}
	for _, order := range []string{"id", "last_error"} {
		for k := 0; k < 24; k++ {
			direction := "asc"
			if k%2 == 1 {
				direction = "desc"
			}
			at := time.Now()
			var rows interface{}
			var total int64
			var e error
			page := uint(1 + k%3)
			if mail {
				rows, total, e = ListNotificationDeliveriesInRange(page, 50, bounds, order, direction)
			} else {
				rows, total, e = ListPushDeliveriesInRange(1, page, 50, bounds, order, direction)
			}
			readTimes[order] = append(readTimes[order], float64(time.Since(at).Nanoseconds())/1e6)
			reviewMust(t, e)
			if total != reviewSeed+1 {
				t.Fatal("read total")
			}
			readHash[fmt.Sprintf("%s-%d", order, k)] = reviewEqualHash(rows)
		}
	}
	readCost := reviewDiff(reviewCounters(t, db, table, true), readBefore)
	if readCost.Calls != 96 {
		t.Fatalf("exact original Count+Find read calls: %+v", readCost)
	}
	// Same original indices, no candidate index added.
	var indexes []string
	reviewMust(t, db.Raw("SELECT indexdef FROM pg_indexes WHERE schemaname='public' AND tablename=? ORDER BY indexname", table).Scan(&indexes).Error)
	return map[string]interface{}{"table": table, "rate": rate, "writes": times, "manual": retryTimes, "reads": readTimes, "result_digest": digest, "read_digest": reviewEqualHash(readHash), "indexes": reviewEqualHash(indexes), "cost": cost, "read_cost": readCost, "bytes": stored}
}

func TestPackedDeliveryResultNative(t *testing.T) {
	raw := os.Getenv("RUSTDESK_TEST_PACKED_DELIVERY_DSN")
	if raw == "" {
		t.Skip("separate isolated native PG18 fixture only")
	}
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Fatal("CI only")
	}
	u, e := url.Parse(raw)
	reviewMust(t, e)
	if u.Hostname() != "127.0.0.1" || u.Path != "/postgres" {
		t.Fatal("disposable loopback control only")
	}
	control := reviewGorm(t, raw)
	defer func() {
		pool, _ := control.DB()
		if pool != nil {
			pool.Close()
		}
	}()
	old := DB
	defer func() { DB = old }()
	order := []bool{false, true, true, false, true, false, false, true}
	for _, rate := range []int{0, 10, 50} {
		for arm, packed := range order {
			name := fmt.Sprintf("rd_delivery_review_%d_%d", rate, arm)
			reviewMust(t, control.Exec("CREATE DATABASE "+name+" TEMPLATE template0").Error)
			target := *u
			target.Path = "/" + name
			db := reviewGorm(t, target.String())
			DB = db
			reviewMust(t, db.Exec("CREATE EXTENSION timescaledb").Error)
			reviewMust(t, db.Exec("CREATE EXTENSION pg_stat_statements").Error)
			var actual string
			reviewMust(t, db.Raw("SELECT current_database()").Scan(&actual).Error)
			if actual != name {
				t.Fatal("wrong fixture")
			}
			var ver int
			reviewMust(t, db.Raw("SELECT current_setting('server_version_num')::integer").Scan(&ver).Error)
			if ver < 180000 || ver >= 190000 {
				t.Fatal("PG18 only")
			}
			reviewSeedTables(t, db, rate)
			if packed {
				reviewMigration(t, db)
			}
			reviewEnqueue(t, db, packed)
			for _, mail := range []bool{false, true} {
				result := reviewOne(t, db, mail, packed, rate)
				result["packed"] = packed
				result["arm"] = arm
				b, e := json.Marshal(result)
				reviewMust(t, e)
				fmt.Println("DELIVERY_PACKED_RECEIPT " + string(b))
			}
			pool, e := db.DB()
			reviewMust(t, e)
			reviewMust(t, pool.Close())
		}
	}
}
