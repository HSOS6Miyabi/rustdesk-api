package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/model"
	requstform "github.com/lejianwen/rustdesk-api/v2/http/request/api"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Peer struct {
}

var errInventoryIdentity = errors.New("device identity does not match")

// SysInfo
// @Tags System
// @Summary 提交系统信息
// @Description 提交系统信息
// @Accept  json
// @Produce  json
// @Param body body requstform.PeerForm true "系统信息表单"
// @Success 200 {string} string "SYSINFO_UPDATED,ID_NOT_FOUND"
// @Failure 500 {object} response.ErrorResponse
// @Router /sysinfo [post]
func (p *Peer) SysInfo(c *gin.Context) {
	f := &requstform.PeerForm{}
	err := c.ShouldBindBodyWith(f, binding.JSON)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	f.Id = strings.TrimSpace(f.Id)
	if !nonEmptyDeviceID(f.Id) || len(f.Uuid) > 256 {
		c.Status(http.StatusBadRequest)
		return
	}
	var registered *model.Peer
	err = service.DB.Transaction(func(tx *gorm.DB) error {
		var peer model.Peer
		err := tx.Clauses(clause.Locking{Strength:"UPDATE"}).Where("id = ?", f.Id).First(&peer).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) { return err }

		var approvedOwner uint
		if global.Config.App.RequireDeviceDeployment {
			var deployment model.DeviceDeployment
			err := tx.Clauses(clause.Locking{Strength:"UPDATE"}).Where("device_id = ?", f.Id).First(&deployment).Error
			if errors.Is(err, gorm.ErrRecordNotFound) { return errInventoryIdentity }
			if err != nil { return err }
			uuid, valid := normalizedBase64(f.Uuid, 8, 128)
			if deployment.Status != "approved" || !valid || uuid != deployment.Uuid || deployment.OwnerUserId == 0 {
				return errInventoryIdentity
			}
			f.Uuid = uuid
			approvedOwner = deployment.OwnerUserId
		}
		if peer.Uuid != "" && f.Uuid == "" {
			return errInventoryIdentity
		}
		if peer.Uuid != "" && peer.Uuid != f.Uuid {
			stored, storedOK := normalizedBase64(peer.Uuid, 8, 128)
			supplied, suppliedOK := normalizedBase64(f.Uuid, 8, 128)
			if !storedOK || !suppliedOK || stored != supplied { return errInventoryIdentity }
			if approvedOwner == 0 { f.Uuid = peer.Uuid }
		}
		ownerID := peer.UserId
		if approvedOwner != 0 {
			ownerID = approvedOwner
		} else if ownerID == 0 && f.Uuid != "" {
			// An expired or revoked login does not establish ownership.
			var session model.UserToken
			err := tx.Model(&model.UserToken{}).
				Joins("JOIN users ON users.id = user_tokens.user_id").
				Where("user_tokens.device_id = ? AND user_tokens.device_uuid = ? AND user_tokens.expired_at > ? AND users.status = ?",
					f.Id, f.Uuid, time.Now().Unix(), model.COMMON_STATUS_ENABLE).
				Select("user_tokens.user_id").Order("user_tokens.id DESC").Take(&session).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) { return err }
			ownerID = session.UserId
		}
		inventory := f.ToPeer()
		if peer.RowId == 0 {
			if inventory.Uuid == "" { return errInventoryIdentity }
			inventory.UserId = ownerID
			if err := tx.Create(inventory).Error; err != nil { return err }
			registered = inventory
			return nil
		}
		updates := make(map[string]interface{})
		for _, field := range []struct{ column, previous, next string }{
			{"cpu", peer.Cpu, inventory.Cpu},
			{"hostname", peer.Hostname, inventory.Hostname},
			{"memory", peer.Memory, inventory.Memory},
			{"os", peer.Os, inventory.Os},
			{"username", peer.Username, inventory.Username},
			{"uuid", peer.Uuid, inventory.Uuid},
			{"version", peer.Version, inventory.Version},
		} {
			if field.next != "" && field.previous != field.next { updates[field.column] = field.next }
		}
		if peer.UserId != ownerID { updates["user_id"] = ownerID }
		if len(updates) == 0 { return nil }
		return tx.Model(&model.Peer{}).Where("row_id = ?", peer.RowId).Updates(updates).Error
	})
	if errors.Is(err, errInventoryIdentity) { c.Status(http.StatusForbidden); return }
	if err != nil {
		if service.Logger != nil { service.Logger.WithError(err).Warn("device inventory update failed") }
		c.Status(http.StatusServiceUnavailable)
		return
	}
	if registered != nil {
		service.PublishPushEvent(service.PushEvent{
			Code:"device.registered", Reference:fmt.Sprintf("registration:%d",registered.RowId),
			PeerRowID:registered.RowId, DeviceID:registered.Id, SourceIP:c.ClientIP(), UserID:registered.UserId,
		})
	}
	//SYSINFO_UPDATED 上传成功
	//ID_NOT_FOUND 下次心跳会上传
	//直接响应文本
	c.String(http.StatusOK, "SYSINFO_UPDATED")
}

// SysInfoVer
// @Tags System
// @Summary 获取系统版本信息
// @Description 获取系统版本信息
// @Accept  json
// @Produce  json
// @Success 200 {string} string ""
// @Failure 500 {object} response.ErrorResponse
// @Router /sysinfo_ver [post]
func (p *Peer) SysInfoVer(c *gin.Context) {
	//读取resources/version文件
	v := service.AllService.AppService.GetAppVersion()
	// 加上启动时间，方便client上传信息
	v = fmt.Sprintf("%s\n%s", v, service.AllService.AppService.GetStartTime())
	c.String(http.StatusOK, v)
}
