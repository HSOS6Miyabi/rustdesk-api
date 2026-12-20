package service

import (
	"testing"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

func TestStatelessAddressLinkClaims(t *testing.T) {
	user:=&model.User{IdModel:model.IdModel{Id:19},Email:"old@example.test"}
	now:=time.Unix(1790000000,0)
	key:=[]byte("test-only-signing-key-for-claims-000")
	const issuer="https://rustdesk.example.test"
	input,err:=makeAddressLink(key,issuer,user,addressChange,"new@example.test",4,now)
	if err!=nil{t.Fatal(err)}
	c,err:=readAddressLink(key,issuer,19,input,now)
	if err!=nil||c.Purpose!=addressChange||c.Current!=user.Email||c.Destination!="new@example.test"||c.Revision!=4{t.Fatal("incorrect address claims")}
	for _,x:=range []struct{ key []byte; issuer string; id uint; value string; now time.Time }{
		{key,issuer,20,input,now},
		{key,"https://other.example.test",19,input,now},
		{append([]byte(nil),key[:len(key)-1]...),issuer,19,input,now},
		{key,issuer,19,input+"x",now},
		{key,issuer,19,input,now.Add(addressLinkTTL)},
	}{
		if _,err=readAddressLink(x.key,x.issuer,x.id,x.value,x.now);err==nil{t.Fatal("wrong issuer, account, signature or expiry accepted")}
	}
	other,err:=makeAddressLink(key,issuer,user,"password-reset","new@example.test",4,now)
	if err!=nil{t.Fatal(err)}
	if _,err=readAddressLink(key,issuer,19,other,now);err==nil{t.Fatal("wrong-purpose link accepted")}
}
