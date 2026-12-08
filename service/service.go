package service

import (
	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/lejianwen/rustdesk-api/v2/lib/jwt"
	"github.com/lejianwen/rustdesk-api/v2/lib/lock"
	"github.com/lejianwen/rustdesk-api/v2/model"
	log "github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type Service struct {
	//AdminService     *AdminService
	//AdminRoleService *AdminRoleService
	*UserService
	*AddressBookService
	*TagService
	*PeerService
	*GroupService
	*OauthService
	*LoginLogService
	*AuditService
	*ShareRecordService
	*ServerCmdService
	*LdapService
	*AppService
}

type Dependencies struct {
	Config *config.Config
	DB     *gorm.DB
	Logger *log.Logger
	Jwt    *jwt.Jwt
	Lock   *lock.Locker
}

var Config *config.Config
var DB *gorm.DB
var Logger *log.Logger
var Jwt *jwt.Jwt
var Lock lock.Locker

var AllService *Service

func New(c *config.Config, g *gorm.DB, l *log.Logger, j *jwt.Jwt, lo lock.Locker) *Service {
	Config = c
	DB = g
	Logger = l
	Jwt = j
	Lock = lo
	AllService = new(Service)
	return AllService
}

const MaxPageSize uint = 1000

func NormalizePagination(page, pageSize uint) (uint, uint) {
	if page == 0 { page = 1 }
	if pageSize == 0 { pageSize = 10 }
	if pageSize > MaxPageSize { pageSize = MaxPageSize }
	maxInt := ^uint(0) >> 1
	if page > maxInt { page = maxInt }
	return page, pageSize
}

func Paginate(page, pageSize uint) func(db *gorm.DB) *gorm.DB {
	page, pageSize = NormalizePagination(page, pageSize)
	return func(db *gorm.DB) *gorm.DB {
		maxInt := ^uint(0) >> 1
		if page-1 > maxInt/pageSize {
			return db.Where("1 = 0").Limit(int(pageSize))
		}
		return db.Offset(int((page-1)*pageSize)).Limit(int(pageSize))
	}
}

func CommonEnable() func(db *gorm.DB) *gorm.DB {
	return func(db *gorm.DB) *gorm.DB {
		return db.Where("status = ?", model.COMMON_STATUS_ENABLE)
	}
}
