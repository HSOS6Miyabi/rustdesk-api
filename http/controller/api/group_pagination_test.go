package api

import (
    "encoding/json"
    "fmt"
    "net/http"
    "net/http/httptest"
    "testing"

    "github.com/gin-gonic/gin"
    "github.com/lejianwen/rustdesk-api/v2/model"
    "github.com/lejianwen/rustdesk-api/v2/service"
    "gorm.io/driver/sqlite"
    "gorm.io/gorm"
)

func TestNativeDirectoryPaginationAndVisibility(t *testing.T) {
    db, err := gorm.Open(sqlite.Open("file:native_directory_pagination?mode=memory&cache=shared"), &gorm.Config{})
    if err != nil { t.Fatal(err) }
    conn, err := db.DB()
    if err != nil { t.Fatal(err) }
    conn.SetMaxOpenConns(1)
    defer conn.Close()
    if err := db.AutoMigrate(&model.User{}, &model.Group{}, &model.GroupMembership{}, &model.GroupAnchor{}, &model.Contact{}, &model.Peer{}, &model.DeviceGroup{}); err != nil { t.Fatal(err) }
    oldDB, oldService := service.DB, service.AllService
    service.DB = db
    service.AllService = &service.Service{UserService:&service.UserService{}, GroupService:&service.GroupService{}}
    defer func(){ service.DB, service.AllService = oldDB, oldService }()
    group := model.Group{Name:"shared",Type:model.GroupTypeShare}
    if err := db.Create(&group).Error; err != nil { t.Fatal(err) }
    viewer := model.User{Username:"viewer",GroupId:group.Id,Status:model.COMMON_STATUS_ENABLE}
    if err := db.Create(&viewer).Error; err != nil { t.Fatal(err) }
    for i:=0; i<105; i++ {
        owner := model.User{Username:fmt.Sprintf("member-%03d",i),GroupId:group.Id,Status:model.COMMON_STATUS_ENABLE}
        if err := db.Create(&owner).Error; err != nil { t.Fatal(err) }
        dg := model.DeviceGroup{Name:fmt.Sprintf("group-%03d",i)}
        if err := db.Create(&dg).Error; err != nil { t.Fatal(err) }
        if err := db.Create(&model.Peer{Id:fmt.Sprintf("peer-%03d",i),UserId:owner.Id,GroupId:dg.Id}).Error; err != nil { t.Fatal(err) }
    }
    disabled := model.User{Username:"disabled",GroupId:group.Id,Status:model.COMMON_STATUS_DISABLED}
    if err := db.Create(&disabled).Error; err != nil { t.Fatal(err) }
    if err := db.Create(&model.User{Username:"hidden",GroupId:999,Status:model.COMMON_STATUS_ENABLE}).Error; err != nil { t.Fatal(err) }
    gin.SetMode(gin.TestMode)
    r := gin.New()
    r.Use(func(c *gin.Context){ c.Set("curUser",&viewer); c.Next() })
    g := &Group{}
    r.GET("/users",g.Users)
    r.GET("/peers",g.Peers)
    r.GET("/groups",g.Device)
    send := func(path string) (int, []map[string]interface{}) {
        t.Helper()
        rec := httptest.NewRecorder()
        r.ServeHTTP(rec,httptest.NewRequest(http.MethodGet,path,nil))
        if rec.Code != http.StatusOK { t.Fatalf("%s: %d %s",path,rec.Code,rec.Body.String()) }
        var result struct { Total int `json:"total"`; Data []map[string]interface{} `json:"data"` }
        if err := json.Unmarshal(rec.Body.Bytes(),&result); err != nil { t.Fatal(err) }
        return result.Total,result.Data
    }
    for _, tc := range []struct{path,key string;total int}{
        {"/users","name",106},{"/peers","id",105},{"/groups","name",105},
    } {
        n, first := send(tc.path+"?current=1&pageSize=100&status=1&accessible=")
        m, second := send(tc.path+"?current=2&pageSize=100&status=1&accessible=")
        if n!=tc.total || m!=n || len(first)!=100 || len(second)!=n-100 { t.Fatalf("%s: total %d/%d page sizes %d/%d",tc.path,n,m,len(first),len(second)) }
        seen := map[interface{}]bool{}
        for _, row := range first { seen[row[tc.key]]=true }
        for _, row := range second { if seen[row[tc.key]] { t.Fatalf("%s: repeated record %v",tc.path,row) } }
        if tc.path == "/peers" && second[0]["device_group_name"] != "group-100" { t.Fatal(second[0]) }
    }
    n, disabledRows := send("/users?current=1&pageSize=100&status=0")
    if n!=1 || disabledRows[0]["name"]!="disabled" || disabledRows[0]["status"]!=float64(0) { t.Fatal(disabledRows) }
    if err := db.Migrator().DropTable(&model.Peer{}); err != nil { t.Fatal(err) }
    rec := httptest.NewRecorder()
    r.ServeHTTP(rec,httptest.NewRequest(http.MethodGet,"/peers?current=1",nil))
    if rec.Code != http.StatusServiceUnavailable { t.Fatalf("database failure returned %d",rec.Code) }
}
