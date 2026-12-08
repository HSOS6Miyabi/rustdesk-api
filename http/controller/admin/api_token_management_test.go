package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/http/middleware"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestManagedAPITokenEndpointsRespectAdministratorOwnership(t *testing.T) {
	db,err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil { t.Fatal(err) }
	conn,err := db.DB()
	if err != nil { t.Fatal(err) }
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&model.User{},&model.APIToken{},&model.AdminRole{},&model.AdminRoleAssignment{}); err != nil { t.Fatal(err) }
	oldDB,oldService := service.DB,service.AllService
	service.DB,service.AllService = db,&service.Service{UserService:&service.UserService{}}
	defer func(){service.DB,service.AllService=oldDB,oldService}()
	yes,no:=true,false
	administrator:=&model.User{Username:"administrator",Status:model.COMMON_STATUS_ENABLE,IsAdmin:&yes}
	operator:=&model.User{Username:"operator",Status:model.COMMON_STATUS_ENABLE,IsAdmin:&no}
	for _, user:=range []*model.User{administrator,operator} { if err:=db.Create(user).Error;err!=nil{t.Fatal(err)} }
	role:=&model.AdminRole{Name:"Token editor",Permissions:"api_tokens.view,api_tokens.edit",ScopeType:service.AdminScopeGlobal,Enabled:true}
	if err:=service.SaveAdminRole(role);err!=nil{t.Fatal(err)}
	if err:=service.SaveAdminRoleAssignment(&model.AdminRoleAssignment{UserId:operator.Id,RoleId:role.Id});err!=nil{t.Fatal(err)}
	protected,_,err:=service.IssueAPIToken(administrator.Id,"Protected token",[]string{"devices.manage"},0)
	if err!=nil{t.Fatal(err)}
	router:=gin.New()
	actor:=operator
	router.Use(func(c *gin.Context){c.Set("curUser",actor);c.Next()})
	group:=router.Group("/api/admin/api_token",middleware.AdminPrivilege())
	handler:=&APITokens{}
	group.GET("/list",handler.List)
	group.POST("/create",handler.Create)
	group.POST("/delete",handler.Delete)
	type envelope struct {Code int `json:"code"`; Data json.RawMessage `json:"data"`}
	send:=func(method,path string,body interface{},want int)json.RawMessage{
		t.Helper()
		raw,err:=json.Marshal(body)
		if err!=nil{t.Fatal(err)}
		request:=httptest.NewRequest(method,"/api/admin/api_token/"+path,bytes.NewReader(raw))
		request.Header.Set("Content-Type","application/json")
		rec:=httptest.NewRecorder()
		router.ServeHTTP(rec,request)
		var result envelope
		if err:=json.Unmarshal(rec.Body.Bytes(),&result);err!=nil||rec.Code!=http.StatusOK||result.Code!=want {
			t.Fatalf("%s returned %d %s, expected code %d (%v)",path,rec.Code,rec.Body.String(),want,err)
		}
		return result.Data
	}
	send(http.MethodPost,"create",map[string]interface{}{"name":"new key","user_id":administrator.Id,"permissions":"devices.manage"},403)
	send(http.MethodPost,"create",map[string]interface{}{"name":"new key","permissions":"devices.read"},403)
	send(http.MethodPost,"delete",map[string]interface{}{"id":protected.Id},403)
	issued:=send(http.MethodPost,"create",map[string]interface{}{"name":"ordinary key","permissions":"devices.deploy"},0)
	var ordinary struct {Id uint `json:"id"`}
	if err:=json.Unmarshal(issued,&ordinary);err!=nil||ordinary.Id==0{t.Fatalf("invalid issuance response: %s (%v)",issued,err)}
	list:=send(http.MethodGet,"list?sort_by=id&sort_dir=asc",nil,0)
	var records struct {
		Total int `json:"total"`
		List []struct {Id uint `json:"id"`; OwnerIsAdmin bool `json:"owner_is_admin"`} `json:"list"`
	}
	if err:=json.Unmarshal(list,&records);err!=nil||records.Total!=2||len(records.List)!=2||
		records.List[0].Id!=protected.Id||!records.List[0].OwnerIsAdmin||records.List[1].Id!=ordinary.Id||records.List[1].OwnerIsAdmin{
		t.Fatalf("unexpected token list: %s (%v)",list,err)
	}
	send(http.MethodPost,"delete",map[string]interface{}{"id":ordinary.Id},0)
	actor=administrator
	send(http.MethodPost,"delete",map[string]interface{}{"id":protected.Id},0)
}
