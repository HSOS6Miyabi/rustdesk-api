package service

import (
 "testing"
 "github.com/lejianwen/rustdesk-api/v2/model"
)

func TestDirectoryListDatabaseErrorsAndPageLimits(t *testing.T) {
 defer setupGroupDB(t)()
 if err := DB.Create(&model.User{Username:"paged-user", Status:model.COMMON_STATUS_ENABLE}).Error; err != nil { t.Fatal(err) }
 users, err := (&UserService{}).ListWithError(0, ^uint(0), nil)
 if err != nil || users.Page != 1 || users.PageSize != int64(MaxPageSize) || users.Total != 1 { t.Fatalf("pagination: %+v %v",users,err) }
 if err := DB.Migrator().DropTable(&model.Peer{}); err != nil { t.Fatal(err) }
 if _, err := (&PeerService{}).ListWithError(1,10,nil); err == nil { t.Fatal("peer query failure reported as success") }
 if err := DB.Migrator().DropTable(&model.User{}); err != nil { t.Fatal(err) }
 if _, err := (&UserService{}).ListWithError(1,10,nil); err == nil { t.Fatal("user query failure reported as success") }
}
