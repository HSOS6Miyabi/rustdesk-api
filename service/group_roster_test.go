package service

import (
	"fmt"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

func TestGroupRosterPaginatesAndChangesAnchorsIncrementally(t *testing.T) {
	defer setupGroupDB(t)()
	users:=seedGroups(t)
	for i:=0;i<600;i++ {
		if err:=DB.Create(&model.User{Username:fmt.Sprintf("roster-%03d",i),GroupId:3,Status:1}).Error;err!=nil{t.Fatal(err)}
	}
	gs:=AllService.GroupService
	if err:=gs.ChangeAnchors(3,[]uint{users["anchor"].Id},"add");err!=nil{t.Fatal(err)}
	if err:=gs.ChangeAnchors(3,[]uint{users["other"].Id},"add");err!=nil{t.Fatal(err)}
	if err:=gs.ChangeAnchors(3,[]uint{users["other"].Id},"remove");err!=nil{t.Fatal(err)}
	if err:=gs.ChangeAnchors(3,[]uint{users["contact"].Id},"add");err==nil{t.Fatal("accepted a non-member as an anchor")}
	page,err:=gs.GroupRoster(3,1,100,"roster",false)
	if err!=nil{t.Fatal(err)}
	if page.Total!=600||len(page.Users)!=100||page.Users[0].Username!="roster-000"{t.Fatalf("unexpected first page: %d/%d",page.Total,len(page.Users))}
	last,err:=gs.GroupRoster(3,6,100,"roster",false)
	if err!=nil{t.Fatal(err)}
	if len(last.Users)!=100||last.Users[99].Username!="roster-599"{t.Fatal("last page is incomplete")}
	anchors,err:=gs.GroupRoster(3,1,100,"",true)
	if err!=nil{t.Fatal(err)}
	if anchors.Total!=1||len(anchors.Users)!=1||anchors.Users[0].Id!=users["anchor"].Id||!anchors.Users[0].IsAnchor{t.Fatalf("unexpected anchors: %+v",anchors)}
	if _,err:=gs.PersonalGroupRoster(users["contact"].Id,3,1,100,"",false);err==nil{t.Fatal("nonmember could read roster")}
}
