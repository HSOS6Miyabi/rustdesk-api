package model

import (
	"encoding/json"
	"testing"
)

func TestOIDCProfileClaimMapping(t *testing.T) {
	for _, item := range []struct{ raw, username, name string }{
		{`{"sub":"s","preferred_username":"alice","name":"Alice Example","email":"alice@example.test"}`,"alice","Alice Example"},
		{`{"sub":"s","preferred_username":"alice@example.test","username":"alice","displayName":"Alice Example"}`,"alice","Alice Example"},
		{`{"sub":"s","uid":"alice","display_name":"Alice Example"}`,"alice","Alice Example"},
		{`{"sub":"s","email":"alice@example.test","given_name":"Alice","family_name":"Example","uid":42}`,"","Alice Example"},
	} {
		var user OidcUser
		if err := json.Unmarshal([]byte(item.raw),&user); err != nil { t.Fatal(err) }
		profile := user.ToOauthUser()
		if profile.Username != item.username || profile.Name != item.name { t.Fatalf("incorrect profile: %+v",profile) }
	}
	user := OidcUser{Sub:"s",OauthUserBase:OauthUserBase{Email:"alice@example.test"}}
	user.MergeMissingProfile(OidcUser{Sub:"s",PreferredUsername:"alice",DisplayName:"Alice Example"})
	if profile := user.ToOauthUser(); profile.Username!="alice" || profile.Name!="Alice Example" { t.Fatalf("token claims lost: %+v",profile) }
}

func TestOIDCEmailVerificationFallbackRequiresMatchingEmail(t *testing.T) {
	token := OidcUser{Sub:"s",OauthUserBase:OauthUserBase{Email:"alice@example.test"},VerifiedEmail:true,EmailVerificationPresent:true}
	for _, item := range []struct{ raw string; verified bool }{
		{`{"sub":"s","email":"alice@example.test"}`,true},
		{`{"sub":"s","email":"alice@example.test","email_verified":false}`,false},
		{`{"sub":"s","email":"different@example.test"}`,false},
		{`{"sub":"s"}`,true},
	} {
		var user OidcUser
		if err := json.Unmarshal([]byte(item.raw),&user); err != nil { t.Fatal(err) }
		user.MergeMissingProfile(token)
		if user.VerifiedEmail != item.verified { t.Fatalf("unexpected verification state for %s",item.raw) }
	}
}
