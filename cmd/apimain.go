package main

import (
 "context"
	"errors"
	"strings"
	"fmt"
	"github.com/go-redis/redis/v8"
	"os"
	"strconv"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http"
	"github.com/lejianwen/rustdesk-api/v2/lib/cache"
	"github.com/lejianwen/rustdesk-api/v2/lib/jwt"
	"github.com/lejianwen/rustdesk-api/v2/lib/lock"
	"github.com/lejianwen/rustdesk-api/v2/lib/logger"
	"github.com/lejianwen/rustdesk-api/v2/lib/orm"
	"github.com/lejianwen/rustdesk-api/v2/lib/upload"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/lejianwen/rustdesk-api/v2/utils"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"github.com/spf13/cobra"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	gLogger "gorm.io/gorm/logger"
)

const DatabaseVersion = 297

// @title 管理系统API
// @version 1.0
// @description 接口
// @basePath /api
// @securityDefinitions.apikey token
// @in header
// @name api-token
// @securitydefinitions.apikey BearerAuth
// @in header
// @name Authorization

var rootCmd = &cobra.Command{
	Use:   "apimain",
	Short: "RUSTDESK API SERVER",
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		return InitGlobal()
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		global.Logger.Info("API SERVER START")
		return http.ApiInit()
	},
}

var resetPwdCmd = &cobra.Command{
	Use:     "reset-admin-pwd [pwd]",
	Example: "reset-admin-pwd 123456",
	Short:   "Reset Admin Password",
	Args:    cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		pwd := args[0]
		admin := service.AllService.UserService.InfoById(1)
		if admin.Id == 0 {
			global.Logger.Warn("user not found! ")
			return
		}
		err := service.AllService.UserService.UpdatePassword(admin, pwd)
		if err != nil {
			global.Logger.Error("reset password fail! ", err)
			return
		}
		global.Logger.Info("reset password success! ")
	},
}
var resetUserPwdCmd = &cobra.Command{
	Use:     "reset-pwd [userId] [pwd]",
	Example: "reset-pwd 2 123456",
	Short:   "Reset User Password",
	Args:    cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		userId := args[0]
		pwd := args[1]
		uid, err := strconv.Atoi(userId)
		if err != nil {
			global.Logger.Warn("userId must be int!")
			return
		}
		if uid <= 0 {
			global.Logger.Warn("userId must be greater than 0! ")
			return
		}
		u := service.AllService.UserService.InfoById(uint(uid))
		if u.Id == 0 {
			global.Logger.Warn("user not found! ")
			return
		}
		err = service.AllService.UserService.UpdatePassword(u, pwd)
		if err != nil {
			global.Logger.Warn("reset password fail! ", err)
			return
		}
		global.Logger.Info("reset password success!")
	},
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&global.ConfigPath, "config", "c", "./conf/config.yaml", "choose config file")
	rootCmd.AddCommand(resetPwdCmd, resetUserPwdCmd)
}
func main() {
	err:=rootCmd.Execute()
	workersStopped := service.StopServiceWorkers(30*time.Second)
	if !workersStopped && global.Logger != nil {
		global.Logger.Warn("background workers did not finish before shutdown")
	}
	if workersStopped && global.DB!=nil {
		if connection,dbErr:=global.DB.DB();dbErr==nil {
			if closeErr:=connection.Close();closeErr!=nil && global.Logger!=nil {
				global.Logger.WithError(closeErr).Warn("database close failed")
			}
		}
	}
	if global.LoginLimiter!=nil {global.LoginLimiter.Close()}
	if closer,ok:=global.Cache.(interface{Close() error});ok {_=closer.Close()}
	if global.Redis!=nil {_=global.Redis.Close()}
	if service.FileStorage != nil { service.FileStorage.Close() }
	if err != nil && global.Logger != nil {
		global.Logger.Error(err)
	}
	diagnosticsCtx, cancelDiagnostics := context.WithTimeout(context.Background(), logger.ShutdownTimeout)
	_ = logger.Shutdown(diagnosticsCtx)
	cancelDiagnostics()
	if err != nil {
		os.Exit(1)
	}
}

func InitGlobal() error {
	//配置解析
	global.Viper = config.Init(&global.Config, global.ConfigPath)

	//日志
	global.Logger = logger.New(&logger.Config{
		Path:         global.Config.Logger.Path,
		Level:        global.Config.Logger.Level,
		ReportCaller: global.Config.Logger.ReportCaller,
	})

	global.InitI18n()

	// Reject legacy drivers and ordinary PostgreSQL before migrations or workers.
	var err error
	global.DB, err = openRuntimeDatabase(global.Config, global.Logger)
	if err != nil {
		return err
	}
	if err := migrateRuntimeDatabase(global.DB); err != nil {
		return fmt.Errorf("database startup migration: %w", err)
	}
	service.DB = global.DB
	if err := service.LoadConfiguredSettings(&global.Config); err != nil { return fmt.Errorf("load application settings: %w", err) }
	if err := service.ConfigureFileStorage(global.Config.Storage); err != nil { return err }
	if err := initOptionalCache(); err != nil { return err }
	//validator
	global.ApiInitValidator()

	//oss
	global.Oss = &upload.Oss{
		AccessKeyId:     global.Config.Oss.AccessKeyId,
		AccessKeySecret: global.Config.Oss.AccessKeySecret,
		Host:            global.Config.Oss.Host,
		CallbackUrl:     global.Config.Oss.CallbackUrl,
		ExpireTime:      global.Config.Oss.ExpireTime,
		MaxByte:         global.Config.Oss.MaxByte,
	}

	//jwt
	//fmt.Println(global.Config.Jwt.PrivateKey)
	global.Jwt = jwt.NewJwt(global.Config.Jwt.Key, global.Config.Jwt.ExpireDuration)
	//locker
	global.Lock = lock.NewLocal()

	//service
	service.New(&global.Config, global.DB, global.Logger, global.Jwt, global.Lock)

	global.LoginLimiter = utils.NewLoginLimiter(utils.SecurityPolicy{
		CaptchaThreshold: global.Config.App.CaptchaThreshold,
		BanThreshold:     global.Config.App.BanThreshold,
		AttemptsWindow:   10 * time.Minute,
		BanDuration:      30 * time.Minute,
	})
	global.LoginLimiter.RegisterProvider(utils.B64StringCaptchaProvider{})
    if redisCache, ok := global.Cache.(*cache.RedisCache); ok {
        global.LoginLimiter.UseRedis(redisCache.Client())
    } else if global.Redis != nil {
        global.LoginLimiter.UseRedis(global.Redis)
    }
	service.StartAuditMaintenance()
	service.StartSessionMaintenance()
	service.StartNotificationWorker()
	service.StartPushWorker()
	service.StartClientBuildWorker()
	if fileCache, ok := global.Cache.(*cache.FileCache); ok {
		service.StartFileCacheMaintenance(fileCache)
	}
	return nil
}

func openRuntimeDatabase(cfg config.Config, logwriter gLogger.Writer) (*gorm.DB, error) {
	dsn, err := cfg.TimescaleDSN()
	if err != nil {
		return nil, err
	}
	return orm.OpenTimescaleDB(&orm.PostgresqlConfig{
		Dsn:          dsn,
		MaxIdleConns: cfg.Gorm.MaxIdleConns,
		MaxOpenConns: cfg.Gorm.MaxOpenConns,
	}, logwriter)
}

func migrateRuntimeDatabase(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		// Only this database/app is locked. Concurrent new-version starters
		// either see a complete prior migration or fail without partial writes.
		if err := tx.Exec("SET LOCAL lock_timeout = '15s'").Error; err != nil {
			return fmt.Errorf("set migration lock timeout: %w", err)
		}
		if err := tx.Exec("SELECT pg_catalog.pg_advisory_xact_lock(1919510372, 1)").Error; err != nil {
			return fmt.Errorf("lock RustDesk API schema migration: %w", err)
		}
		return databaseAutoUpdate(tx)
	})
}

const defaultMemoryCacheBytes = 32 * 1024 * 1024

func redisConnectionOptions(addr, password string, db int) *redis.Options {
    return &redis.Options{
        Addr: addr, Password: password, DB: db,
        DialTimeout: 2 * time.Second,
        ReadTimeout: 2 * time.Second,
        WriteTimeout: 2 * time.Second,
    }
}

// initOptionalCache enables Redis when an address is configured and otherwise
// uses a bounded, expiring in-memory cache. Both Redis settings are supported.
func initOptionalCache() error {
    cfg := global.Config
    cacheType := strings.ToLower(strings.TrimSpace(cfg.Cache.Type))
    cacheAddr := strings.TrimSpace(cfg.Cache.RedisAddr)
    sharedAddr := strings.TrimSpace(cfg.Redis.Addr)
    sharedPassword, sharedDB := cfg.Redis.Password, cfg.Redis.Db

    if sharedAddr == "" && (cacheType == "" || cacheType == cache.TypeRedis) && cacheAddr != "" {
        sharedAddr = cacheAddr
        sharedPassword, sharedDB = cfg.Cache.RedisPwd, cfg.Cache.RedisDb
    }
    global.Redis = nil
    if sharedAddr != "" {
        global.Redis = redis.NewClient(redisConnectionOptions(sharedAddr, sharedPassword, sharedDB))
    }

    switch cacheType {
    case "", cache.TypeMem:
        if cacheType == "" && global.Redis != nil {
            global.Cache = cache.WrapRedis(global.Redis)
        } else {
            global.Cache = cache.NewMemoryCache(defaultMemoryCacheBytes)
        }
    case cache.TypeRedis:
        if cacheAddr == "" {
            if global.Redis != nil {
                global.Cache = cache.WrapRedis(global.Redis)
            } else {
                global.Cache = cache.NewMemoryCache(defaultMemoryCacheBytes)
                if global.Logger != nil {
                    global.Logger.Warn("Redis cache selected without an address; using in-memory cache")
                }
            }
        } else if global.Redis != nil && cacheAddr == sharedAddr &&
            cfg.Cache.RedisPwd == sharedPassword && cfg.Cache.RedisDb == sharedDB {
            global.Cache = cache.WrapRedis(global.Redis)
        } else {
            global.Cache = cache.NewRedis(redisConnectionOptions(
                cacheAddr, cfg.Cache.RedisPwd, cfg.Cache.RedisDb))
        }
    case cache.TypeFile:
        directory := cfg.Cache.FileDir
        if directory == "" { directory = "./data/cache" }
        if err := os.MkdirAll(directory, 0700); err != nil {
            return fmt.Errorf("prepare file cache directory: %w", err)
        }
        fileCache := cache.NewFileCache()
        fileCache.SetDir(directory)
        global.Cache = fileCache
        global.Config.Cache.FileDir = directory
    default:
        return fmt.Errorf("unsupported cache type %q", cfg.Cache.Type)
    }
    return nil
}

// databaseMigrationModels contains every table maintained by the application.
// The same list is used to detect missing schema changes after an upgrade.
var databaseMigrationModels = []interface{}{
&model.Version{},
		&model.User{},
		&model.UserToken{},
		&model.Tag{},
		&model.AddressBook{},
		&model.Peer{},
		&model.Group{},
		&model.GroupMembership{},
		&model.GroupAnchor{},
		&model.Contact{},
		&model.UserThird{},
		&model.Oauth{},
		&model.LoginLog{},
		&model.ShareRecord{},
		&model.AuditConn{},
		&model.AuditFile{},
		&model.AuditAlarm{},
		&model.AuditEventNonce{},
		&model.AuditOperation{},
		&model.AuditRetentionPolicy{},
		&model.DevicePolicy{},
		&model.DevicePolicyAssignment{},
		&model.DevicePolicyUserAssignment{},
		&model.DevicePolicyGroupAssignment{},
		&model.DeviceDeployment{},
		&model.DeviceActiveConnection{},
		&model.DeviceDisconnectRequest{},
		&model.APIToken{},
		&model.SMTPSetting{},
		&model.NotificationSetting{},
		&model.NotificationDelivery{},
		&model.PushChannel{},
		&model.PushDelivery{},
		&model.PushPresence{},
		&model.PushEventOutbox{},
		&model.NotificationEventOutbox{},
		&model.ClientBuildProfile{},
		&model.ClientBuildTask{},
		&model.PasswordResetToken{},
		&model.UserInvitation{},
		&model.UserTOTP{},
		&model.TOTPRecoveryCode{},
		&model.TOTPLoginChallenge{},
		&model.EmailLoginSetting{},
		&model.EmailCodeChallenge{},
        &model.UserPasskey{},
        &model.UserPasskeyHandle{},
        &model.UserPasskeyChallenge{},
		&model.RelayNode{},
		&model.ControlRole{},
		&model.ControlRoleAssignment{},
		&model.AdminRole{},
		&model.AdminRoleAssignment{},
		&model.AccessRule{},
		&model.AddressBookCollection{},
		&model.AddressBookCollectionRule{},
		&model.ServerCmd{},
		&model.DeviceGroup{},
		&model.SystemSettingOverride{},
		&model.SystemSettingRevision{},
		&model.SystemSettingHistory{},
}

// databaseSchemaNeedsMigration verifies the tables, columns, and indexes that
// AutoMigrate manages. A missing migration version increment can then be
// repaired automatically without changing stored application records.
func databaseSchemaNeedsMigration(db *gorm.DB) (bool, error) {
	for _, entity := range databaseMigrationModels {
		if !db.Migrator().HasTable(entity) {
			return true, nil
		}
		statement := &gorm.Statement{DB: db}
		if err := statement.Parse(entity); err != nil {
			return false, fmt.Errorf("inspect database model %T: %w", entity, err)
		}
		columns, err := db.Migrator().ColumnTypes(entity)
		if err != nil {
			return false, fmt.Errorf("inspect columns for %s: %w", statement.Schema.Table, err)
		}
		existing := make(map[string]bool, len(columns))
		for _, column := range columns {
			existing[strings.ToLower(column.Name())] = true
			if _, ok := entity.(*model.AuditFile); ok && db.Dialector.Name() == "postgres" && auditFileTextColumn(column.Name()) && !strings.EqualFold(column.DatabaseTypeName(), "text") {
				return true, nil
			}
			if _, ok := entity.(*model.ClientBuildTask); ok && db.Dialector.Name() == "postgres" && strings.EqualFold(column.Name(), "sha256") && !strings.EqualFold(column.DatabaseTypeName(), "bytea") {
				return true, nil
			}
		}
		if _, ok := entity.(*model.ClientBuildTask); ok && db.Dialector.Name() == "postgres" && !db.Migrator().HasConstraint(entity, "client_build_digest_valid") {
			return true, nil
		}
		for _, field := range statement.Schema.Fields {
			if field.DBName != "" && !field.IgnoreMigration && !existing[strings.ToLower(field.DBName)] {
				return true, nil
			}
		}
		for _, index := range statement.Schema.ParseIndexes() {
			if !db.Migrator().HasIndex(entity, index.Name) {
				return true, nil
			}
		}
	}
	return false, nil
}

func DatabaseAutoUpdate() error {
	return databaseAutoUpdate(global.DB)
}

func databaseAutoUpdate(db *gorm.DB) error {
	version := DatabaseVersion

	if !db.Migrator().HasTable(&model.Version{}) {
		return bootstrapDatabase(db, uint(version))
	}
	var v model.Version
	if err := db.Last(&v).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errMissingMigrationHistory
		}
		return fmt.Errorf("read database migration version: %w", err)
	}
	if v.Version > uint(version) {
		return fmt.Errorf("database schema version %d is newer than supported version %d", v.Version, version)
	}
	needsMigration := v.Version < uint(version)
	if !needsMigration {
		var err error
		needsMigration, err = databaseSchemaNeedsMigration(db)
		if err != nil {
			return fmt.Errorf("inspect database schema: %w", err)
		}
	}
	if needsMigration {
		if err := migrateDatabase(db, uint(version), false); err != nil {
			return err
		}
	}
	return service.CleanGroupAnchors(db)
}

var errMissingMigrationHistory = errors.New("existing application tables have no migration history; verify the database target and restore a consistent backup, or use a separate empty database for a new installation")

func bootstrapDatabase(db *gorm.DB, version uint) error {
	initialize := func(tx *gorm.DB) error {
		// Missing metadata alone is not proof that seeding is safe.
		names, err := tx.Migrator().GetTables()
		if err != nil {
			return fmt.Errorf("inspect tables before initialization: %w", err)
		}
		existing := make(map[string]bool, len(names))
		for _, name := range names {
			existing[strings.ToLower(name)] = true
		}
		for _, entity := range databaseMigrationModels {
			stmt := &gorm.Statement{DB: tx}
			if err := stmt.Parse(entity); err != nil {
				return fmt.Errorf("inspect database model %T: %w", entity, err)
			}
			if existing[strings.ToLower(stmt.Schema.Table)] {
				return errMissingMigrationHistory
			}
		}
		if err := migrateDatabase(tx, version, true); err != nil {
			return err
		}
		return service.CleanGroupAnchors(tx)
	}
	// PostgreSQL rolls schema and initial rows back with the first checkpoint.
	return db.Transaction(initialize)
}

// Run historical data changes on the same connection and transaction as
// the version checkpoint.
func migrateLegacyOAuth(tx *gorm.DB, previous uint) error {
	if previous < 245 {
		for _, statement := range []string{
			"update oauths set oauth_type = op",
			"update oauths set issuer = 'https://accounts.google.com' where op = 'google'",
			"update user_thirds set oauth_type = third_type, op = third_type",
		} {
			if err := tx.Exec(statement).Error; err != nil {
				return err
			}
		}
		var links []model.UserThird
		if err := tx.Select("user_id", "open_id").Where("oauth_type = ? AND user_id > 0", "google").Find(&links).Error; err != nil {
			return err
		}
		for _, link := range links {
			if err := tx.Model(&model.User{}).Where("id = ?", link.UserId).Update("email", link.OpenId).Error; err != nil {
				return err
			}
		}
	}
	if previous < 246 {
		return tx.Exec("update oauths set issuer = 'https://accounts.google.com' where op = 'google' and issuer is null").Error
	}
	return nil
}

func Migrate(version uint) error {
	return migrateDatabase(global.DB, version, false)
}

func migrateDatabase(db *gorm.DB, version uint, bootstrap bool) error {
	if db.Dialector.Name() == "postgres" {
		return db.Transaction(func(tx *gorm.DB) error { return migrateDatabaseTables(tx, version, bootstrap) })
	}
	return migrateDatabaseTables(db, version, bootstrap)
}

// Only free-form file audit payload/display fields are widened; identifiers,
// ownership, existing constraints and indexes retain their original model.
var auditFileTextColumns = []string{"path", "info", "from_name", "from_device_name", "to_device_name"}

func auditFileTextColumn(name string) bool {
	for _, target := range auditFileTextColumns {
		if strings.EqualFold(name, target) { return true }
	}
	return false
}

func widenAuditFileTextColumns(db *gorm.DB) error {
	if db.Dialector.Name() != "postgres" || !db.Migrator().HasTable(&model.AuditFile{}) {
		return nil
	}
	columns, err := db.Migrator().ColumnTypes(&model.AuditFile{})
	if err != nil { return fmt.Errorf("inspect file audit text columns: %w", err) }
	types := make(map[string]string, len(columns))
	for _, column := range columns { types[strings.ToLower(column.Name())] = strings.ToLower(column.DatabaseTypeName()) }
	var alterations []string
	for _, name := range auditFileTextColumns {
		switch types[name] {
		case "", "text": // Missing columns are created by normal AutoMigrate.
		case "varchar", "character varying":
			alterations = append(alterations, "ALTER COLUMN " + name + " TYPE text")
		default:
			return fmt.Errorf("unexpected database type for file audit column %s", name)
		}
	}
	if len(alterations) == 0 { return nil }
	// The existing startup migration transaction already controls locking.
	return db.Exec("ALTER TABLE audit_files " + strings.Join(alterations, ", ")).Error
}

func migrateDatabaseTables(db *gorm.DB, version uint, bootstrap bool) error {
	global.Logger.Info("Migrating....", version)
	if err := service.PrepareClientBuildDigest(db); err != nil {
		return fmt.Errorf("migrate the client installer digest: %w", err)
	}
	if err := widenAuditFileTextColumns(db); err != nil {
		return fmt.Errorf("widen file audit display fields: %w", err)
	}
	err := db.AutoMigrate(databaseMigrationModels...)
	if err != nil {
		return fmt.Errorf("auto-migrate database tables: %w", err)
	}
	if db.Dialector.Name() == "postgres" {
		columns, err := db.Migrator().ColumnTypes(&model.AuditFile{})
		if err != nil { return fmt.Errorf("verify file audit text columns: %w", err) }
		verified := 0
		for _, column := range columns {
			if !auditFileTextColumn(column.Name()) { continue }
			if !strings.EqualFold(column.DatabaseTypeName(), "text") { return fmt.Errorf("file audit text column %s was not widened", column.Name()) }
			verified++
		}
		if verified != len(auditFileTextColumns) { return errors.New("file audit text columns are incomplete") }
	}
	if err := ensureAuditCleanupIndexes(db); err != nil {
		return fmt.Errorf("create audit cleanup indexes: %w", err)
	}
	return db.Transaction(func(tx *gorm.DB) error {
		// Lock the stable first checkpoint before re-reading the latest one.
		// Another server may have completed this upgrade while we waited.
		var first model.Version
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&first).Error
		fresh := errors.Is(err, gorm.ErrRecordNotFound)
		if err != nil && !fresh {
			return fmt.Errorf("lock database migration version: %w", err)
		}
		if fresh && !bootstrap {
			return errMissingMigrationHistory
		}
		if !fresh {
			var latest model.Version
			if err := tx.Order("version DESC").Take(&latest).Error; err != nil {
				return fmt.Errorf("read database migration version: %w", err)
			}
			if latest.Version > version {
				return fmt.Errorf("database schema version %d is newer than supported version %d", latest.Version, version)
			}
			if latest.Version == version {
				return nil
			}
			if err := migrateLegacyOAuth(tx, latest.Version); err != nil {
				return fmt.Errorf("legacy OAuth migration: %w", err)
			}
		}
		if err := tx.Create(&model.Version{Version: version}).Error; err != nil {
			return fmt.Errorf("write database migration version: %w", err)
		}
		if fresh {
		localizer := global.Localizer("")
		defaultGroup, _ := localizer.LocalizeMessage(&i18n.Message{
			ID: "DefaultGroup",
		})
		group := &model.Group{
			Name: defaultGroup,
			Type: model.GroupTypeDefault,
		}
		if err := tx.Create(group).Error; err != nil { return err }

		shareGroup, _ := localizer.LocalizeMessage(&i18n.Message{
			ID: "ShareGroup",
		})
		groupShare := &model.Group{
			Name: shareGroup,
			Type: model.GroupTypeShare,
		}
		if err := tx.Create(groupShare).Error; err != nil { return err }
		//是true
		is_admin := true
		admin := &model.User{
			Username: "admin",
			Nickname: "Admin",
			Status:   model.COMMON_STATUS_ENABLE,
			IsAdmin:  &is_admin,
			GroupId:  1,
		}

		// 生成随机密码
		pwd := utils.RandomString(8)
		global.Logger.Info("Admin Password Is: ", pwd)
		var err error
		admin.Password, err = utils.EncryptPassword(pwd)
		if err != nil {
			return fmt.Errorf("failed to generate admin password: %w", err)
		}
		if err := tx.Create(admin).Error; err != nil { return err }
		}
		return nil
	})
}

func ensureAuditCleanupIndexes(db *gorm.DB) error {
	for _,entry:=range []struct{
		model interface{}
		table string
		name string
	}{
		{&model.AuditConn{},"audit_conns","idx_audit_conns_created_at"},
		{&model.AuditFile{},"audit_files","idx_audit_files_created_at"},
		{&model.AuditAlarm{},"audit_alarms","idx_audit_alarms_created_at"},
		{&model.LoginLog{},"login_logs","idx_login_logs_created_at"},
		{&model.AuditOperation{},"audit_operations","idx_audit_operations_created_at"},
	}{
		if db.Migrator().HasIndex(entry.model,entry.name){continue}
		if err:=db.Exec("CREATE INDEX "+entry.name+" ON "+entry.table+" (created_at)").Error;err!=nil{
			return fmt.Errorf("create audit retention index %s: %w",entry.name,err)
		}
	}
	return nil
}
