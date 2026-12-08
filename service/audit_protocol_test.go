package service

import (
	"strings"
	"testing"

	"gorm.io/gorm"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

func TestNewAuditFieldsAndDuplicateEventHandling(t *testing.T) {
	cleanup:=setupGroupDB(t)
	defer cleanup()
	if err:=DB.AutoMigrate(&model.AuditConn{},&model.AuditFile{},&model.AuditAlarm{},&model.AuditEventNonce{});err!=nil{t.Fatal(err)}
	users:=seedGroups(t)
	receiver,sender:=users["member"],users["other"]
	if err:=DB.Create(&model.Peer{Id:"target",UserId:receiver.Id}).Error;err!=nil{t.Fatal(err)}
	if err:=DB.Create(&model.Peer{Id:"source",UserId:sender.Id}).Error;err!=nil{t.Fatal(err)}
	svc:=&AuditService{}

	start:=&model.AuditConn{PeerId:"target",ConnId:45,Action:"new",SessionId:"9007199254740993123",ConnAuditRef:"opaque-connection-ref",EventNonce:"a1"}
	if err:=svc.SaveAuditConnection(start);err!=nil{t.Fatal(err)}
	if err:=svc.SaveAuditConnection(start);err!=nil{t.Fatal(err)}
	detail:=&model.AuditConn{PeerId:"target",ConnId:45,FromPeer:"source",PrimaryAuth:3,TwoFactor:2,EventNonce:"a2"}
	if err:=svc.SaveAuditConnection(detail);err!=nil{t.Fatal(err)}
	if err:=svc.SaveAuditConnection(detail);err!=nil{t.Fatal(err)}
	var conns []model.AuditConn
	if err:=DB.Find(&conns).Error;err!=nil{t.Fatal(err)}
	if len(conns)!=1||conns[0].PrimaryAuth!=3||conns[0].TwoFactor!=2||
		conns[0].SessionId!="9007199254740993123"||conns[0].FromUserId!=sender.Id{
		t.Fatalf("connection audit not merged correctly: %+v",conns)
	}
	file:=&model.AuditFile{PeerId:"target",FromPeer:"source",ConnId:45,Path:"/report.txt",EventNonce:"file1"}
	for i:=0;i<2;i++{if err:=svc.SaveAuditFile(file);err!=nil{t.Fatal(err)}}
	var files []model.AuditFile
	if err:=DB.Find(&files).Error;err!=nil{t.Fatal(err)}
	if len(files)!=1||files[0].ConnId!=45 {t.Fatalf("duplicate file audit: %+v",files)}
	alarm:=&model.AuditAlarm{PeerId:"target",ConnId:45,Typ:0,Info:`{"ip":"192.0.2.1"}`}
	for i:=0;i<2;i++{if err:=svc.SaveAuditAlarm(alarm,"alarm1","192.0.2.1");err!=nil{t.Fatal(err)}}
	rows,total,err:=svc.OwnAlarms(receiver.Id,1,20)
	if err!=nil||total!=1||len(rows)!=1||rows[0].FromUserId!=sender.Id||rows[0].ToUserId!=receiver.Id {
		t.Fatalf("security alarm association failed: %+v %d %v",rows,total,err)
	}
	_,total,err=svc.OwnAlarms(users["contact"].Id,1,20)
	if err!=nil||total!=0 {t.Fatalf("unrelated user could see alarm: %d %v",total,err)}
	var nonceCount int64
	if err:=DB.Model(&model.AuditEventNonce{}).Count(&nonceCount).Error;err!=nil{t.Fatal(err)}
	if nonceCount!=4 {t.Fatalf("unexpected nonce count: %d",nonceCount)}
}

func TestAuditNoncePruning(t *testing.T){
	cleanup:=setupGroupDB(t);defer cleanup()
	if err:=DB.AutoMigrate(&model.AuditEventNonce{});err!=nil{t.Fatal(err)}
	now:=time.Now()
	for _,row:=range []model.AuditEventNonce{
		{Nonce:"old",CreatedAt:now.Add(-48*time.Hour).Unix()},
		{Nonce:"recent",CreatedAt:now.Unix()},
	}{if err:=DB.Create(&row).Error;err!=nil{t.Fatal(err)}}
	if err:=PruneAuditNonces(now);err!=nil{t.Fatal(err)}
	var count int64
	if err:=DB.Model(&model.AuditEventNonce{}).Count(&count).Error;err!=nil{t.Fatal(err)}
	if count!=1 {t.Fatalf("nonce cleanup removed incorrect rows: %d",count)}
}


func TestReusedConnectionNumbersKeepDistinctAuditRecords(t *testing.T){
	defer setupGroupDB(t)()
	if err:=DB.AutoMigrate(&model.AuditConn{},&model.AuditAlarm{},&model.AuditEventNonce{});err!=nil{t.Fatal(err)}
	users:=seedGroups(t)
	target:=model.Peer{Id:"audit-target",UserId:users["member"].Id}
	sources:=[]model.Peer{{Id:"audit-source-one",UserId:users["other"].Id},{Id:"audit-source-two",UserId:users["contact"].Id}}
	if err:=DB.Create(&target).Error;err!=nil{t.Fatal(err)}
	if err:=DB.Create(&sources).Error;err!=nil{t.Fatal(err)}
	svc:=&AuditService{}
	old:=&model.AuditConn{PeerId:target.Id,ConnId:17,Action:"new",ConnAuditRef:"old-connection",SessionId:"101"}
	if err:=svc.SaveAuditConnection(old);err!=nil{t.Fatal(err)}
	oldDetail:=&model.AuditConn{PeerId:target.Id,ConnId:17,FromPeer:sources[0].Id,ConnAuditRef:"old-connection"}
	if err:=svc.SaveAuditConnection(oldDetail);err!=nil{t.Fatal(err)}
	// The client may restart before sending the first connection's close report.
	next:=&model.AuditConn{PeerId:target.Id,ConnId:17,Action:"new",ConnAuditRef:"next-connection",SessionId:"102"}
	if err:=svc.SaveAuditConnection(next);err!=nil{t.Fatal(err)}
	if old.Id==0||next.Id==0||old.Id==next.Id{t.Fatal("reused connection number overwrote an existing record")}
	nextDetail:=&model.AuditConn{PeerId:target.Id,ConnId:17,FromPeer:sources[1].Id,ConnAuditRef:"next-connection"}
	if err:=svc.SaveAuditConnection(nextDetail);err!=nil{t.Fatal(err)}
	if err:=svc.SaveAuditConnection(&model.AuditConn{PeerId:target.Id,ConnId:17,Action:"close",ConnAuditRef:"old-connection"});err!=nil{t.Fatal(err)}
	var first,second model.AuditConn
	if err:=DB.First(&first,old.Id).Error;err!=nil{t.Fatal(err)}
	if err:=DB.First(&second,next.Id).Error;err!=nil{t.Fatal(err)}
	if first.FromUserId!=sources[0].UserId||second.FromUserId!=sources[1].UserId||first.CloseTime==0||second.CloseTime!=0{
		t.Fatalf("historical audit records changed: %+v %+v",first,second)
	}
	alarm:=&model.AuditAlarm{PeerId:target.Id,ConnId:17,ConnAuditRef:"old-connection",Typ:1,Info:"{}"}
	if err:=svc.SaveAuditAlarm(alarm,"alarm-old","192.0.2.10");err!=nil{t.Fatal(err)}
	if alarm.FromUserId!=sources[0].UserId{t.Fatalf("late alarm attached to wrong connection: %+v",alarm)}
	if err:=svc.SaveAuditConnection(&model.AuditConn{PeerId:target.Id,ConnId:19,Action:"new"});err!=nil{t.Fatal(err)}
	if err:=svc.SaveAuditConnection(&model.AuditConn{PeerId:target.Id,ConnId:19,Action:"close"});err!=nil{t.Fatal(err)}
	if err:=svc.SaveAuditConnection(&model.AuditConn{PeerId:target.Id,ConnId:19,Action:"new"});err!=nil{t.Fatal(err)}
	var count int64
	if err:=DB.Model(&model.AuditConn{}).Where("conn_id = ?",19).Count(&count).Error;err!=nil||count!=2{
		t.Fatalf("legacy client connection reuse: %d %v",count,err)
	}
}

func TestMaximumAuditNonceFitsStorageAndDeduplicates(t *testing.T){
	defer setupGroupDB(t)()
	if err:=DB.AutoMigrate(&model.AuditEventNonce{});err!=nil{t.Fatal(err)}
	nonce:=strings.Repeat("n",128)
	if err:=DB.Transaction(func(tx *gorm.DB)error{
		for i:=0;i<2;i++{
			fresh,err:=claimAuditNonce(tx,"alarm",nonce)
			if err!=nil{t.Fatal(err)}
			if fresh!=(i==0){t.Fatal("duplicate long nonce accepted")}
		}
		return nil
	});err!=nil{t.Fatal(err)}
	var saved model.AuditEventNonce
	if err:=DB.First(&saved).Error;err!=nil{t.Fatal(err)}
	if len(saved.Nonce)>128{t.Fatalf("stored nonce exceeds database field: %d",len(saved.Nonce))}
}
