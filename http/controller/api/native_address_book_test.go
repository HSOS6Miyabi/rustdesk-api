package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	log "github.com/sirupsen/logrus"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestNativeAddressBookGUIDValidation(t *testing.T) {
	a := &Ab{}
	for _, raw := range []string{"", "1", "1-2-0-extra", "-1-2", "1--2", "1-2--3", "1-02-3", "x-2-3"} {
		if g,u,c := a.ParseGuid(raw); g != 0 || u != 0 || c != 0 { t.Fatalf("invalid GUID accepted: %q",raw) }
	}
	for _, raw := range []string{"1-2", "1-2-0", "1-2-3"} {
		g,u,c := a.ParseGuid(raw)
		if g != 1 || u != 2 || (raw == "1-2-3" && c != 3) { t.Fatalf("valid GUID rejected: %q",raw) }
	}
	max := ^uint(0)
	g,u,c := a.ParseGuid(a.ComposeGuid(max,max,max))
	if g != max || u != max || c != max { t.Fatal("GUID round trip overflowed") }
}

func TestNativeAddressBookProtocolOperations(t *testing.T) {
	db,err := gorm.Open(sqlite.Open("file:native_ab_operations?mode=memory&cache=shared"),&gorm.Config{})
	if err != nil { t.Fatal(err) }
	conn,err := db.DB()
	if err != nil { t.Fatal(err) }
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&model.User{},&model.Group{},&model.GroupMembership{},&model.GroupAnchor{},&model.Contact{},&model.Peer{},&model.AddressBook{},&model.Tag{},&model.AddressBookCollection{},&model.AddressBookCollectionRule{});err!=nil{t.Fatal(err)}
	oldDB,oldServices := service.DB,service.AllService
	oldConfig,oldLocalizer,oldLogger := global.Config,global.Localizer,global.Logger
	defer func(){service.DB,service.AllService=oldDB,oldServices;global.Config,global.Localizer,global.Logger=oldConfig,oldLocalizer,oldLogger}()
	service.DB=db
	service.AllService=&service.Service{UserService:&service.UserService{},PeerService:&service.PeerService{},AddressBookService:&service.AddressBookService{},TagService:&service.TagService{},GroupService:&service.GroupService{}}
	global.Config.Gin.ResourcesPath="../../../resources"
	global.Config.Lang="en"
	global.Logger=log.New()
	global.Logger.SetOutput(io.Discard)
	global.InitI18n()
	user:=&model.User{Username:"native-owner",GroupId:1,Status:1}
	if err:=db.Create(user).Error;err!=nil{t.Fatal(err)}
	a:=&Ab{}
	guid:=a.ComposeGuid(user.GroupId,user.Id,0)
	router:=gin.New()
	router.Use(func(c *gin.Context){c.Set("curUser",user);c.Next()})
	router.GET("/ab",a.Ab)
	router.POST("/peers",a.Peers)
	router.POST("/peer/:guid",a.PeerAdd)
	router.PUT("/peer/:guid",a.PeerUpdate)
	router.DELETE("/peer/:guid",a.PeerDel)
	router.POST("/tag/:guid",a.TagAdd)
	router.PUT("/tag/:guid",a.TagUpdate)
	router.PUT("/tag/rename/:guid",a.TagRename)
	router.DELETE("/tag/:guid",a.TagDel)
	router.POST("/tags/:guid",a.PTags)
	send:=func(method,path,body string,want int)*httptest.ResponseRecorder{
		t.Helper()
		req:=httptest.NewRequest(method,path,strings.NewReader(body))
		req.Header.Set("Content-Type","application/json")
		w:=httptest.NewRecorder();router.ServeHTTP(w,req)
		if w.Code!=want {t.Fatalf("%s %s: %d %s",method,path,w.Code,w.Body.String())}
		return w
	}
	if err:=db.Create(&model.Peer{Id:"device-1",Hostname:"Detected",Username:"Detected",Os:"Linux"}).Error;err!=nil{t.Fatal(err)}
	send("POST","/peer/"+guid,`{"id":"device-1","hostname":"Custom host","username":"Custom user","forceAlwaysRelay":"false"}`,200)
	send("POST","/peer/"+guid,`{"id":"device-2","forceAlwaysRelay":"false"}`,200)
	send("POST","/peer/"+guid,`{"id":"","forceAlwaysRelay":"false"}`,400)
	var book model.AddressBook
	if err:=db.Where("id = ?","device-1").First(&book).Error;err!=nil{t.Fatal(err)}
	if book.Hostname!="Custom host"||book.Username!="Custom user"||book.Platform!="Linux"{t.Fatalf("client metadata overwritten: %+v",book)}
	send("PUT","/peer/"+guid,`{"id":"device-1","alias":"Changed","tags":["example"]}`,200)
	send("PUT","/peer/"+guid,`{"id":"device-1","alias":123}`,400)
	send("PUT","/peer/"+guid,`{"id":"device-1","tags":{"wrong":true}}`,400)
	var page struct{Total int; Data []model.AddressBook}
	w:=send("POST","/peers?ab="+guid+"&current=2&pageSize=1","",200)
	if err:=json.Unmarshal(w.Body.Bytes(),&page);err!=nil||page.Total!=2||len(page.Data)!=1||page.Data[0].Id!="device-2"{t.Fatalf("page: %s %v",w.Body.String(),err)}
	send("POST","/peers?ab="+guid+"&pageSize=1001","",400)
	send("GET","/ab","",200)
	send("POST","/tag/"+guid,`{"name":"example","color":1}`,200)
	send("PUT","/tag/"+guid,`{"name":"example","color":0}`,200)
	send("PUT","/tag/rename/"+guid,`{"old":"example","new":"renamed"}`,200)
	send("POST","/tags/"+guid,"",200)
	send("DELETE","/tag/"+guid,`["renamed","missing"]`,400)
	send("DELETE","/tag/"+guid,`["renamed"]`,200)
	send("DELETE","/peer/"+guid,`["device-1","missing"]`,400)
	send("DELETE","/peer/"+guid,`["device-1","device-2"]`,200)
	if err:=db.Migrator().DropTable(&model.AddressBook{});err!=nil{t.Fatal(err)}
	send("GET","/ab","",400)
	send("POST","/peers?ab="+guid,"",400)
	_ = http.StatusOK
}
