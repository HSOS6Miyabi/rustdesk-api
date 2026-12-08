package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/middleware"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestDelegatedAccountManagementProtectsSystemAdministrators(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil { t.Fatal(err) }
	conn, err := db.DB()
	if err != nil { t.Fatal(err) }
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&model.User{}, &model.GroupAnchor{}, &model.GroupMembership{},
		&model.AdminRole{}, &model.AdminRoleAssignment{}, &model.UserToken{}); err != nil { t.Fatal(err) }
	oldDB, oldServices := service.DB, service.AllService
	service.DB, service.AllService = db, &service.Service{UserService:&service.UserService{}}
	defer func(){service.DB, service.AllService = oldDB, oldServices}()
	oldStruct, oldVar := global.Validator.ValidStruct, global.Validator.ValidVar
	global.Validator.ValidStruct = func(*gin.Context, interface{}) []string { return nil }
	global.Validator.ValidVar = func(*gin.Context, interface{}, string) []string { return nil }
	defer func(){global.Validator.ValidStruct, global.Validator.ValidVar = oldStruct, oldVar}()
	yes, no := true, false
	operator := &model.User{Username:"operator", GroupId:1, IsAdmin:&no, Status:1}
	admin := &model.User{Username:"administrator", GroupId:1, IsAdmin:&yes, Status:1}
	member := &model.User{Username:"member", GroupId:1, IsAdmin:&no, Status:1, Nickname:"Previous"}
	for _, user := range []*model.User{operator, admin, member} {
		if err := db.Create(user).Error; err != nil { t.Fatal(err) }
	}
	role := &model.AdminRole{Name:"Account support", Permissions:"users.create,users.edit,users.delete,users.edit_password,users.manage_2fa", ScopeType:service.AdminScopeGlobal, Enabled:true}
	if err := service.SaveAdminRole(role); err != nil { t.Fatal(err) }
	if err := service.SaveAdminRoleAssignment(&model.AdminRoleAssignment{UserId:operator.Id, RoleId:role.Id}); err != nil { t.Fatal(err) }
	router := gin.New()
	router.Use(func(c *gin.Context){ c.Set("curUser",operator); c.Next() })
	handler := &User{}
	r := router.Group("/api/admin/user", middleware.AdminPrivilege())
	r.POST("/create",handler.Create)
	r.POST("/update",handler.Update)
	r.POST("/delete",handler.Delete)
	r.POST("/changePwd",handler.UpdatePassword)
	r.POST("/mfa/reset",handler.ResetSecondFactors)
	send := func(path string, payload interface{}) string {
		t.Helper()
		body, err := json.Marshal(payload)
		if err != nil { t.Fatal(err) }
		request := httptest.NewRequest(http.MethodPost,"/api/admin/user/"+path,bytes.NewReader(body))
		request.Header.Set("Content-Type","application/json")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder,request)
		return recorder.Body.String()
	}
	for _, tc := range []struct{ path string; payload interface{} }{
		{"create",map[string]interface{}{"username":"new-admin","password":"temporary-password","group_id":1,"status":1,"is_admin":true}},
		{"update",map[string]interface{}{"id":member.Id,"username":member.Username,"group_id":1,"status":1,"is_admin":true}},
		{"update",map[string]interface{}{"id":admin.Id,"username":admin.Username,"group_id":1,"status":1,"nickname":"changed"}},
		{"delete",map[string]interface{}{"id":admin.Id}},
		{"changePwd",map[string]interface{}{"id":admin.Id,"password":"temporary-password"}},
		{"mfa/reset",map[string]interface{}{"id":admin.Id}},
	} {
		if body := send(tc.path,tc.payload); !strings.Contains(body,`"code":403`) {
			t.Fatalf("%s should be restricted: %s",tc.path,body)
		}
	}
	if body := send("update",map[string]interface{}{"id":member.Id,"username":member.Username,"group_id":1,"status":1,"nickname":""}); !strings.Contains(body,`"code":0`) {
		t.Fatalf("ordinary account edit failed: %s",body)
	}
	current := service.AllService.UserService.InfoById(member.Id)
	if current.Nickname != "" || service.AllService.UserService.IsAdmin(current) { t.Fatalf("unexpected account state: %+v",current) }
}
