package upload

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOSSCallbackKeyUsesOnlyTrustedTLSOrigin(t *testing.T) {
	for _, raw := range []string{
		"http://gosspublic.alicdn.com/callback_pub_key_v1.pem",
		"https://gosspublic.alicdn.com/callback_pub_key_v1.pem",
	} {
		u, err := callbackKeyURL(base64.StdEncoding.EncodeToString([]byte(raw)))
		if err != nil || u.Scheme != "https" || u.Host != "gosspublic.alicdn.com" {
			t.Fatalf("unexpected trusted URL: %v (%v)", u, err)
		}
	}
	for _, raw := range []string{
		"https://example.test/key.pem",
		"https://gosspublic.alicdn.com.example.test/key.pem",
		"https://gosspublic.alicdn.com@127.0.0.1/key.pem",
		"https://gosspublic.alicdn.com:8443/key.pem",
		"https://gosspublic.alicdn.com/key.pem?redirect=other",
		"file:///tmp/key.pem",
	} {
		if _, err := callbackKeyURL(base64.StdEncoding.EncodeToString([]byte(raw))); err == nil {
			t.Fatalf("untrusted key URL accepted: %s", raw)
		}
	}
	if _,err:=callbackKeyURL("%%%");err==nil{t.Fatal("invalid encoding accepted")}
}

type callbackRoundTripper func(*http.Request) (*http.Response,error)

func (f callbackRoundTripper) RoundTrip(r *http.Request) (*http.Response,error) { return f(r) }

func TestOSSCallbackKeyFetchRejectsOversizedAndNonSuccessResponses(t *testing.T) {
	req:=httptest.NewRequest(http.MethodPost,"/callback",strings.NewReader("key=value"))
	req.Header.Set("x-oss-pub-key-url",base64.StdEncoding.EncodeToString([]byte("http://gosspublic.alicdn.com/callback_pub_key_v1.pem")))
	for _,tc:=range []struct{status int; body string; accepted bool}{
		{200,"key",true},{302,"redirect",false},{404,"missing",false},
		{200,strings.Repeat("x",maxCallbackKeyBytes+1),false},
	}{
		client:=&http.Client{Transport:callbackRoundTripper(func(r *http.Request)(*http.Response,error){
			if r.URL.Scheme!="https"||r.URL.Host!="gosspublic.alicdn.com"{t.Fatalf("unexpected request URL %s",r.URL)}
			return &http.Response{StatusCode:tc.status,Header:make(http.Header),Body:io.NopCloser(strings.NewReader(tc.body)),Request:r},nil
		}),CheckRedirect:ossCallbackHTTPClient.CheckRedirect}
		_,err:=fetchCallbackKey(req,client)
		if (err==nil)!=tc.accepted{t.Fatalf("unexpected fetch result: %d %v",tc.status,err)}
	}
}

func TestOSSCallbackDigestAndRSAKeyValidation(t *testing.T) {
	body:="bucket=example"
	req:=httptest.NewRequest(http.MethodPost,"/callback%2520?a=1%202",strings.NewReader(body))
	digest,err:=getMD5FromNewAuthString(req)
	if err!=nil{t.Fatal(err)}
	expected:=md5.Sum([]byte("/callback%20?a=1%202\n"+body))
	if string(digest)!=string(expected[:]){t.Fatal("callback path was decoded more than once")}
	restored,err:=io.ReadAll(req.Body)
	if err!=nil||string(restored)!=body{t.Fatalf("callback body was not restored: %q %v",restored,err)}
	key,err:=rsa.GenerateKey(rand.Reader,2048)
	if err!=nil{t.Fatal(err)}
	public,err:=x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err!=nil{t.Fatal(err)}
	signature,err:=rsa.SignPKCS1v15(rand.Reader,key,crypto.MD5,digest)
	if err!=nil{t.Fatal(err)}
	if !verifySignature(pem.EncodeToMemory(&pem.Block{Type:"PUBLIC KEY",Bytes:public}),digest,signature){
		t.Fatal("valid callback signature rejected")
	}
	ec,err:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader)
	if err!=nil{t.Fatal(err)}
	other,err:=x509.MarshalPKIXPublicKey(&ec.PublicKey)
	if err!=nil{t.Fatal(err)}
	if verifySignature(pem.EncodeToMemory(&pem.Block{Type:"PUBLIC KEY",Bytes:other}),digest,signature){
		t.Fatal("non-RSA callback key accepted")
	}
	oversized:=httptest.NewRequest(http.MethodPost,"/callback",strings.NewReader(strings.Repeat("a",maxCallbackBodyBytes+1)))
	if _,err:=getMD5FromNewAuthString(oversized);err==nil{t.Fatal("oversized callback accepted")}
}
