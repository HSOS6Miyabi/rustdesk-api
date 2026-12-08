package upload

import (
	"bytes"
	"crypto"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Oss struct {
	AccessKeyId     string
	AccessKeySecret string
	Host            string
	CallbackUrl     string
	ExpireTime      int64
	MaxByte         int64
}

const (
	base64Table = "1234567890abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ-_"
)

var coder = base64.NewEncoding(base64Table)

func base64Encode(src []byte) []byte {
	return []byte(coder.EncodeToString(src))
}

func get_gmt_iso8601(expire_end int64) string {
	var tokenExpire = time.Unix(expire_end, 0).UTC().Format("2006-01-02T15:04:05Z")
	return tokenExpire
}

type ConfigStruct struct {
	Expiration string          `json:"expiration"`
	Conditions [][]interface{} `json:"conditions"`
}

type PolicyToken struct {
	AccessKeyId string `json:"accessid"`
	Host        string `json:"host"`
	Expire      int64  `json:"expire"`
	Signature   string `json:"signature"`
	Policy      string `json:"policy"`
	Directory   string `json:"dir"`
	Callback    string `json:"callback"`
}

type CallbackParam struct {
	CallbackUrl      string `json:"callbackUrl"`
	CallbackBody     string `json:"callbackBody"`
	CallbackBodyType string `json:"callbackBodyType"`
}

type CallbackBaseForm struct {
	Bucket         string `json:"bucket" form:"bucket"`
	Etag           string `json:"etag" form:"etag"`
	Filename       string `json:"filename" form:"filename"`
	Size           string `json:"size" form:"size"`
	MimeType       string `json:"mime_type" form:"mime_type"`
	Height         string `json:"height" form:"height"`
	Width          string `json:"width" form:"width"`
	Format         string `json:"format" form:"format"`
	OriginFilename string `json:"origin_filename" form:"origin_filename"`
}

func (oc *Oss) GetPolicyToken(uploadDir string) string {
	now := time.Now().Unix()
	expire_end := now + oc.ExpireTime
	var tokenExpire = get_gmt_iso8601(expire_end)

	//create post policy json
	var config ConfigStruct
	config.Expiration = tokenExpire
	var condition = []interface{}{"starts-with", "$key", uploadDir}
	var condition_limit = []interface{}{"content-length-range", 0, oc.MaxByte}
	config.Conditions = append(config.Conditions, condition, condition_limit)

	//calucate signature
	result, err := json.Marshal(config)
	debyte := base64.StdEncoding.EncodeToString(result)
	h := hmac.New(func() hash.Hash {
		return sha1.New()
	}, []byte(oc.AccessKeySecret))
	io.WriteString(h, debyte)
	signedStr := base64.StdEncoding.EncodeToString(h.Sum(nil))

	var callbackParam CallbackParam
	callbackParam.CallbackUrl = oc.CallbackUrl

	callbackParam.CallbackBody =
		"bucket=${bucket}&" +
			"etag=${etag}&" +
			"filename=${object}&" +
			"size=${size}&" +
			"mime_type=${mimeType}&" +
			"height=${imageInfo.height}&" +
			"width=${imageInfo.width}&" +
			"format=${imageInfo.format}&" +
			"origin_filename=${x:origin_filename}"
	callbackParam.CallbackBodyType = "application/x-www-form-urlencoded"
	callback_str, err := json.Marshal(callbackParam)
	if err != nil {
		fmt.Println("callback json err:", err)
	}
	callbackBase64 := base64.StdEncoding.EncodeToString(callback_str)

	var policyToken PolicyToken
	policyToken.AccessKeyId = oc.AccessKeyId
	policyToken.Host = oc.Host
	policyToken.Expire = expire_end
	policyToken.Signature = string(signedStr)
	policyToken.Directory = uploadDir
	policyToken.Policy = string(debyte)
	policyToken.Callback = string(callbackBase64)
	response, err := json.Marshal(policyToken)
	if err != nil {
		fmt.Println("json err:", err)
	}
	return string(response)
}

const (
	maxCallbackBodyBytes = 1 << 20
	maxCallbackKeyBytes = 64 << 10
)

var ossCallbackHTTPClient = &http.Client{
	Timeout: 10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func (oc *Oss) Verify(r *http.Request) bool {
	if r == nil {
		return false
	}
	signature, err := getAuthorization(r)
	if err != nil {
		return false
	}
	digest, err := getMD5FromNewAuthString(r)
	if err != nil {
		return false
	}
	key, err := getPublicKey(r)
	return err == nil && verifySignature(key, digest, signature)
}

// OSS publishes its callback verification keys on this dedicated host.
// Always retrieve them over TLS, including legacy HTTP URLs from callbacks.
func callbackKeyURL(header string) (*url.URL, error) {
	raw, err := base64.StdEncoding.DecodeString(header)
	if err != nil || len(raw) == 0 || len(raw) > 2048 {
		return nil, errors.New("invalid OSS callback public key URL")
	}
	keyURL, err := url.Parse(string(raw))
	if err != nil || keyURL == nil ||
		(keyURL.Scheme != "https" && keyURL.Scheme != "http") ||
		!strings.EqualFold(keyURL.Host, "gosspublic.alicdn.com") ||
		keyURL.User != nil || keyURL.Opaque != "" ||
		keyURL.RawQuery != "" || keyURL.ForceQuery || keyURL.Fragment != "" ||
		!strings.HasPrefix(keyURL.Path, "/") || !strings.HasSuffix(keyURL.Path, ".pem") {
		return nil, errors.New("untrusted OSS callback public key URL")
	}
	keyURL.Scheme = "https"
	return keyURL, nil
}

func getPublicKey(r *http.Request) ([]byte, error) {
	return fetchCallbackKey(r, ossCallbackHTTPClient)
}

func fetchCallbackKey(r *http.Request, client *http.Client) ([]byte, error) {
	keyURL, err := callbackKeyURL(r.Header.Get("x-oss-pub-key-url"))
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, keyURL.String(), nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("OSS callback key request returned HTTP %d", res.StatusCode)
	}
	key, err := io.ReadAll(io.LimitReader(res.Body, maxCallbackKeyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(key) == 0 || len(key) > maxCallbackKeyBytes {
		return nil, errors.New("invalid OSS callback public key size")
	}
	return key, nil
}

func getAuthorization(r *http.Request) ([]byte, error) {
	raw := r.Header.Get("Authorization")
	if len(raw) == 0 || len(raw) > 8192 {
		return nil, errors.New("invalid OSS callback authorization")
	}
	signature, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(signature) == 0 {
		return nil, errors.New("invalid OSS callback signature encoding")
	}
	return signature, nil
}

func getMD5FromNewAuthString(r *http.Request) ([]byte, error) {
	if r.URL == nil || r.Body == nil {
		return nil, errors.New("missing OSS callback body or URL")
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxCallbackBodyBytes+1))
	r.Body.Close()
	r.Body = io.NopCloser(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if len(body) > maxCallbackBodyBytes {
		return nil, errors.New("OSS callback body exceeds size limit")
	}
	// net/http has already decoded the URL path. Preserve the original query
	// string and decode the path exactly once for the signed payload.
	resource := r.URL.Path
	if r.URL.RawQuery != "" {
		resource += "?" + r.URL.RawQuery
	}
	digest := md5.New()
	digest.Write([]byte(resource + "\n"))
	digest.Write(body)
	return digest.Sum(nil), nil
}

func verifySignature(publicKey, digest, signature []byte) bool {
	block, _ := pem.Decode(publicKey)
	if block == nil {
		return false
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return false
	}
	key, ok := parsed.(*rsa.PublicKey)
	if !ok || key == nil {
		return false
	}
	return rsa.VerifyPKCS1v15(key, crypto.MD5, digest, signature) == nil
}
