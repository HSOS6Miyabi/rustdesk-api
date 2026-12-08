package admin

import (
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
)

// scopedManagement permits access only to accounts selected by the current
// administrator role. Full administrators have no additional account restriction.
func scopedManagement(c *gin.Context, userID uint) bool {
	value, exists := c.Get("adminRoleScope")
	if !exists {
		return true
	}
	scope, valid := value.(service.AdminRoleAccess)
	return valid && service.ScopeCanViewUser(scope, userID)
}

func hasScopedManagementRole(c *gin.Context) bool {
	value, exists := c.Get("adminRoleScope")
	if !exists {
		return false
	}
	scope, valid := value.(service.AdminRoleAccess)
	return !valid || !scope.Global
}

// Only system administrators may assign administrator privileges or modify
// a system administrator account.
func canModifyAccount(c *gin.Context, target *model.User) bool {
	if target == nil || target.Id == 0 || !scopedManagement(c, target.Id) { return false }
	userService := service.AllService.UserService
	return userService.IsAdmin(userService.CurUser(c)) || !userService.IsAdmin(target)
}
