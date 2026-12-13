package service

import (
	"fmt"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

func TestSharedDeviceOwnerSubqueryMatchesSources(t *testing.T) {
	defer setupGroupDB(t)()
	users := seedGroups(t)
	viewer := users["member"]
	if err := AllService.GroupService.ReplaceAnchors(3, []uint{users["anchor"].Id}); err != nil { t.Fatal(err) }
	if err := DB.Create(&model.Contact{OwnerUserId:users["other"].Id, RecipientUserId:viewer.Id}).Error; err != nil { t.Fatal(err) }
	if err := DB.Create(&model.GroupMembership{GroupId:2,UserId:viewer.Id}).Error; err != nil { t.Fatal(err) }
	if err := DB.Create(&model.GroupMembership{GroupId:2,UserId:users["contact"].Id}).Error; err != nil { t.Fatal(err) }
	for _, user := range users {
		if err := DB.Create(&model.Peer{Id:fmt.Sprintf("device-%d",user.Id),UserId:user.Id}).Error; err != nil { t.Fatal(err) }
	}
	check := func() {
		t.Helper()
		all,err:=sharedOwnerSources(viewer)
		if err!=nil{t.Fatal(err)}
		for _, filter := range []struct{kind string;id uint}{{"all",0},{"group",0},{"group",2},{"group",3},{"contact",0},{"contact",users["other"].Id},{"all",3}} {
			want:=make(map[uint]bool)
			for id,sources:=range all {
				for _,source:=range sources {
					if filter.kind!="all" && source.Type!=filter.kind {continue}
					if filter.id!=0 && source.Id!=filter.id {continue}
					want[id]=true
				}
			}
			page,err:=AllService.PeerService.SharedDeviceList(viewer,1,100,"",filter.kind,filter.id)
			if err!=nil{t.Fatal(err)}
			if page.Total!=int64(len(want))||len(page.List)!=len(want){t.Fatalf("filter %+v: got %+v, want %v",filter,page,want)}
			for _,peer:=range page.List{if !want[peer.UserId]{t.Fatalf("unexpected owner %d",peer.UserId)}}
		}
		got,err:=AllService.PeerService.SharedDeviceSources(viewer)
		if err!=nil{t.Fatal(err)}
		expected:=map[string]bool{}
		for _,sources:=range all{for _,source:=range sources{expected[fmt.Sprintf("%s:%d",source.Type,source.Id)]=true}}
		if len(got)!=len(expected){t.Fatalf("sources: got %v, want %v",got,expected)}
		for _,source:=range got{if !expected[fmt.Sprintf("%s:%d",source.Type,source.Id)]{t.Fatalf("unexpected source %+v",source)}}
	}
	check()
	if err:=DB.Model(viewer).Update("group_id",2).Error;err!=nil{t.Fatal(err)}
	viewer.GroupId=2
	check()
}

func TestGroupKeywordFiltersBeforePagination(t *testing.T) {
	defer setupGroupDB(t)()
	for i:=0;i<220;i++{if err:=DB.Create(&model.Group{Name:fmt.Sprintf("Group %03d",i)}).Error;err!=nil{t.Fatal(err)}}
	result,err:=AllService.GroupService.ListWithError(1,20,func(tx *gorm.DB){DirectoryGroupKeyword(tx,"group 219")})
	if err!=nil{t.Fatal(err)}
	if result.Total!=1||len(result.Groups)!=1||result.Groups[0].Name!="Group 219"{t.Fatalf("unexpected group search: %+v",result)}
}
