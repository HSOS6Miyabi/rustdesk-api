package middleware

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/lejianwen/rustdesk-api/v2/utils"
)

const maxResponseSample = 4096

type auditResponseWriter struct {
	gin.ResponseWriter
	sample bytes.Buffer
}

func (w *auditResponseWriter) capture(b []byte) {
	if w.sample.Len() >= maxResponseSample {
		return
	}
	remaining := maxResponseSample - w.sample.Len()
	if len(b) > remaining {
		b = b[:remaining]
	}
	w.sample.Write(b)
}
func (w *auditResponseWriter) Write(b []byte) (int, error) {
	w.capture(b)
	return w.ResponseWriter.Write(b)
}
func (w *auditResponseWriter) WriteString(s string) (int, error) {
	w.capture([]byte(s))
	return w.ResponseWriter.WriteString(s)
}

// RecordOperations logs all authenticated mutations, including rejected attempts,
// without recording passwords, access tokens or request bodies.
func RecordOperations() gin.HandlerFunc {
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch:
		default:
			c.Next()
			return
		}
		// GeoIP and device status are read-only even though their API uses POST.
		if c.Request.Method == http.MethodPost {
			switch c.FullPath() {
			case "/api/admin/geoip/lookup", "/api/admin/peer/simpleData",
				"/api/admin/user/groupUsers", "/api/admin/user/myOauth", "/api/admin/my/directory/avatars":
				c.Next()
				return
			}
		}
		user := service.AllService.UserService.CurUser(c)
		if user == nil || user.Id == 0 {
			c.Next()
			return
		}
		var state *operationAuditState
		if c.Request.Method == http.MethodPost && c.FullPath() == service.PersonalTagCreateAuditPath {
			state = &operationAuditState{}
			c.Set(operationAuditStateKey, state)
		}
		writer := &auditResponseWriter{ResponseWriter: c.Writer}
		c.Writer = writer
		c.Next()
		status := writer.Status()
		success := status >= 200 && status < 300
		var response struct {
			Code *int `json:"code"`
		}
		hasCode := json.Unmarshal(writer.sample.Bytes(), &response) == nil && response.Code != nil
		if hasCode {
			success = success && *response.Code == 0
		}
		entry := operationAuditEntry(c, user, status, success)
		if state != nil && state.matchesCommitted(entry, hasCode && *response.Code == 0 && status == http.StatusOK) {
			return
		}
		if err := service.DB.Create(entry).Error; err != nil && service.Logger != nil {
			service.Logger.WithError(err).Warn("failed recording management operation")
		}
	}
}

const operationAuditStateKey = "rustdesk.internal.personalTagOperationAudit"

type operationAuditState struct {
	committed *model.AuditOperation
}

// Only the one fixed-success personal tag route opts in. A known successful
// transaction must have created the canonical audit row before the normal
// post-handler middleware can skip a duplicate INSERT.
func (state *operationAuditState) matchesCommitted(actual *model.AuditOperation, confirmed bool) bool {
	saved := state.committed
	return confirmed && saved != nil && saved.Id != 0 && actual.Success && saved.Success &&
		saved.UserId == actual.UserId && saved.Account == actual.Account &&
		saved.Method == actual.Method && saved.Path == actual.Path &&
		saved.ClientIp == actual.ClientIp && saved.UserAgent == actual.UserAgent &&
		saved.HttpStatus == actual.HttpStatus
}

func operationAuditEntry(c *gin.Context, user *model.User, status int, success bool) *model.AuditOperation {
	path := c.FullPath()
	if path == "" {
		path = c.Request.URL.Path
	}
	agent := utils.BoundedUTF8Text(c.Request.UserAgent(), 255)
	path = utils.BoundedUTF8Text(path, 255)
	return &model.AuditOperation{
		UserId: user.Id, Account: user.Username, Method: strings.ToUpper(c.Request.Method),
		Path: path, ClientIp: c.ClientIP(), UserAgent: agent, HttpStatus: status, Success: success,
	}
}

// CreatePersonalTagWithAudit is a narrowly scoped option for the existing
// authenticated personal tag creation route. All other routes retain their
// normal service call and the original operation-audit middleware.
func CreatePersonalTagWithAudit(c *gin.Context, tag *model.Tag) error {
	raw, ok := c.Get(operationAuditStateKey)
	state, valid := raw.(*operationAuditState)
	if !ok || !valid || state == nil ||
		c.Request.Method != http.MethodPost || c.FullPath() != service.PersonalTagCreateAuditPath {
		return service.AllService.TagService.Create(tag)
	}
	user := service.AllService.UserService.CurUser(c)
	if user == nil || user.Id == 0 || tag == nil || tag.UserId != user.Id || state.committed != nil {
		return errors.New("personal tag audit context is inconsistent")
	}
	entry := operationAuditEntry(c, user, http.StatusOK, true)
	if err := service.AllService.TagService.CreateWithOperationAudit(tag, entry); err != nil {
		return err
	}
	// Set only after Transaction returned success. An absent ID cannot
	// authorize suppression: the ordinary middleware will still record it.
	if entry.Id != 0 {
		state.committed = entry
	}
	return nil
}
