package service

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/lejianwen/rustdesk-api/v2/model"
)

func sameAccountCredentials(a, b *model.User) bool {
	return a != nil && b != nil && a.Id == b.Id && a.Username == b.Username &&
		a.Email == b.Email && a.Password == b.Password
}

// accountCredentialState binds a short-lived challenge to the account identity
// and credential hash without storing another copy of the password hash.
func accountCredentialState(user *model.User, tokenHash string) string {
	digest := sha256.Sum256([]byte(fmt.Sprintf("%q:%d:%q:%q:%q",
		tokenHash, user.Id, user.Username, user.Email, user.Password)))
	return hex.EncodeToString(digest[:])
}
