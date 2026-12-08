package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

func TestUserPayloadNativeAvatarContract(t *testing.T) {
	avatar := "/avatar/7/"+strings.Repeat("a",48)+".webp"
	user:=&model.User{IdModel:model.IdModel{Id:7},Username:"alice",Nickname:"Alice",Avatar:avatar}
	out:=(&UserPayload{}).FromUser(user)
	raw,err:=json.Marshal(LoginRes{User:*out})
	if err!=nil{t.Fatal(err)}
	var payload struct {
		User struct { Name string `json:"name"`; DisplayName string `json:"display_name"`; Avatar string `json:"avatar"` } `json:"user"`
	}
	if err=json.Unmarshal(raw,&payload);err!=nil{t.Fatal(err)}
	if payload.User.Name!="alice"||payload.User.DisplayName!="Alice"||payload.User.Avatar!=avatar{t.Fatal(string(raw))}
	user.Avatar="/avatar/8/"+strings.Repeat("a",48)+".webp"
	if out.FromUser(user).Avatar!=""{t.Fatal("accepted another user's managed avatar")}
	user.Avatar="https://identity.example.test/image.png"
	if out.FromUser(user).Avatar!=user.Avatar{t.Fatal("identity-provider avatar lost")}
	user.Avatar="javascript:alert(1)"
	if out.FromUser(user).Avatar!=""{t.Fatal("accepted invalid avatar URL")}
}
