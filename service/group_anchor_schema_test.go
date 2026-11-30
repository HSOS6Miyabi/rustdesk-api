package service

import (
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

func TestAnchorQueriesWithTablePrefix(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{NamingStrategy: schema.NamingStrategy{TablePrefix: "rd_", SingularTable: true}})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { conn.Close() })
	if err := db.AutoMigrate(&model.User{}, &model.Group{}, &model.GroupAnchor{}, &model.GroupMembership{}, &model.Peer{}); err != nil {
		t.Fatal(err)
	}
	old := DB
	DB = db
	t.Cleanup(func() { DB = old })
	users := seedGroups(t)
	gs := &GroupService{}
	user := users["anchor"]
	if err := gs.ReplaceAnchors(3, []uint{user.Id}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.GroupAnchor{GroupId: 3, UserId: users["contact"].Id}).Error; err != nil {
		t.Fatal(err)
	}
	group := &model.Group{IdModel: model.IdModel{Id: 3}}
	if err := EnrichGroupDirectory([]*model.Group{group}); err != nil || group.AnchorCount != 1 {
		t.Fatalf("prefixed directory: %+v, %v", group, err)
	}
	if err := CleanGroupAnchors(db); err != nil {
		t.Fatal(err)
	}
	if err := (&UserService{}).Update(&model.User{IdModel: model.IdModel{Id: user.Id}, GroupId: 1}); err != nil {
		t.Fatal(err)
	}
	var remaining int64
	if err := db.Model(&model.GroupAnchor{}).Count(&remaining).Error; err != nil || remaining != 0 {
		t.Fatalf("remaining anchors: %d, %v", remaining, err)
	}
}
