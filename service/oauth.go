package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/coreos/go-oidc/v3/oidc"
    "github.com/go-redis/redis/v8"
    "github.com/lejianwen/rustdesk-api/v2/global"
    "github.com/lejianwen/rustdesk-api/v2/lib/cache"
    "io"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/utils"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"

	// "golang.org/x/oauth2/google"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	// "io"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type OauthService struct {
}

// Define a struct to parse the .well-known/openid-configuration response
type OidcEndpoint struct {
	Issuer   string `json:"issuer"`
	AuthURL  string `json:"authorization_endpoint"`
	TokenURL string `json:"token_endpoint"`
	UserInfo string `json:"userinfo_endpoint"`
}

type OauthCacheItem struct {
	UserId     uint   `json:"user_id"`
	Id         string `json:"id"` //rustdesk的设备ID
	Op         string `json:"op"`
	Action     string `json:"action"`
	Uuid       string `json:"uuid"`
	DeviceName string `json:"device_name"`
	DeviceOs   string `json:"device_os"`
	DeviceType string `json:"device_type"`
	ReturnTo   string `json:"return_to"`
	OpenId     string `json:"open_id"`
	Username   string `json:"username"`
	Name       string `json:"name"`
	Email      string `json:"email"`
	VerifiedEmail bool `json:"verified_email,omitempty"`
	Picture string `json:"picture,omitempty"`
	Verifier   string `json:"verifier"` // used for oauth pkce
	Nonce      string `json:"nonce"`
	ProviderFingerprint string `json:"provider_fingerprint,omitempty"`
    expiresAt time.Time
    original string
}

func (oci *OauthCacheItem) ToOauthUser() *model.OauthUser {
	return &model.OauthUser{
		OpenId:   oci.OpenId,
		Username: oci.Username,
		Name:     oci.Name,
		Email:    oci.Email,
		VerifiedEmail: oci.VerifiedEmail,
		Picture: oci.Picture,
	}
}

const oauthCachePrefix = "rustdesk-api:oauth:v1:"
const defaultOAuthLifetime = 5 * time.Minute

type oauthCachedValue struct {
    Item OauthCacheItem `json:"item"`
    ExpiresAt time.Time `json:"expires_at"`
}

var localOAuthStore struct {
    sync.Once
    value cache.Handler
}

func oauthCacheStore() cache.Handler {
    if global.Cache != nil { return global.Cache }
    localOAuthStore.Do(func() {
        localOAuthStore.value = cache.NewMemoryCache(8 * 1024 * 1024)
    })
    return localOAuthStore.value
}

const (
    OauthActionTypeLogin = "login"
    OauthActionTypeBind  = "bind"
    OauthActionTypeProcessing = "processing"
)

func (oci *OauthCacheItem) UpdateFromOauthUser(oauthUser *model.OauthUser) {
    oci.OpenId = oauthUser.OpenId
    oci.Username = oauthUser.Username
    oci.Name = oauthUser.Name
    oci.Email = oauthUser.Email
	oci.VerifiedEmail = oauthUser.VerifiedEmail
	oci.Picture = oauthUser.Picture
}

func validOAuthCacheKey(key string) bool {
    return key != "" && len(key) <= 128
}

// GetOauthCache reads the expiring authorization state from the configured cache.
// Each result is an independent copy that callers can update and save.
func (os *OauthService) GetOauthCache(key string) *OauthCacheItem {
    if !validOAuthCacheKey(key) { return nil }
    var raw json.RawMessage
    err := oauthCacheStore().Get(oauthCachePrefix+key, &raw)
    if err != nil {
        if Logger != nil && !errors.Is(err, redis.Nil) && !errors.Is(err, io.EOF) {
            Logger.WithError(err).Warn("cannot read OAuth authorization state")
        }
        return nil
    }
    var entry oauthCachedValue
    if len(raw) == 0 || json.Unmarshal(raw, &entry) != nil { return nil }
    if entry.ExpiresAt.IsZero() || !time.Now().Before(entry.ExpiresAt) {
        return nil
    }
    entry.Item.expiresAt = entry.ExpiresAt
    entry.Item.original = string(raw)
    return &entry.Item
}

// SetOauthCache preserves the original deadline when a callback updates a
// previously issued state. Every entry has a bounded lifetime.
func (os *OauthService) SetOauthCache(key string, item *OauthCacheItem, expire uint) error {
    if !validOAuthCacheKey(key) || item == nil {
        return errors.New("invalid OAuth authorization state")
    }
    expiresAt := item.expiresAt
    if expire > 0 {
        expiresAt = time.Now().Add(time.Duration(expire) * time.Second)
    } else if expiresAt.IsZero() {
        expiresAt = time.Now().Add(defaultOAuthLifetime)
    }
    remaining := time.Until(expiresAt)
    if remaining <= 0 { return errors.New("OAuth authorization state expired") }
    ttl := int((remaining + time.Second - 1) / time.Second)
    if ttl < 1 { ttl = 1 }
    saved := *item
    saved.expiresAt = expiresAt
    next := oauthCachedValue{Item: saved, ExpiresAt: expiresAt}
    encoded, err := cache.EncodeValue(next)
    if err != nil { return err }
    if item.original == "" {
        if err := oauthCacheStore().Set(oauthCachePrefix+key, next, ttl); err != nil { return err }
    } else if err := compareOAuthState(key, item.original, encoded, ttl); err != nil {
        return err
    }
    item.expiresAt = expiresAt
    item.original = encoded
    return nil
}

// OAuth state transitions must use the version obtained by GetOauthCache.
// Redis compares and updates the value atomically across API instances.
var oauthStateMu sync.Mutex
var oauthCompareScript = redis.NewScript(`
local current = redis.call("GET", KEYS[1])
if not current or current ~= ARGV[1] then return 0 end
if ARGV[2] == "" then
    redis.call("DEL", KEYS[1])
else
    redis.call("SET", KEYS[1], ARGV[2], "EX", ARGV[3])
end
return 1
`)

func compareOAuthState(key, expected, next string, ttl int) error {
    store := oauthCacheStore()
    key = oauthCachePrefix + key
    if rc, ok := store.(*cache.RedisCache); ok {
        ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
        defer cancel()
        changed, err := oauthCompareScript.Run(ctx, rc.Client(), []string{key}, expected, next, ttl).Int()
        if err != nil { return err }
        if changed != 1 { return errors.New("OAuth authorization state changed or expired") }
        return nil
    }
    oauthStateMu.Lock()
    defer oauthStateMu.Unlock()
    var current json.RawMessage
    if err := store.Get(key, &current); err != nil { return err }
    if string(current) != expected { return errors.New("OAuth authorization state changed or expired") }
    if next == "" { return store.Delete(key) }
    return store.Set(key, json.RawMessage(next), ttl)
}

func (os *OauthService) ConsumeOauthCache(key string, item *OauthCacheItem) error {
    if !validOAuthCacheKey(key) || item == nil || item.original == "" || !time.Now().Before(item.expiresAt) {
        return errors.New("OAuth authorization state expired")
    }
    return compareOAuthState(key, item.original, "", 0)
}

func (os *OauthService) DeleteOauthCache(key string) error {
    item := os.GetOauthCache(key)
    if item == nil { return nil }
    return os.ConsumeOauthCache(key, item)
}

func (os *OauthService) BeginAuth(op string, fingerprint ...*string) (error error, state, verifier, nonce, url string) {
	state = utils.RandomString(48)
	if state == "" { return errors.New("cannot generate OAuth state"), "", "", "", "" }
	verifier = ""
	nonce = ""
	if op == model.OauthTypeWebauth {
		if Config == nil || !Config.App.WebSso { return errors.New("WebAuthDisabled"), "", "", "", "" }
		url = strings.TrimRight(Config.Rustdesk.ApiServer, "/") + "/_admin/#/oauth/" + state
		//url = "http://localhost:8888/_admin/#/oauth/" + code
		return nil, state, verifier, nonce, url
	}
	err, oauthInfo, oauthConfig, _ := os.GetOauthConfig(op)
	if err == nil {
		if len(fingerprint) > 0 && fingerprint[0] != nil { *fingerprint[0] = oauthProviderFingerprint(oauthInfo) }
		extras := make([]oauth2.AuthCodeOption, 0, 3)

		nonce = utils.RandomString(48)
		if nonce == "" { return errors.New("cannot generate OAuth nonce"), "", "", "", "" }
		extras = append(extras, oauth2.SetAuthURLParam("nonce", nonce))

		if oauthInfo.PkceEnable != nil && *oauthInfo.PkceEnable {
			extras = append(extras, oauth2.AccessTypeOffline)
			verifier = oauth2.GenerateVerifier()
			switch oauthInfo.PkceMethod {
			case model.PKCEMethodS256:
				extras = append(extras, oauth2.S256ChallengeOption(verifier))
			case model.PKCEMethodPlain:
				// oauth2 does not have a plain challenge option, so we add it manually
				extras = append(extras, oauth2.SetAuthURLParam("code_challenge_method", "plain"), oauth2.SetAuthURLParam("code_challenge", verifier))
			}
		}

		return err, state, verifier, nonce, oauthConfig.AuthCodeURL(state, extras...)
	}

	return err, state, verifier, nonce, ""
}

func (os *OauthService) FetchOidcProvider(issuer string) (error, *oidc.Provider) {

	// Get the HTTP client (with or without proxy based on configuration)
	client := getHTTPClientWithProxy()

	ctx := oidc.ClientContext(context.Background(), client)

	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return err, nil
	}

	return nil, provider
}

func (os *OauthService) GithubProvider() *oidc.Provider {
	return (&oidc.ProviderConfig{
		IssuerURL:     "",
		AuthURL:       github.Endpoint.AuthURL,
		TokenURL:      github.Endpoint.TokenURL,
		DeviceAuthURL: github.Endpoint.DeviceAuthURL,
		UserInfoURL:   model.UserEndpointGithub,
		JWKSURL:       "",
		Algorithms:    nil,
	}).NewProvider(context.Background())
}

func (os *OauthService) LinuxdoProvider() *oidc.Provider {
	return (&oidc.ProviderConfig{
		IssuerURL:     "",
		AuthURL:       "https://connect.linux.do/oauth2/authorize",
		TokenURL:      "https://connect.linux.do/oauth2/token",
		DeviceAuthURL: "",
		UserInfoURL:   model.UserEndpointLinuxdo,
		JWKSURL:       "",
		Algorithms:    nil,
	}).NewProvider(context.Background())
}

// GetOauthConfig retrieves the OAuth2 configuration based on the provider name
func (os *OauthService) GetOauthConfig(op string) (err error, oauthInfo *model.Oauth, oauthConfig *oauth2.Config, provider *oidc.Provider) {
	//err, oauthInfo, oauthConfig = os.getOauthConfigGeneral(op)
	oauthInfo, err = findOAuthProvider(DB, op, false)
	if err != nil { return err, nil, nil, nil }
	if oauthInfo.ClientId == "" || oauthInfo.ClientSecret == "" {
		return errors.New("ConfigNotFound"), nil, nil, nil
	}
	oauthConfig = &oauth2.Config{
		ClientID:     oauthInfo.ClientId,
		ClientSecret: oauthInfo.ClientSecret,
		RedirectURL:  strings.TrimRight(Config.Rustdesk.ApiServer, "/") + "/api/oidc/callback",
	}

	// Maybe should validate the oauthConfig here
	oauthType := oauthInfo.OauthType
	err = model.ValidateOauthType(oauthType)
	if err != nil {
		return err, nil, nil, nil
	}
	switch oauthType {
	case model.OauthTypeGithub:
		oauthConfig.Endpoint = github.Endpoint
		oauthConfig.Scopes = []string{"read:user", "user:email"}
		provider = os.GithubProvider()
	case model.OauthTypeLinuxdo:
		provider = os.LinuxdoProvider()
		oauthConfig.Endpoint = provider.Endpoint()
		oauthConfig.Scopes = []string{"profile"}
	//case model.OauthTypeGoogle: //google单独出来，可以少一次FetchOidcEndpoint请求
	//	oauthConfig.Endpoint = google.Endpoint
	//	oauthConfig.Scopes = os.constructScopes(oauthInfo.Scopes)
	case model.OauthTypeOidc, model.OauthTypeGoogle:
		err, provider = os.FetchOidcProvider(oauthInfo.Issuer)
		if err != nil {
			return err, nil, nil, nil
		}
		oauthConfig.Endpoint = provider.Endpoint()
		oauthConfig.Scopes = os.constructScopes(oauthInfo.Scopes)
	default:
		return errors.New("unsupported OAuth type"), nil, nil, nil
	}
	return nil, oauthInfo, oauthConfig, provider
}

func getHTTPClientWithProxy() *http.Client {
	//add timeout 30s
	timeout := 30 * time.Second
	fallback := *http.DefaultClient
	fallback.Timeout = timeout
	if Config != nil && Config.Proxy.Enable {
		if Config.Proxy.Host == "" {
			Logger.Warn("Proxy is enabled but proxy host is empty.")
			return &fallback
		}
		proxyURL, err := url.Parse(Config.Proxy.Host)
		if err != nil {
			Logger.Warn("Invalid proxy URL: ", err)
			return &fallback
		}
		transport := &http.Transport{
			Proxy: http.ProxyURL(proxyURL),
		}
		return &http.Client{Transport: transport, Timeout: timeout}
	}
	return &fallback
}
func (os *OauthService) callbackBase(oauthConfig *oauth2.Config, provider *oidc.Provider, code string, verifier string, nonce string, userData interface{}) (err error, client *http.Client) {

	// 设置代理客户端
	httpClient := getHTTPClientWithProxy()
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, httpClient)

	exchangeOpts := make([]oauth2.AuthCodeOption, 0, 1)
	if verifier != "" {
		exchangeOpts = append(exchangeOpts, oauth2.VerifierOption(verifier))
	}

	token, err := oauthConfig.Exchange(ctx, code, exchangeOpts...)

	if err != nil {
		Logger.Warn("oauthConfig.Exchange() failed: ", err)
		return errors.New("GetOauthTokenError"), nil
	}

	// 获取 ID Token， github没有id_token
	rawIDToken, ok := token.Extra("id_token").(string)
	profile, isOIDC := userData.(*model.OidcUser)
	if isOIDC && (!ok || rawIDToken == "") { return errors.New("IdTokenVerifyError"), nil }
	var subject string
	var tokenProfile model.OidcUser
	if ok && rawIDToken != "" {
		// 验证 ID Token
		v := provider.Verifier(&oidc.Config{ClientID: oauthConfig.ClientID})
		idToken, err2 := v.Verify(ctx, rawIDToken)
		if err2 != nil {
			Logger.Warn("IdTokenVerifyError: ", err2)
			return errors.New("IdTokenVerifyError"), nil
		}
		subject = idToken.Subject
		if isOIDC {
			if err2 := idToken.Claims(&tokenProfile); err2 != nil { return errors.New("IDTokenClaimsError"), nil }
		}
		if nonce != "" {
			// 验证 nonce
			var claims struct {
				Nonce string `json:"nonce"`
			}
			if err2 = idToken.Claims(&claims); err2 != nil {
				Logger.Warn("Failed to parse ID Token claims: ", err)
				return errors.New("IDTokenClaimsError"), nil
			}

			if claims.Nonce != nonce {
				Logger.Warn("Nonce does not match")
				return errors.New("NonceDoesNotMatch"), nil
			}
		}
	}

	// 获取用户信息
	client = oauthConfig.Client(ctx, token)
	if isOIDC && provider.UserInfoEndpoint() == "" {
		if subject == "" || tokenProfile.Sub != subject { return errors.New("IdTokenVerifyError"), nil }
		*profile = tokenProfile
		return nil, client
	}
	resp, err := client.Get(provider.UserInfoEndpoint())
	if err != nil {
		Logger.Warn("failed getting user info: ", err)
		return errors.New("GetOauthUserInfoError"), nil
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			Logger.Warn("failed closing response body: ", closeErr)
		}
	}()

	// 解析用户信息
	if resp.StatusCode != http.StatusOK { return errors.New("GetOauthUserInfoError"), nil }
	if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(userData); err != nil {
		Logger.Warn("failed decoding user info: ", err)
		return errors.New("DecodeOauthUserInfoError"), nil
	}

	if isOIDC {
		if subject == "" || profile.Sub != subject { return errors.New("IdTokenVerifyError"), nil }
		profile.MergeMissingProfile(tokenProfile)
	}
	return nil, client
}

// githubCallback github回调
func (os *OauthService) githubCallback(oauthConfig *oauth2.Config, provider *oidc.Provider, code, verifier, nonce string) (error, *model.OauthUser) {
	var user = &model.GithubUser{}
	err, client := os.callbackBase(oauthConfig, provider, code, verifier, nonce, user)
	if err != nil {
		return err, nil
	}
	err = os.getGithubPrimaryEmail(client, user)
	if err != nil {
		return err, nil
	}
	return nil, user.ToOauthUser()
}

// linuxdoCallback linux.do回调
func (os *OauthService) linuxdoCallback(oauthConfig *oauth2.Config, provider *oidc.Provider, code, verifier, nonce string) (error, *model.OauthUser) {
	var user = &model.LinuxdoUser{}
	err, _ := os.callbackBase(oauthConfig, provider, code, verifier, nonce, user)
	if err != nil {
		return err, nil
	}
	return nil, user.ToOauthUser()
}

// oidcCallback oidc回调, 通过code获取用户信息
func (os *OauthService) oidcCallback(oauthConfig *oauth2.Config, provider *oidc.Provider, code, verifier, nonce string) (error, *model.OauthUser) {
	var user = &model.OidcUser{}
	if err, _ := os.callbackBase(oauthConfig, provider, code, verifier, nonce, user); err != nil {
		return err, nil
	}
	return nil, user.ToOauthUser()
}

// Callback: Get user information by code and op(Oauth provider)
func (os *OauthService) Callback(code, verifier, op, nonce string, fingerprint ...string) (err error, oauthUser *model.OauthUser) {
	err, oauthInfo, oauthConfig, provider := os.GetOauthConfig(op)
	// oauthType is already validated in GetOauthConfig
	if err != nil {
		return err, nil
	}
	if err := checkOAuthFingerprint(oauthInfo, fingerprint); err != nil { return err, nil }
	oauthType := oauthInfo.OauthType
	switch oauthType {
	case model.OauthTypeGithub:
		err, oauthUser = os.githubCallback(oauthConfig, provider, code, verifier, nonce)
	case model.OauthTypeLinuxdo:
		err, oauthUser = os.linuxdoCallback(oauthConfig, provider, code, verifier, nonce)
	case model.OauthTypeOidc, model.OauthTypeGoogle:
		err, oauthUser = os.oidcCallback(oauthConfig, provider, code, verifier, nonce)
	default:
		return errors.New("unsupported OAuth type"), nil
	}
	return err, oauthUser
}

func (os *OauthService) UserThirdInfo(op string, openId string) *model.UserThird {
	ut := &model.UserThird{}
	DB.Where("open_id = ? and op = ?", openId, op).First(ut)
	return ut
}

// BindOauthUser: Bind third party account
func findOAuthProvider(tx *gorm.DB, op string, lock bool) (*model.Oauth, error) {
	query := tx.Where("op = ?", op).Order("id ASC").Limit(2)
	if lock { query = query.Clauses(clause.Locking{Strength: "UPDATE"}) }
	var providers []model.Oauth
	if err := query.Find(&providers).Error; err != nil { return nil, err }
	if len(providers) == 0 { return nil, errors.New("ConfigNotFound") }
	if len(providers) != 1 { return nil, errors.New("ambiguous OAuth provider identifier") }
	return &providers[0], nil
}

// Bind pending authorization to the provider that issued the request,
// including its identity namespace and credentials.
func oauthProviderFingerprint(p *model.Oauth) string {
	fields := []interface{}{p.Id,time.Time(p.CreatedAt).UTC().Format(time.RFC3339Nano),
		p.Op,p.OauthType,p.Issuer,p.ClientId,p.ClientSecret}
	raw,_:=json.Marshal(fields)
	sum:=sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func checkOAuthFingerprint(p *model.Oauth, expected []string) error {
	if len(expected)>0 && (expected[0]=="" || expected[0]!=oauthProviderFingerprint(p)) {
		return errors.New("OAuth provider configuration has changed")
	}
	return nil
}

func (os *OauthService) ValidateProviderState(item *OauthCacheItem) error {
	if item==nil{return errors.New("invalid OAuth authorization state")}
	if item.Op==model.OauthTypeWebauth{return nil}
	provider,err:=findOAuthProvider(DB,item.Op,false)
	if err!=nil{return err}
	return checkOAuthFingerprint(provider,[]string{item.ProviderFingerprint})
}

func lockOAuthProvider(tx *gorm.DB, op string, fingerprint ...string) (*model.Oauth, error) {
	provider,err:=findOAuthProvider(tx, op, true)
	if err!=nil{return nil,err}
	if err:=checkOAuthFingerprint(provider,fingerprint);err!=nil{return nil,err}
	return provider,nil
}

func bindOAuthUserTx(tx *gorm.DB, userId uint, oauthUser *model.OauthUser, provider *model.Oauth) error {
	if userId == 0 || oauthUser == nil || strings.TrimSpace(oauthUser.OpenId) == "" {
		return errors.New("invalid OAuth identity")
	}
	var user model.User
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, userId).Error; err != nil { return err }
	if user.Status != model.COMMON_STATUS_ENABLE { return errors.New("UserDisabled") }
	var bindings []model.UserThird
	if err := tx.Where("op = ? AND (open_id = ? OR user_id = ?)", provider.Op, oauthUser.OpenId, userId).Find(&bindings).Error; err != nil { return err }
	if len(bindings) != 0 {
		if len(bindings) == 1 && bindings[0].UserId == userId && bindings[0].OpenId == oauthUser.OpenId { return nil }
		return errors.New("OauthHasBindOtherUser")
	}
	var binding model.UserThird
	binding.FromOauthUser(userId, oauthUser, provider.OauthType, provider.Op)
	return tx.Create(&binding).Error
}

func (os *OauthService) BindOauthUser(userId uint, oauthUser *model.OauthUser, op string, fingerprint ...string) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		provider, err := lockOAuthProvider(tx, op, fingerprint...)
		if err != nil { return err }
		return bindOAuthUserTx(tx, userId, oauthUser, provider)
	})
}

// UnBindOauthUser: Unbind third party account
func (os *OauthService) UnBindOauthUser(userId uint, op string) error {
	return os.UnBindThird(op, userId)
}

// UnBindThird: Unbind third party account
func (os *OauthService) UnBindThird(op string, userId uint) error {
	return DB.Where("user_id = ? and op = ?", userId, op).Delete(&model.UserThird{}).Error
}

// DeleteUserByUserId: When user is deleted, delete all third party bindings
func (os *OauthService) DeleteUserByUserId(userId uint) error {
	return DB.Where("user_id = ?", userId).Delete(&model.UserThird{}).Error
}

// InfoById 根据id获取Oauth信息
func (os *OauthService) InfoById(id uint) *model.Oauth {
	oauthInfo := &model.Oauth{}
	DB.Where("id = ?", id).First(oauthInfo)
	return oauthInfo
}

// InfoByOp 根据op获取Oauth信息
func (os *OauthService) InfoByOp(op string) *model.Oauth {
	provider, err := findOAuthProvider(DB, op, false)
	if err != nil { return &model.Oauth{} }
	return provider
}

// Helper function to get scopes by operation
func (os *OauthService) getScopesByOp(op string) []string {
	scopes := os.InfoByOp(op).Scopes
	return os.constructScopes(scopes)
}

// Helper function to construct scopes
func (os *OauthService) constructScopes(scopes string) []string {
	scopes = strings.TrimSpace(scopes)
	if scopes == "" {
		scopes = model.OIDC_DEFAULT_SCOPES
	}
	result := make([]string, 0)
	seen := make(map[string]bool)
	for _, scope := range strings.Split(scopes, ",") {
		scope = strings.TrimSpace(scope)
		if scope != "" && !seen[scope] { result = append(result, scope); seen[scope] = true }
	}
	if len(result) == 0 { return strings.Split(model.OIDC_DEFAULT_SCOPES, ",") }
	return result
}

func (os *OauthService) List(page, pageSize uint, where func(tx *gorm.DB), sort ...string) *model.OauthList {
	res, _ := os.ListWithError(page, pageSize, where, sort...)
	return res
}

func (os *OauthService) ListWithError(page, pageSize uint, where func(tx *gorm.DB), sort ...string) (*model.OauthList, error) {
	page, pageSize = NormalizePagination(page, pageSize)
	res := &model.OauthList{Oauths: make([]*model.Oauth, 0)}
	res.Page, res.PageSize = int64(page), int64(pageSize)
	tx := DB.Model(&model.Oauth{})
	if where != nil { where(tx) }
	if err := tx.Count(&res.Total).Error; err != nil { return res, err }
	if err := tx.Order("id ASC").Scopes(Paginate(page,pageSize), SortScope(sort...)).Find(&res.Oauths).Error; err != nil { return res, err }
	return res, nil
}

// GetOauthProviderDisplayNames returns user-configured labels keyed by stable authentication identifiers.
func (os *OauthService) GetOauthProviderDisplayNames() map[string]string {
	var rows []model.Oauth
	if err := DB.Select("op, display_name").Find(&rows).Error; err != nil {
		return map[string]string{}
	}
	labels := make(map[string]string, len(rows))
	for _, provider := range rows {
		label := strings.TrimSpace(provider.DisplayName)
		if label == "" { label = provider.Op }
		labels[provider.Op] = label
	}
	return labels
}

// GetTypeByOp 根据op获取OauthType
func (os *OauthService) GetTypeByOp(op string) (error, string) {
	provider, err := findOAuthProvider(DB, op, false)
	if err != nil { return err, "" }
	return nil, provider.OauthType
}

// ValidateOauthProvider 验证Oauth提供者是否正确
func (os *OauthService) ValidateOauthProvider(op string) error {
	if !os.IsOauthProviderExist(op) {
		return fmt.Errorf("OAuth provider with op '%s' not found", op)
	}
	return nil
}

// IsOauthProviderExist 验证Oauth提供者是否存在
func (os *OauthService) IsOauthProviderExist(op string) bool {
	_, err := findOAuthProvider(DB, op, false)
	return err == nil
}

// Serialize provider configuration changes within the API process. Provider
// lookup also rejects ambiguous identifiers before authenticating identities.
var oauthProviderMu sync.Mutex

func checkOAuthIdentifier(tx *gorm.DB, op string, id uint) error {
	var count int64
	query := tx.Model(&model.Oauth{}).Where("op = ?", op)
	if id != 0 { query = query.Where("id <> ?", id) }
	if err := query.Count(&count).Error; err != nil { return err }
	if count != 0 { return errors.New("OAuth provider identifier already exists") }
	return nil
}

func (os *OauthService) Create(oauthInfo *model.Oauth) error {
	if oauthInfo == nil { return errors.New("invalid OAuth provider") }
	if err := oauthInfo.FormatOauthInfo(); err != nil { return err }
	oauthProviderMu.Lock()
	defer oauthProviderMu.Unlock()
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := checkOAuthIdentifier(tx, oauthInfo.Op, 0); err != nil { return err }
		return tx.Create(oauthInfo).Error
	})
}

func (os *OauthService) Delete(oauthInfo *model.Oauth) error {
	if oauthInfo == nil || oauthInfo.Id == 0 { return gorm.ErrRecordNotFound }
	oauthProviderMu.Lock()
	defer oauthProviderMu.Unlock()
	return DB.Transaction(func(tx *gorm.DB) error {
		var current model.Oauth
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, oauthInfo.Id).Error; err != nil { return err }
		// Existing ambiguous configurations must be resolved explicitly before
		// deleting bindings that cannot be attributed to a particular provider.
		if err := checkOAuthIdentifier(tx, current.Op, current.Id); err != nil { return err }
		if err := tx.Where("op = ?", current.Op).Delete(&model.UserThird{}).Error; err != nil { return err }
		return tx.Delete(&current).Error
	})
}

func (os *OauthService) Update(oauthInfo *model.Oauth) error {
	if oauthInfo == nil || oauthInfo.Id == 0 { return gorm.ErrRecordNotFound }
	if err := oauthInfo.FormatOauthInfo(); err != nil { return err }
	oauthProviderMu.Lock()
	defer oauthProviderMu.Unlock()
	return DB.Transaction(func(tx *gorm.DB) error {
		var current model.Oauth
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, oauthInfo.Id).Error; err != nil { return err }
		if err := checkOAuthIdentifier(tx, oauthInfo.Op, oauthInfo.Id); err != nil { return err }
		if current.Op != oauthInfo.Op || current.OauthType != oauthInfo.OauthType ||
			current.Issuer != oauthInfo.Issuer || current.ClientId != oauthInfo.ClientId {
			var count int64
			if err := tx.Model(&model.UserThird{}).Where("op = ?", current.Op).Count(&count).Error; err != nil { return err }
			if count != 0 { return errors.New("OAuth identity settings cannot change while accounts are bound") }
		}
		return tx.Model(&current).Updates(map[string]interface{}{
			"op": oauthInfo.Op, "oauth_type": oauthInfo.OauthType,
			"display_name": oauthInfo.DisplayName, "client_id": oauthInfo.ClientId,
			"client_secret": oauthInfo.ClientSecret, "auto_register": oauthInfo.AutoRegister,
			"auto_group_ids": oauthInfo.AutoGroupIds, "issuer": oauthInfo.Issuer,
			"scopes": oauthInfo.Scopes, "pkce_enable": oauthInfo.PkceEnable,
			"pkce_method": oauthInfo.PkceMethod,
		}).Error
	})
}

// GetOauthProviders 获取所有的provider
func (os *OauthService) GetOauthProviders() []string {
	var res []string
	DB.Model(&model.Oauth{}).Pluck("op", &res)
	return res
}

// getGithubPrimaryEmail: Get the primary email of the user from Github
func (os *OauthService) getGithubPrimaryEmail(client *http.Client, githubUser *model.GithubUser) error {
	// the client is already set with the token
	resp, err := client.Get("https://api.github.com/user/emails")
	if err != nil {
		return fmt.Errorf("failed to fetch emails: %w", err)
	}
	defer resp.Body.Close()

	// check the response status code
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to fetch emails: %s", resp.Status)
	}

	// decode the response
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&emails); err != nil {
		return fmt.Errorf("failed to decode response: %w", err)
	}

	// find the primary verified email
	for _, e := range emails {
		if e.Primary && e.Verified {
			githubUser.Email = e.Email
			githubUser.VerifiedEmail = e.Verified
			return nil
		}
	}

	return fmt.Errorf("no primary verified email found")
}
