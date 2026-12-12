package service

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"strings"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/lib/storage"
	"github.com/lejianwen/rustdesk-api/v2/model"
)

const avatarFixture = "UklGRsAAAABXRUJQVlA4ILQAAAAwEQCdASoAAQABPnk8nEskoyKhoCgAkA8JaW7hdrEe3AAAFZu14uTkPfbJyHvtk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32ycfwAD+/z5Vf//iHOhzoczGf//Ys5bAtKd1tdwIAAAAAAAAAAA="
const wrongSizeFixture = "UklGRsAAAABXRUJQVlA4ILQAAAAwEQCdASr/AAABPnk8nEskoyKhoCgAkA8JaW7hdrEe3AAAFZu14uTkPfbJyHvtk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32ycfwAD+/z5Vf//iHOhzoczGf//Ys5bAtKd1tdwIAAAAAAAAAAA="

func avatarTestData(t *testing.T, value string) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(value)
	if err != nil { t.Fatal(err) }
	return data
}

func TestAvatarValidation(t *testing.T) {
	good := avatarTestData(t, avatarFixture)
	if err := ValidateAvatar(good); err != nil { t.Fatal(err) }
	// A small canvas header must not conceal an oversized coded frame.
	extended := append([]byte(nil), good[:12]...)
	extended = append(extended, []byte{'V','P','8','X',10,0,0,0,0,0,0,0,255,0,0,255,0,0}...)
	extended = append(extended, good[12:]...)
	binary.LittleEndian.PutUint32(extended[4:8], uint32(len(extended)-8))
	binary.LittleEndian.PutUint16(extended[44:46], 0x3fff)
	binary.LittleEndian.PutUint16(extended[46:48], 0x3fff)
	for _, invalid := range [][]byte{
		extended,
		nil, []byte("not an image"), good[:len(good)-1],
		append(append([]byte(nil), good...), []byte("unexpected data")...),
		avatarTestData(t, wrongSizeFixture), make([]byte, AvatarMaxBytes+1),
	} {
		if !errors.Is(ValidateAvatar(invalid), ErrInvalidAvatar) { t.Fatal("accepted invalid avatar") }
	}
}

func setupAvatarStorage(t *testing.T) {
	t.Helper()
	previous := FileStorage
	store, err := storage.New(storage.Options{LocalDir:t.TempDir()})
	if err != nil { t.Fatal(err) }
	FileStorage = store
	t.Cleanup(func(){ store.Close(); FileStorage = previous })
}

func avatarVersion(path string) string {
	parts := strings.Split(path, "/")
	return parts[len(parts)-1]
}

func TestAvatarReplacementRemovalAndAccountDeletion(t *testing.T) {
	users, cleanup := userDeletionTestDB(t)
	defer cleanup()
	setupAvatarStorage(t)
	ctx := context.Background()
	user := users["member"]
	data := avatarTestData(t, avatarFixture)
	first, err := ReplaceUserAvatar(ctx, user.Id, data)
	if err != nil { t.Fatal(err) }
	firstKey, ok := model.ManagedAvatarKey(user.Id, first)
	if !ok { t.Fatal(first) }
	if _, err := OpenUserAvatar(ctx, users["other"].Id, avatarVersion(first)); !errors.Is(err, storage.ErrNotFound) { t.Fatal(err) }
	if result, err := OpenUserAvatar(ctx,user.Id,avatarVersion(first)); err != nil || string(result)!=string(data) { t.Fatalf("read: %v",err) }
	second, err := ReplaceUserAvatar(ctx, user.Id, data)
	if err != nil || first==second { t.Fatalf("replacement: %s %v",second,err) }
	if _,err := FileStorage.Stat(ctx,firstKey); !errors.Is(err,storage.ErrNotFound) { t.Fatal("old object still exists",err) }
	if _,err := OpenUserAvatar(ctx,user.Id,avatarVersion(first)); !errors.Is(err,storage.ErrNotFound) { t.Fatal("old URL still available",err) }
	if err := RemoveUserAvatar(ctx,user.Id);err!=nil { t.Fatal(err) }
	if err := RemoveUserAvatar(ctx,user.Id);err!=nil { t.Fatal(err) }
	secondKey,_ := model.ManagedAvatarKey(user.Id,second)
	if _,err := FileStorage.Stat(ctx,secondKey);!errors.Is(err,storage.ErrNotFound) { t.Fatal(err) }
	third,err := ReplaceUserAvatar(ctx,user.Id,data)
	if err!=nil {t.Fatal(err)}
	if err := AllService.UserService.Delete(user);err!=nil {t.Fatal(err)}
	thirdKey,_ := model.ManagedAvatarKey(user.Id,third)
	if _,err := FileStorage.Stat(ctx,thirdKey);!errors.Is(err,storage.ErrNotFound) { t.Fatal(err) }
	if _,err := OpenUserAvatar(ctx,user.Id,avatarVersion(third));!errors.Is(err,storage.ErrNotFound) {t.Fatal(err)}
}

func TestDisabledAvatarIsNotAccessible(t *testing.T) {
	cleanup := setupGroupDB(t)
	defer cleanup()
	setupAvatarStorage(t)
	user := model.User{Username:"avatar-test",Status:model.COMMON_STATUS_ENABLE}
	if err:=DB.Create(&user).Error;err!=nil {t.Fatal(err)}
	ctx:=context.Background()
	data:=avatarTestData(t,avatarFixture)
	avatar,err:=ReplaceUserAvatar(ctx,user.Id,data)
	if err!=nil {t.Fatal(err)}
	if err:=DB.Model(&user).Update("status",model.COMMON_STATUS_DISABLED).Error;err!=nil {t.Fatal(err)}
	if _,err=OpenUserAvatar(ctx,user.Id,avatarVersion(avatar));!errors.Is(err,storage.ErrNotFound){t.Fatal(err)}
}

func TestBrowserCanvasAvatarValidation(t *testing.T) {
	// Chromium sRGB canvas output with metadata removed, with and without alpha.
	for _, fixture := range []string{
		"UklGRtwAAABXRUJQVlA4WAoAAAAAAAAA/wAA/wAAVlA4IL4AAABwEQCdASoAAQABPnk8nEskoyKhoCgAkA8JaW7hdrEe3AfgAAAT2Ae+2TkPfbJyHvtk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32ych77ZOQ99snIe+2TkPfbJyHvtk5D32ycKAAP7/a63///FnIxHZ5v//8Ka+FNfCmv+EZe/9uuZcrdAgAAAAAAAAAAAA",
		"UklGRjoBAABXRUJQVlA4WAoAAAAQAAAA/wAA/wAAQUxQSBcAAAABDzD/ERFCSED4f1o0QUT/J8BM3n+DDwBWUDgg/AAAAFATAJ0BKgABAAE+eTybSqSjIqGiKACQDwlpbuF2AQccB+AAARcb6lsaBoN8Hl4hbsYMmoArxC4vvzrMvELjfTf8rzGIXG+pbS2Lo31NQBVNfDfU1AFeH+MGTUAV4hcX351mXiFxvpv+V5jELjfUtpbF0b6moAqmvhvqagCvD/GDJqAK8QuL786zLxC4303/K8xiFxvqW0ti6N9TUAVTXw31LQAA/v8hzj//izkYjs83//wpr4U18Ka/4Rlr5qbf/WXtNvE7u3Zd27Lu0JuEkIjB4IAdvA5rWQmnwOa1kJp8DmtZCafA5rWQmnwOa1kJp8DmtZCafA5rWQgAAA==",
	} {
		if err := ValidateAvatar(avatarTestData(t, fixture)); err != nil {
			t.Fatal(err)
		}
	}
}
