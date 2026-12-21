package middleware

import (
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

func TestPersonalTagOperationAuditMatch(t *testing.T) {
	entry := model.AuditOperation{IdModel: model.IdModel{Id: 10}, UserId: 81, Account: "fixture", Method: "POST", Path: "/api/admin/my/tag/create", ClientIp: "192.0.2.99", UserAgent: "ordinary", HttpStatus: 200, Success: true}
	state := operationAuditState{}
	if state.matchesCommitted(&entry, true) {
		t.Fatal("absent durable record must not suppress ordinary audit")
	}
	noID := entry
	noID.Id = 0
	state.committed = &noID
	if state.matchesCommitted(&entry, true) {
		t.Fatal("unassigned durable record must not suppress ordinary audit")
	}
	state.committed = &entry
	actual := entry
	actual.Id = 0
	if state.matchesCommitted(&actual, false) {
		t.Fatal("uncertain response outcome must retain existing audit")
	}
	if !state.matchesCommitted(&actual, true) {
		t.Fatal("same committed normal outcome was not recognized")
	}
	cases := []func(*model.AuditOperation){
		func(r *model.AuditOperation) { r.UserId++ },
		func(r *model.AuditOperation) { r.Account = "another ordinary account" },
		func(r *model.AuditOperation) { r.Path = "/another-normal-route" },
		func(r *model.AuditOperation) { r.Method = "PUT" },
		func(r *model.AuditOperation) { r.ClientIp = "192.0.2.12" },
		func(r *model.AuditOperation) { r.UserAgent = "another normal client" },
		func(r *model.AuditOperation) { r.HttpStatus = 400 },
		func(r *model.AuditOperation) { r.Success = false },
	}
	for i, change := range cases {
		actual := entry
		change(&actual)
		if state.matchesCommitted(&actual, true) {
			t.Fatalf("ordinary different outcome/metadata case %d must retain existing audit", i)
		}
	}
}
