package storage

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	bucketName = regexp.MustCompile("^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$")
	regionName = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,63}$")
	accessKeyName = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$")
	emptyHash = hashHex("")
)

// S3 uses path-style addressing and AWS Signature Version 4. The bucket stays
// private; access keys and signed requests are never returned to web clients.
type s3Backend struct {
	endpoint url.URL
	bucket, prefix, region, accessKey, secret, sessionToken string
	client *http.Client
}

func newS3(opts Options) (*s3Backend, error) {
	u, err := url.Parse(opts.S3Endpoint)
	if err != nil || u == nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" ||
		u.User != nil || u.Opaque != "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" ||
		u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("storage.s3-endpoint must be an HTTP(S) origin without credentials, path or query")
	}
	if !bucketName.MatchString(opts.S3Bucket) || strings.Contains(opts.S3Bucket, "..") || net.ParseIP(opts.S3Bucket) != nil {
		return nil, errors.New("invalid storage.s3-bucket")
	}
	if !regionName.MatchString(opts.S3Region) { return nil, errors.New("invalid storage.s3-region") }
	if opts.S3Prefix != "" {
		if err = ValidateKey(opts.S3Prefix); err != nil { return nil, errors.New("invalid storage.s3-prefix") }
	}
	if !accessKeyName.MatchString(opts.S3AccessKeyID) || strings.TrimSpace(opts.S3SecretAccessKey) == "" {
		return nil, errors.New("S3 access credentials are required")
	}
	if strings.ContainsAny(opts.S3SessionToken, " \t\r\n") {
		return nil, errors.New("invalid storage.s3-session-token")
	}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{Timeout: 10*time.Second, KeepAlive: 30*time.Second}).DialContext,
		ForceAttemptHTTP2: true,
		MaxIdleConns: 32, MaxIdleConnsPerHost: 16,
		IdleConnTimeout: 90*time.Second, TLSHandshakeTimeout: 10*time.Second,
		DisableCompression: true,
	}
	return &s3Backend{
		endpoint: *u, bucket: opts.S3Bucket, prefix: opts.S3Prefix, region: opts.S3Region,
		accessKey: opts.S3AccessKeyID, secret: opts.S3SecretAccessKey, sessionToken: opts.S3SessionToken,
		client: &http.Client{
			Transport: transport, Timeout: time.Duration(opts.TimeoutSeconds)*time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func hashHex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
func mac(key []byte, message string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(message))
	return h.Sum(nil)
}

func (b *s3Backend) sign(req *http.Request, payloadHash string, now time.Time) {
	date := now.UTC().Format("20060102")
	stamp := now.UTC().Format("20060102T150405Z")
	req.Header.Set("X-Amz-Date", stamp)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	signed := "host;x-amz-content-sha256;x-amz-date"
	headers := "host:" + req.URL.Host + "\n" +
		"x-amz-content-sha256:" + payloadHash + "\n" +
		"x-amz-date:" + stamp + "\n"
	if b.sessionToken != "" {
		req.Header.Set("X-Amz-Security-Token", b.sessionToken)
		headers += "x-amz-security-token:" + b.sessionToken + "\n"
		signed += ";x-amz-security-token"
	}
	canonical := req.Method + "\n" + req.URL.EscapedPath() + "\n\n" + headers + "\n" + signed + "\n" + payloadHash
	scope := date + "/" + b.region + "/s3/aws4_request"
	toSign := "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + hashHex(canonical)
	signingKey := mac(mac(mac(mac([]byte("AWS4"+b.secret), date), b.region), "s3"), "aws4_request")
	signature := hex.EncodeToString(mac(signingKey, toSign))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+b.accessKey+"/"+scope+
		", SignedHeaders="+signed+", Signature="+signature)
}

func (b *s3Backend) request(ctx context.Context, method, key, mediaType, digest string, source io.Reader, size int64) (*http.Response, error) {
	object := key
	if b.prefix != "" { object = b.prefix + "/" + key }
	if len(object) > 1024 { return nil, ErrInvalidKey }
	u := b.endpoint
	u.Path = "/" + b.bucket + "/" + object
	u.RawPath = ""
	if size == 0 { source = nil }
	req, err := http.NewRequestWithContext(ctx, method, u.String(), source)
	if err != nil { return nil, errors.New("could not create S3 request") }
	req.ContentLength = size
	if mediaType != "" { req.Header.Set("Content-Type", mediaType) }
	if digest == "" { digest = emptyHash }
	b.sign(req, digest, time.Now())
	res, err := b.client.Do(req)
	if err != nil {
		if ctx.Err() != nil { return nil, ctx.Err() }
		return nil, errors.New("S3 request failed; check endpoint, TLS and network connectivity")
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 { return res, nil }
	res.Body.Close()
	if res.StatusCode == http.StatusNotFound { return nil, ErrNotFound }
	return nil, fmt.Errorf("S3 %s request returned HTTP %d", method, res.StatusCode)
}

func (b *s3Backend) put(ctx context.Context, key, mediaType string, source io.Reader, info Info) error {
	res, err := b.request(ctx, http.MethodPut, key, mediaType, info.SHA256, source, info.Size)
	if err != nil { return err }
	defer res.Body.Close()
	_, err = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	return err
}
func (b *s3Backend) open(ctx context.Context, key string) (io.ReadCloser, Info, error) {
	res, err := b.request(ctx, http.MethodGet, key, "", "", nil, 0)
	if err != nil { return nil, Info{}, err }
	if res.StatusCode != http.StatusOK || res.ContentLength < 0 {
		res.Body.Close()
		return nil, Info{}, errors.New("S3 returned an invalid file response")
	}
	return res.Body, Info{Size: res.ContentLength}, nil
}
func (b *s3Backend) stat(ctx context.Context, key string) (Info, error) {
	res, err := b.request(ctx, http.MethodHead, key, "", "", nil, 0)
	if err != nil { return Info{}, err }
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.ContentLength < 0 { return Info{}, errors.New("S3 returned invalid file metadata") }
	return Info{Size: res.ContentLength}, nil
}
func (b *s3Backend) remove(ctx context.Context, key string) error {
	res, err := b.request(ctx, http.MethodDelete, key, "", "", nil, 0)
	if errors.Is(err, ErrNotFound) { return nil }
	if err != nil { return err }
	defer res.Body.Close()
	_, err = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	return err
}
func (b *s3Backend) close() { b.client.CloseIdleConnections() }
