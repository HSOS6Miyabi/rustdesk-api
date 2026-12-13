package model

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

const OIDC_DEFAULT_SCOPES = "openid,profile,email"

const (
	// make sure the value shouldbe lowercase
	OauthTypeGithub  string = "github"
	OauthTypeGoogle  string = "google"
	OauthTypeOidc    string = "oidc"
	OauthTypeWebauth string = "webauth"
	OauthTypeLinuxdo string = "linuxdo"
	PKCEMethodS256   string = "S256"
	PKCEMethodPlain  string = "plain"
)

// Validate the oauth type
func ValidateOauthType(oauthType string) error {
	switch oauthType {
	case OauthTypeGithub, OauthTypeGoogle, OauthTypeOidc, OauthTypeWebauth, OauthTypeLinuxdo:
		return nil
	default:
		return errors.New("invalid Oauth type")
	}
}

const (
	UserEndpointGithub  string = "https://api.github.com/user"
	UserEndpointLinuxdo string = "https://connect.linux.do/api/user"
	IssuerGoogle        string = "https://accounts.google.com"
)

type Oauth struct {
	IdModel
	Op           string `json:"op"`
	DisplayName  string `json:"display_name" gorm:"default:'';not null"`
	OauthType    string `json:"oauth_type"`
	ClientId     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	//RedirectUrl  string `json:"redirect_url"`
	AutoRegister *bool  `json:"auto_register"`
	AutoGroupIds string `json:"auto_group_ids" gorm:"default:'';not null"`
	Scopes       string `json:"scopes"`
	Issuer       string `json:"issuer"`
	PkceEnable   *bool  `json:"pkce_enable"`
	PkceMethod   string `json:"pkce_method"`
	TimeModel
}

// Helper function to format oauth info, it's used in the update and create method
func (oa *Oauth) FormatOauthInfo() error {
	oauthType := strings.TrimSpace(oa.OauthType)
	err := ValidateOauthType(oauthType)
	if err != nil {
		return err
	}
	oa.OauthType = oauthType
	switch oauthType {
	case OauthTypeGithub:
		oa.Op = OauthTypeGithub
	case OauthTypeGoogle:
		oa.Op = OauthTypeGoogle
	case OauthTypeLinuxdo:
		oa.Op = OauthTypeLinuxdo
	}
	// check if the op is empty, set the default value
	oa.Op = strings.TrimSpace(oa.Op)
	if oa.Op == "" && oauthType == OauthTypeOidc {
		oa.Op = OauthTypeOidc
	}
	if oa.Op == "" {
		return errors.New("OAuth provider identifier is required")
	}
	if oa.Op == OauthTypeWebauth && oauthType != OauthTypeWebauth {
		return errors.New("OAuth provider identifier is reserved")
	}
	// check the issuer, if the oauth type is google and the issuer is empty, set the issuer to the default value
	oa.Issuer = strings.TrimSpace(oa.Issuer)
	// If the oauth type is google and the issuer is empty, set the issuer to the default value
	if oauthType == OauthTypeGoogle && oa.Issuer == "" {
		oa.Issuer = IssuerGoogle
	}
	oa.DisplayName = strings.TrimSpace(oa.DisplayName)
	if len([]rune(oa.DisplayName)) > 80 {
		return errors.New("OAuth display name must be at most 80 characters")
	}
	if oa.PkceEnable == nil {
		oa.PkceEnable = new(bool)
		*oa.PkceEnable = false
	}
	oa.PkceMethod = strings.TrimSpace(oa.PkceMethod)
	if oa.PkceMethod == "" {
		oa.PkceMethod = PKCEMethodS256
	}
	if oa.PkceMethod != PKCEMethodS256 && oa.PkceMethod != PKCEMethodPlain {
		return errors.New("invalid OAuth PKCE method")
	}
	return nil
}

type OauthUser struct {
	OpenId        string `json:"open_id" gorm:"not null;index"`
	Name          string `json:"name"`
	Username      string `json:"username"`
	Email         string `json:"email"`
	VerifiedEmail bool   `json:"verified_email,omitempty"`
	Picture       string `json:"picture,omitempty"`
}

func (ou *OauthUser) ToUser(user *User, overideUsername bool) {
	if overideUsername {
		user.Username = ou.Username
	}
	user.Email = ou.Email
	user.Nickname = ou.Name
	user.Avatar = ExternalAvatarURL(ou.Picture)
}

type OauthUserBase struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type OidcUser struct {
	OauthUserBase
	Sub               string `json:"sub"`
	VerifiedEmail     bool   `json:"email_verified"`
	EmailVerificationPresent bool `json:"-"`
	PreferredUsername string `json:"preferred_username"`
	Username          string `json:"username"`
	Login             string `json:"login"`
	UID               string `json:"uid"`
	UniqueName        string `json:"unique_name"`
	DisplayName       string `json:"displayName"`
	DisplayNameAlt    string `json:"display_name"`
	GivenName         string `json:"given_name"`
	FamilyName        string `json:"family_name"`
	Picture           string `json:"picture"`
}

// UnmarshalJSON tolerates non-string vendor extensions without weakening
// validation of the standard identity claims.
func (ou *OidcUser) UnmarshalJSON(data []byte) error {
	var core struct {
		OauthUserBase
		Sub string `json:"sub"`
		VerifiedEmail *bool `json:"email_verified"`
		PreferredUsername string `json:"preferred_username"`
		Picture string `json:"picture"`
	}
	if err := json.Unmarshal(data, &core); err != nil { return err }
	*ou = OidcUser{OauthUserBase:core.OauthUserBase, Sub:core.Sub, PreferredUsername:core.PreferredUsername, Picture:core.Picture}
	if core.VerifiedEmail != nil {
		ou.VerifiedEmail, ou.EmailVerificationPresent = *core.VerifiedEmail, true
	}
	var claims map[string]json.RawMessage
	if err := json.Unmarshal(data, &claims); err != nil { return err }
	for key, target := range map[string]*string{
		"username":&ou.Username, "login":&ou.Login, "uid":&ou.UID, "unique_name":&ou.UniqueName,
		"displayName":&ou.DisplayName, "display_name":&ou.DisplayNameAlt, "given_name":&ou.GivenName, "family_name":&ou.FamilyName,
	} {
		if raw, ok := claims[key]; ok { _ = json.Unmarshal(raw, target) }
	}
	return nil
}

// MergeMissingProfile uses the verified ID token as a fallback for claims
// omitted by UserInfo. Subject verification is performed by the caller.
func (ou *OidcUser) MergeMissingProfile(token OidcUser) {
	if ou.Email == "" {
		ou.Email, ou.VerifiedEmail, ou.EmailVerificationPresent = token.Email, token.VerifiedEmail, token.EmailVerificationPresent
	} else if !ou.EmailVerificationPresent && strings.EqualFold(ou.Email, token.Email) && token.VerifiedEmail {
		ou.VerifiedEmail, ou.EmailVerificationPresent = true, true
	}
	for _, pair := range []struct { target *string; fallback string }{
		{&ou.PreferredUsername, token.PreferredUsername},
		{&ou.Username, token.Username}, {&ou.Login, token.Login},
		{&ou.UID, token.UID}, {&ou.UniqueName, token.UniqueName},
		{&ou.Name, token.Name}, {&ou.DisplayName, token.DisplayName},
		{&ou.DisplayNameAlt, token.DisplayNameAlt}, {&ou.GivenName, token.GivenName},
		{&ou.FamilyName, token.FamilyName}, {&ou.Picture, token.Picture},
	} {
		if strings.TrimSpace(*pair.target) == "" { *pair.target = pair.fallback }
	}
	if !UsableProfileUsername(strings.TrimSpace(ou.PreferredUsername)) &&
		UsableProfileUsername(strings.TrimSpace(token.PreferredUsername)) {
		ou.PreferredUsername = token.PreferredUsername
	}
}

func (ou *OidcUser) ToOauthUser() *OauthUser {
	var username, name string
	for _, candidate := range []string{ou.PreferredUsername, ou.Username, ou.Login, ou.UID, ou.UniqueName} {
		if value := strings.TrimSpace(candidate); UsableProfileUsername(value) {
			username = value
			break
		}
	}
	for _, candidate := range []string{ou.Name, ou.DisplayName, ou.DisplayNameAlt, strings.TrimSpace(ou.GivenName+" "+ou.FamilyName)} {
		if name = strings.TrimSpace(candidate); name != "" { break }
	}

	return &OauthUser{
		OpenId:        ou.Sub,
		Name:          name,
		Username:      username,
		Email:         ou.Email,
		VerifiedEmail: ou.VerifiedEmail,
		Picture:       ou.Picture,
	}
}

type GithubUser struct {
	OauthUserBase
	Id            int    `json:"id"`
	Login         string `json:"login"`
	AvatarUrl     string `json:"avatar_url"`
	VerifiedEmail bool   `json:"verified_email"`
}

func (gu *GithubUser) ToOauthUser() *OauthUser {
	username := strings.ToLower(gu.Login)
	return &OauthUser{
		OpenId:        strconv.Itoa(gu.Id),
		Name:          gu.Name,
		Username:      username,
		Email:         gu.Email,
		VerifiedEmail: gu.VerifiedEmail,
		Picture:       gu.AvatarUrl,
	}
}

type LinuxdoUser struct {
	OauthUserBase
	Id       int    `json:"id"`
	Username string `json:"username"`
	Avatar   string `json:"avatar_url"`
	VerifiedEmail bool `json:"email_verified"`
}

func (lu *LinuxdoUser) ToOauthUser() *OauthUser {
	return &OauthUser{
		OpenId:        strconv.Itoa(lu.Id),
		Name:          lu.Name,
		Username:      strings.ToLower(lu.Username),
		Email:         lu.Email,
		VerifiedEmail: lu.VerifiedEmail,
		Picture:       lu.Avatar,
	}
}

type OauthList struct {
	Oauths []*Oauth `json:"list"`
	Pagination
}
