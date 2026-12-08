package service

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/lejianwen/rustdesk-api/v2/lib/storage"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"golang.org/x/image/webp"
	"gorm.io/gorm"
)

const (
	AvatarPixels = 256
	AvatarMaxBytes int64 = 256 << 10
)

var (
	ErrInvalidAvatar = errors.New("头像必须是 256×256 像素的静态 WebP 图片")
	ErrAvatarConflict = errors.New("头像已被其他操作修改，请刷新后重试")
	ErrAvatarUnavailable = errors.New("头像存储暂时不可用")
)

// ValidateAvatar checks the complete container and decodes the image before
// storing it. Restricting the dimensions before decoding bounds pixel memory.
// Canvas-generated avatars have no animation or application metadata.
func ValidateAvatar(data []byte) error {
	if len(data) < 20 || int64(len(data)) > AvatarMaxBytes ||
		string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" ||
		uint64(binary.LittleEndian.Uint32(data[4:8]))+8 != uint64(len(data)) {
		return ErrInvalidAvatar
	}
	var imageChunk, extended, alpha bool
	for pos := 12; pos < len(data); {
		if len(data)-pos < 8 {
			return ErrInvalidAvatar
		}
		kind := string(data[pos:pos+4])
		size := uint64(binary.LittleEndian.Uint32(data[pos+4:pos+8]))
		end := uint64(pos)+8+size
		next := end+(size&1)
		if next > uint64(len(data)) {
			return ErrInvalidAvatar
		}
		if size&1 != 0 && data[end] != 0 {
			return ErrInvalidAvatar
		}
		frame := data[pos+8:int(end)]
		switch kind {
		case "VP8X":
			if pos != 12 || extended || size != 10 ||
				data[pos+8]&^byte(0x10) != 0 || data[pos+9] != 0 ||
				data[pos+10] != 0 || data[pos+11] != 0 {
				return ErrInvalidAvatar
			}
			width := 1 + int(frame[4]) + int(frame[5])<<8 + int(frame[6])<<16
			height := 1 + int(frame[7]) + int(frame[8])<<8 + int(frame[9])<<16
			if width != AvatarPixels || height != AvatarPixels {
				return ErrInvalidAvatar
			}
			extended = true
		case "ALPH":
			if !extended || alpha || imageChunk || size == 0 {
				return ErrInvalidAvatar
			}
			alpha = true
		case "VP8 ", "VP8L":
			if imageChunk || size == 0 || (kind == "VP8L" && alpha) {
				return ErrInvalidAvatar
			}
			// The extended header alone does not bound the decoded frame.
			if kind == "VP8 " {
				if len(frame) < 10 || frame[0]&1 != 0 ||
					!bytes.Equal(frame[3:6], []byte{0x9d, 0x01, 0x2a}) ||
					binary.LittleEndian.Uint16(frame[6:8])&0x3fff != AvatarPixels ||
					binary.LittleEndian.Uint16(frame[8:10])&0x3fff != AvatarPixels {
					return ErrInvalidAvatar
				}
			} else {
				if len(frame) < 5 || frame[0] != 0x2f {
					return ErrInvalidAvatar
				}
				bits := binary.LittleEndian.Uint32(frame[1:5])
				if 1+(bits&0x3fff) != AvatarPixels ||
					1+((bits>>14)&0x3fff) != AvatarPixels || bits>>29 != 0 {
					return ErrInvalidAvatar
				}
			}
			imageChunk = true
		default:
			return ErrInvalidAvatar
		}
		pos = int(next)
	}
	if !imageChunk {
		return ErrInvalidAvatar
	}
	conf, err := webp.DecodeConfig(bytes.NewReader(data))
	if err != nil || conf.Width != AvatarPixels || conf.Height != AvatarPixels {
		return ErrInvalidAvatar
	}
	img, err := webp.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Dx() != AvatarPixels || img.Bounds().Dy() != AvatarPixels {
		return ErrInvalidAvatar
	}
	return nil
}

func currentAvatar(ctx context.Context, userID uint) (model.User, error) {
	var user model.User
	err := DB.WithContext(ctx).Select("id", "avatar", "status").
		Where("id = ? AND status = ?", userID, model.COMMON_STATUS_ENABLE).Take(&user).Error
	return user, err
}

// discardAvatar only removes an object owned by the account. Its URL becomes
// inaccessible as soon as the database reference changes, even if cleanup fails.
func discardAvatar(userID uint, avatar string) {
	key, ok := model.ManagedAvatarKey(userID, avatar)
	if !ok || FileStorage == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := FileStorage.Delete(ctx, key); err != nil && Logger != nil {
		Logger.WithError(err).WithField("user_id", userID).Warn("could not remove unused avatar file")
	}
}

// ReplaceUserAvatar stores a new version before publishing its database reference.
// Comparing the previous value prevents concurrent updates from deleting the
// winning image or publishing an image for a deleted/disabled account.
func ReplaceUserAvatar(ctx context.Context, userID uint, data []byte) (string, error) {
	if err := ValidateAvatar(data); err != nil {
		return "", err
	}
	if FileStorage == nil {
		return "", ErrAvatarUnavailable
	}
	user, err := currentAvatar(ctx, userID)
	if err != nil {
		return "", err
	}
	key, err := storage.NewKey("avatars/"+strconv.FormatUint(uint64(userID), 10), ".webp")
	if err != nil {
		return "", err
	}
	avatar := model.AvatarPathPrefix+strings.TrimPrefix(key, "avatars/")
	if _, err := FileStorage.Put(ctx, key, "image/webp", bytes.NewReader(data), int64(len(data))); err != nil {
		discardAvatar(userID, avatar)
		if Logger != nil {
			Logger.WithError(err).Warn("avatar storage write failed")
		}
		return "", ErrAvatarUnavailable
	}
	result := DB.WithContext(ctx).Model(&model.User{}).
		Where("id = ? AND avatar = ? AND status = ?", userID, user.Avatar, model.COMMON_STATUS_ENABLE).
		Update("avatar", avatar)
	if result.Error != nil || result.RowsAffected != 1 {
		// A cancelled request can race with a successful SQL commit. Never remove
		// an image unless a fresh database read confirms it is unreferenced.
		var count int64
		check := DB.Model(&model.User{}).Where("id = ? AND avatar = ?", userID, avatar).Count(&count)
		if check.Error == nil && count == 0 {
			discardAvatar(userID, avatar)
		}
		if check.Error == nil && count == 1 {
			discardAvatar(userID, user.Avatar)
			return avatar, nil
		}
		if result.Error != nil {
			return "", result.Error
		}
		return "", ErrAvatarConflict
	}
	discardAvatar(userID, user.Avatar)
	return avatar, nil
}

func RemoveUserAvatar(ctx context.Context, userID uint) error {
	user, err := currentAvatar(ctx, userID)
	if err != nil {
		return err
	}
	if user.Avatar == "" {
		return nil
	}
	result := DB.WithContext(ctx).Model(&model.User{}).
		Where("id = ? AND avatar = ? AND status = ?", userID, user.Avatar, model.COMMON_STATUS_ENABLE).
		Update("avatar", "")
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrAvatarConflict
	}
	discardAvatar(userID, user.Avatar)
	return nil
}

// OpenUserAvatar exposes only the current avatar of an enabled account. The
// random version is a capability required by native RustDesk clients, which
// request images without an Authorization header.
func OpenUserAvatar(ctx context.Context, userID uint, version string) ([]byte, error) {
	avatar := fmt.Sprintf("/avatar/%d/%s", userID, version)
	key, ok := model.ManagedAvatarKey(userID, avatar)
	if !ok {
		return nil, storage.ErrNotFound
	}
	if FileStorage == nil {
		return nil, ErrAvatarUnavailable
	}
	var user model.User
	err := DB.WithContext(ctx).Select("id").Where("id = ? AND avatar = ? AND status = ?", userID, avatar, model.COMMON_STATUS_ENABLE).Take(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, storage.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	body, info, err := FileStorage.Open(ctx, key)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	if info.Size < 20 || info.Size > AvatarMaxBytes {
		return nil, ErrAvatarUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(body, AvatarMaxBytes+1))
	if err != nil || int64(len(data)) != info.Size {
		return nil, ErrAvatarUnavailable
	}
	return data, nil
}
