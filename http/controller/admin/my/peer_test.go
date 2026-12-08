package my

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestPersonalDeviceFiltersAndPartialEdits(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&model.Peer{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldService := service.DB, service.AllService
	service.DB = db
	service.AllService = &service.Service{UserService: &service.UserService{}, PeerService: &service.PeerService{}}
	defer func() { service.DB, service.AllService = oldDB, oldService }()
	owner := &model.User{IdModel: model.IdModel{Id: 7}}
	devices := []model.Peer{
		{Id: "mine", UserId: 7, Alias: "Support", Note: "Keep note", Username: "operator", LastOnlineIp: "192.0.2.7"},
		{Id: "other-mine", UserId: 7, Alias: "Home", Username: "other", LastOnlineIp: "192.0.2.8"},
		{Id: "private", UserId: 9, Alias: "Support", Username: "operator", LastOnlineIp: "192.0.2.7"},
	}
	if err := db.Create(&devices).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("curUser", owner); c.Next() })
	handler := &Peer{}
	router.GET("/list", handler.List)
	router.POST("/update", handler.Update)
	send := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	for _, filter := range []string{"username=operator", "ip=192.0.2.7", "alias=Support", "alias=Support&username=operator"} {
		rec := send(http.MethodGet, "/list?"+filter, "")
		var response struct {
			Code int `json:"code"`
			Data struct {
				Total int64 `json:"total"`
				Peers []struct { Id string `json:"id"` } `json:"list"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || response.Code != 0 ||
			response.Data.Total != 1 || len(response.Data.Peers) != 1 || response.Data.Peers[0].Id != "mine" {
			t.Fatalf("filter %s returned %s (%v)", filter, rec.Body.String(), err)
		}
	}
	update := func(id uint, fields map[string]interface{}, code int) {
		t.Helper()
		fields["row_id"] = id
		body, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		rec := send(http.MethodPost, "/update", string(body))
		var response struct{ Code int `json:"code"` }
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || response.Code != code {
			t.Fatalf("update returned %s (%v), want code %d", rec.Body.String(), err, code)
		}
	}
	check := func(alias, note string) {
		t.Helper()
		var current model.Peer
		if err := db.First(&current, devices[0].RowId).Error; err != nil {
			t.Fatal(err)
		}
		if current.Alias != alias || current.Note != note {
			t.Fatalf("unexpected device fields: %+v", current)
		}
	}
	update(devices[0].RowId, map[string]interface{}{"alias": ""}, 0)
	check("", "Keep note")
	update(devices[0].RowId, map[string]interface{}{"note": " Updated "}, 0)
	check("", "Updated")
	update(devices[0].RowId, map[string]interface{}{"alias": "New alias"}, 0)
	update(devices[0].RowId, map[string]interface{}{"note": ""}, 0)
	check("New alias", "")
	update(devices[0].RowId, map[string]interface{}{"alias": "New alias"}, 0)
	update(devices[0].RowId, map[string]interface{}{}, 101)
	update(devices[2].RowId, map[string]interface{}{"alias": "Forbidden"}, 403)
	var private model.Peer
	if err := db.First(&private, devices[2].RowId).Error; err != nil || private.Alias != "Support" {
		t.Fatalf("private device was modified: %+v (%v)", private, err)
	}
}
