package middleware

import "testing"

func TestBearerTokenRequiresValidScheme(t *testing.T) {
	for _,header:=range []string{"", "Custom abc", "1234567abc", "Bearer", "Bearer one two", "Basic token"}{
		if token,ok:=bearerToken(header);ok||token!=""{t.Fatalf("accepted malformed Authorization: %q",header)}
	}
	for _,header:=range []string{"Bearer token","bearer token","BEARER  token"} {
		if token,ok:=bearerToken(header);!ok||token!="token"{t.Fatalf("rejected valid bearer header: %q",header)}
	}
}
