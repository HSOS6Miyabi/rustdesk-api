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

func TestSharedProfilesPageAllCollectionsAndRejectPartialReads(t *testing.T) {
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
	if err := db.AutoMigrate(&model.User{}, &model.Group{}, &model.GroupMembership{}, &model.AddressBookCollection{}, &model.AddressBookCollectionRule{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldServices := service.DB, service.AllService
	service.DB, service.AllService = db, &service.Service{UserService: &service.UserService{}, GroupService: &service.GroupService{}, AddressBookService: &service.AddressBookService{}}
	defer func() { service.DB, service.AllService = oldDB, oldServices }()
	viewer := &model.User{Username: "profile-viewer", GroupId: 2}
	owner := &model.User{Username: "profile-owner", GroupId: 1}
	if err := db.Create(viewer).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(owner).Error; err != nil {
		t.Fatal(err)
	}
	later := &model.User{Username: "profile-later", GroupId: 3}
	if err := db.Create(later).Error; err != nil {
		t.Fatal(err)
	}
	const own, shared = 101, 251
	books := make([]model.AddressBookCollection, own+shared)
	for i := range books {
		books[i].UserId = viewer.Id
		if i >= own {
			books[i].UserId = owner.Id
			if i >= own+shared/2 {
				books[i].UserId = later.Id
			}
		}
		books[i].Name = fmt.Sprintf("book-%d", i)
	}
	if err := db.CreateInBatches(books, 100).Error; err != nil {
		t.Fatal(err)
	}
	rules := make([]model.AddressBookCollectionRule, shared)
	for i := range rules {
		rules[i] = model.AddressBookCollectionRule{UserId: books[own+i].UserId, CollectionId: books[own+i].Id, Type: model.ShareAddressBookRuleTypeAll, Rule: model.ShareAddressBookRuleRuleRead}
	}
	if err := db.CreateInBatches(rules, 100).Error; err != nil {
		t.Fatal(err)
	}
	const path = "/api/ab/shared/profiles"
	engine := gin.New()
	engine.POST(path, func(c *gin.Context) { c.Set("curUser", viewer) }, (&Ab{}).SharedProfiles)
	request := func(page int) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(http.MethodPost, fmt.Sprintf("%s?current=%d&pageSize=100", path, page), nil))
		return w
	}
	t.Run("page across owner and shared boundaries", func(t *testing.T) {
		// The owner block falls between the other two owners. Fetch each
		// personal name once across these pages, not once per request.
		loaded := 0
		if err := db.Callback().Query().After("gorm:query").Register("fixture:owner-count", func(tx *gorm.DB) {
			if rows, ok := tx.Statement.Dest.(*[]model.AddressBookCollection); ok {
				loaded += len(*rows)
			}
		}); err != nil {
			t.Fatal(err)
		}
		defer db.Callback().Query().Remove("fixture:owner-count")
		names := make(map[string]bool)
		previous := ""
		for page, want := range []int{100, 100, 100, 52, 0} {
			w := request(page + 1)
			var body struct {
				Total int
				Data  []struct{ Guid, Name string }
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if w.Code != http.StatusOK || body.Total != len(books) || len(body.Data) != want {
				t.Fatalf("page %d: status=%d total=%d size=%d", page+1, w.Code, body.Total, len(body.Data))
			}
			for _, item := range body.Data {
				if item.Guid <= previous || names[item.Name] {
					t.Fatalf("unordered or repeated profile %s", item.Name)
				}
				previous = item.Guid
				names[item.Name] = true
			}
		}
		if loaded != own {
			t.Fatalf("loaded %d personal books for %d results", loaded, own)
		}
		for _, book := range books {
			if !names[book.Name] {
				t.Fatalf("missing profile %s", book.Name)
			}
		}
	})
	t.Run("failed rule query never returns a partial directory", func(t *testing.T) {
		if err := db.Migrator().DropTable(&model.AddressBookCollectionRule{}); err != nil {
			t.Fatal(err)
		}
		if w := request(1); w.Code != http.StatusServiceUnavailable {
			t.Fatalf("partial directory returned with status %d", w.Code)
		}
	})
}
