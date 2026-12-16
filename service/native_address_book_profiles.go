package service

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

type NativeAddressBookProfile struct {
	GroupID, OwnerID, CollectionID uint
	Name, Owner                    string
	Rule                           int
}

// ReadOwnedProfilePage fetches just the requested part of the personal GUID
// block. Keep its count and page in the same snapshot, including on PostgreSQL.
func ReadOwnedProfilePage(ctx context.Context, userID, offset, limit uint) ([]model.AddressBookCollection, uint, error) {
	if userID == 0 || limit > MaxPageSize {
		return nil, 0, errors.New("invalid personal profile page")
	}
	var rows []model.AddressBookCollection
	var count int64
	err := DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		owned := tx.Model(&model.AddressBookCollection{}).Where("user_id = ?", userID)
		if err := owned.Count(&count).Error; err != nil {
			return err
		}
		if limit == 0 || offset >= uint(count) {
			return nil
		}
		// The client orders GUIDs as strings, so 10 must sort before 2.
		order := "CAST(id AS TEXT)"
		switch tx.Dialector.Name() {
		case "mysql":
			order = "CAST(id AS CHAR)"
		case "postgres":
			order = "CAST(id AS TEXT) COLLATE \"C\""
		}
		return owned.Select("id", "name").Order(order).Offset(int(offset)).Limit(int(limit)).Find(&rows).Error
	}, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, 0, err
	}
	return rows, uint(count), nil
}

// ReadSharedAddressBookProfiles resolves shared books only. Personal books
// are paged separately because their GUIDs form one contiguous block.
func ReadSharedAddressBookProfiles(user *model.User) ([]NativeAddressBookProfile, error) {
	var profiles []NativeAddressBookProfile
	books := &AddressBookService{}
	rules, err := books.collectionReadRules(user)
	if err != nil {
		return nil, err
	}
	unique := make(map[uint]bool, len(rules))
	ids := make([]uint, 0, len(rules))
	for _, rule := range rules {
		if !unique[rule.CollectionId] {
			unique[rule.CollectionId] = true
			ids = append(ids, rule.CollectionId)
		}
	}
	// Keep each collection, rule, and owner lookup below driver parameter limits.
	for len(ids) > 0 {
		n := min(250, len(ids))
		var shared []*model.AddressBookCollection
		if err := DB.Select("id", "user_id", "name").Where("id IN ? AND user_id <> ?", ids[:n], user.Id).Find(&shared).Error; err != nil {
			return nil, err
		}
		ids = ids[n:]
		if len(shared) == 0 {
			continue
		}
		effective, err := books.BatchUserMaxRules(user, shared)
		if err != nil {
			return nil, err
		}
		ownerIDs := make([]uint, 0, len(shared))
		for _, book := range shared {
			if effective[book.Id] >= model.ShareAddressBookRuleRuleRead {
				ownerIDs = append(ownerIDs, book.UserId)
			}
		}
		if len(ownerIDs) == 0 {
			continue
		}
		var owners []model.User
		if err := DB.Select("id", "username", "group_id").Where("id IN ?", distinctUserIDs(ownerIDs)).Find(&owners).Error; err != nil {
			return nil, err
		}
		byID := make(map[uint]*model.User, len(owners))
		for i := range owners {
			byID[owners[i].Id] = &owners[i]
		}
		for _, book := range shared {
			owner := byID[book.UserId]
			if owner == nil || effective[book.Id] < model.ShareAddressBookRuleRuleRead {
				continue
			}
			profiles = append(profiles, NativeAddressBookProfile{
				GroupID: owner.GroupId, OwnerID: book.UserId, CollectionID: book.Id,
				Name: book.Name, Owner: owner.Username, Rule: effective[book.Id],
			})
		}
	}
	return profiles, nil
}
