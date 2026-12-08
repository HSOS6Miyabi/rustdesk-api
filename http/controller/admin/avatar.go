package admin

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/lib/storage"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/gorm"
)

type Avatar struct{}

func avatarError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidAvatar):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrAvatarConflict):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusForbidden, gin.H{"error": "账户不存在或已停用"})
	default:
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "头像服务暂时不可用，请稍后重试"})
	}
}

func (Avatar) Upload(c *gin.Context) {
	user := service.AllService.UserService.CurUser(c)
	if user == nil || user.Id == 0 {
		c.Status(http.StatusUnauthorized)
		return
	}
	media, _, err := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if err != nil || media != "image/webp" {
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "请上传裁剪后的 WebP 头像"})
		return
	}
	if c.Request.ContentLength > service.AvatarMaxBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "头像文件不得超过 256 KiB"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, service.AvatarMaxBytes)
	data, err := io.ReadAll(c.Request.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "头像文件不得超过 256 KiB"})
		} else {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无法读取头像"})
		}
		return
	}
	path, err := service.ReplaceUserAvatar(c.Request.Context(), user.Id, data)
	if err != nil {
		avatarError(c, err)
		return
	}
	response.Success(c, gin.H{"avatar": path})
}

func (Avatar) Remove(c *gin.Context) {
	user := service.AllService.UserService.CurUser(c)
	if user == nil || user.Id == 0 {
		c.Status(http.StatusUnauthorized)
		return
	}
	if err := service.RemoveUserAvatar(c.Request.Context(), user.Id); err != nil {
		avatarError(c, err)
		return
	}
	response.Success(c, gin.H{"avatar": ""})
}

type avatarLookupRequest struct {
	IDs []uint `json:"ids"`
	Usernames []string `json:"usernames"`
}

type avatarIdentity struct {
	ID uint `json:"id"`
	Username string `json:"username"`
	Nickname string `json:"nickname"`
	Avatar string `json:"avatar"`
}

// Lookup returns the public profile fields of explicitly referenced users.
// Access follows the authenticated directory's public-profile visibility.
func (Avatar) Lookup(c *gin.Context) {
	user := service.AllService.UserService.CurUser(c)
	if user == nil || user.Id == 0 {
		c.Status(http.StatusUnauthorized)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	var req avatarLookupRequest
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs)+len(req.Usernames) > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "一次最多查询 200 个账户"})
		return
	}
	for _, name := range req.Usernames {
		if len(name) == 0 || len(name) > 253 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的账户名称"})
			return
		}
	}
	rows := make([]avatarIdentity, 0)
	if len(req.IDs)+len(req.Usernames) == 0 {
		response.Success(c, gin.H{"list": rows})
		return
	}
	query := service.DB.WithContext(c.Request.Context()).Model(&model.User{}).
		Select("id", "username", "nickname", "avatar")
	if user.IsAdmin == nil || !*user.IsAdmin {
		query = query.Where("status = ?", model.COMMON_STATUS_ENABLE)
	}
	switch {
	case len(req.IDs)>0 && len(req.Usernames)>0:
		query = query.Where("(id IN ? OR username IN ?)", req.IDs, req.Usernames)
	case len(req.IDs)>0:
		query = query.Where("id IN ?", req.IDs)
	default:
		query = query.Where("username IN ?", req.Usernames)
	}
	var users []model.User
	if err := query.Limit(200).Find(&users).Error; err != nil {
		avatarError(c, err)
		return
	}
	for _, item := range users {
		rows = append(rows, avatarIdentity{ID:item.Id, Username:item.Username, Nickname:item.Nickname, Avatar:item.AvatarURL()})
	}
	response.Success(c, gin.H{"list": rows})
}

func (Avatar) Image(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, strconv.IntSize)
	if err != nil || id == 0 || strconv.FormatUint(id, 10) != c.Param("id") {
		c.Status(http.StatusNotFound)
		return
	}
	version := c.Param("version")
	data, err := service.OpenUserAvatar(c.Request.Context(), uint(id), version)
	if errors.Is(err, storage.ErrNotFound) {
		c.Status(http.StatusNotFound)
		return
	}
	if err != nil {
		c.Status(http.StatusServiceUnavailable)
		return
	}
	c.Header("Cache-Control", "public, max-age=300, must-revalidate")
	c.Header("ETag", "\""+version+"\"")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cross-Origin-Resource-Policy", "cross-origin")
	c.Header("Access-Control-Allow-Origin", "*")
	if c.GetHeader("If-None-Match") == "\""+version+"\"" {
		c.Status(http.StatusNotModified)
		return
	}
	c.Header("Content-Type", "image/webp")
	c.Header("Content-Length", strconv.Itoa(len(data)))
	if c.Request.Method == http.MethodHead {
		c.Status(http.StatusOK)
		return
	}
	c.Data(http.StatusOK, "image/webp", data)
}
