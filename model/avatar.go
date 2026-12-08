package model

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const AvatarPathPrefix = "/avatar/"

var avatarPathPattern = regexp.MustCompile(`^/avatar/([1-9][0-9]{0,19})/([0-9a-f]{48}\.webp)$`)

// ManagedAvatarKey accepts only a versioned path belonging to the specified account.
func ManagedAvatarKey(userID uint, avatar string) (string, bool) {
	match := avatarPathPattern.FindStringSubmatch(avatar)
	if match == nil || userID == 0 || match[1] != strconv.FormatUint(uint64(userID), 10) {
		return "", false
	}
	return "avatars/" + match[1] + "/" + match[2], true
}

// ExternalAvatarURL preserves HTTPS identity-provider avatars without giving the
// service permission to fetch remote URLs or accept active image content.
func ExternalAvatarURL(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 2048 || strings.ContainsAny(value, "\r\n\t\\") {
		return ""
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
		return ""
	}
	return value
}

func (u *User) AvatarURL() string {
	if u == nil {
		return ""
	}
	if _, ok := ManagedAvatarKey(u.Id, u.Avatar); ok {
		return u.Avatar
	}
	return ExternalAvatarURL(u.Avatar)
}
