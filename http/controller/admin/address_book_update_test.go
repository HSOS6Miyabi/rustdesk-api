package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	my "github.com/lejianwen/rustdesk-api/v2/http/controller/admin/my"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/model/custom_types"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestAddressBookEditsPreserveUnsubmittedConnectionDetails(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil { t.Fatal(err) }
	conn, err := db.DB()
	if err != nil { t.Fatal(err) }
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&model.AddressBook{}, &model.AddressBookCollection{}); err != nil { t.Fatal(err) }
	oldDB, oldAll := service.DB, service.AllService
	service.DB, service.AllService = db, &service.Service{AddressBookService:&service.AddressBookService{}, UserService:&service.UserService{}}
	defer func(){service.DB, service.AllService = oldDB, oldAll}()
	oldValidator := global.Validator.ValidStruct
	global.Validator.ValidStruct = func(*gin.Context,interface{}) []string { return nil }
	defer func(){global.Validator.ValidStruct = oldValidator}()
	owner := &model.User{IdModel:model.IdModel{Id:7}}
	original := model.AddressBook{Id:"desk", UserId:owner.Id, Alias:"Old", Note:"CSV note",
		Tags:custom_types.AutoJson(`["support"]`), Password:"stored", Hash:"stored-hash",
		ForceAlwaysRelay:true, RdpPort:"3389", RdpUsername:"remote", SameServer:true}
	if err := db.Create(&original).Error; err != nil { t.Fatal(err) }
	router := gin.New()
	router.Use(func(c *gin.Context){ c.Set("curUser",owner); c.Next() })
	router.POST("/admin", (&AddressBook{}).Update)
	router.POST("/personal", (&my.AddressBook{}).Update)
	for _, path := range []string{"/admin","/personal"} {
		payload := map[string]interface{}{"row_id":original.RowId,"id":original.Id,"alias":"","forceAlwaysRelay":false}
		if path == "/personal" { payload["user_id"] = 99 }
		body, err := json.Marshal(payload)
		if err != nil { t.Fatal(err) }
		request := httptest.NewRequest(http.MethodPost,path,bytes.NewReader(body))
		request.Header.Set("Content-Type","application/json")
		writer := httptest.NewRecorder()
		router.ServeHTTP(writer,request)
		var response struct { Code int }
		if err := json.Unmarshal(writer.Body.Bytes(), &response); err != nil || response.Code != 0 {
			t.Fatalf("%s edit failed: %s",path,writer.Body.String())
		}
		var current model.AddressBook
		if err := db.First(&current,original.RowId).Error; err != nil { t.Fatal(err) }
		if current.Alias != "" || current.ForceAlwaysRelay || current.UserId != owner.Id ||
			current.Note != original.Note || current.Tags.String() != original.Tags.String() ||
			current.Password != original.Password || current.Hash != original.Hash ||
			current.RdpPort != original.RdpPort || current.RdpUsername != original.RdpUsername || !current.SameServer {
			t.Fatalf("%s edit overwrote omitted fields: %+v",path,current)
		}
		if err := db.Model(&current).Updates(map[string]interface{}{"alias":"Old","force_always_relay":true}).Error; err != nil { t.Fatal(err) }
	}
}
