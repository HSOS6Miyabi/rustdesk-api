package service

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/model/custom_types"
	"gorm.io/gorm"
)

type AddressBookImportResult struct {
	Created int `json:"created"`
	Updated int `json:"updated"`
}

func ExportAddressBookCSV(ownerID uint, writer io.Writer) error {
	if ownerID == 0 {
		return errors.New("account ID is required")
	}
	var entries []model.AddressBook
	if err := DB.Select("row_id,id,alias,hostname,username,platform,collection_id,tags,note,force_always_relay").
		Where("user_id = ?", ownerID).
		Order("collection_id ASC, id ASC, row_id ASC").
		Limit(AddressBookCSVMaxEntries + 1).Find(&entries).Error; err != nil {
		return err
	}
	if len(entries) > AddressBookCSVMaxEntries {
		return fmt.Errorf("one CSV export supports at most %d address book entries", AddressBookCSVMaxEntries)
	}
	// UTF-8 BOM enables Microsoft Excel to recognize Chinese text.
	var output addressBookCSVOutput
	if _, err := io.WriteString(&output, "\ufeff"); err != nil {
		return err
	}
	csvWriter := csv.NewWriter(&output)
	if err := csvWriter.Write(addressBookCSVColumns); err != nil {
		return err
	}
	for _, item := range entries {
		var tags []string
		if len(item.Tags) > 0 {
			if err := json.Unmarshal(item.Tags, &tags); err != nil {
				return err
			}
		}
		row := []string{
			item.Id, item.Alias, item.Hostname, item.Username, item.Platform,
			strconv.FormatUint(uint64(item.CollectionId), 10), strings.Join(tags, ";"),
			item.Note, strconv.FormatBool(item.ForceAlwaysRelay),
		}
		for i := range row {
			row[i] = escapeSpreadsheetValue(row[i])
		}
		if err := csvWriter.Write(row); err != nil {
			return err
		}
	}
	csvWriter.Flush()
	if err := csvWriter.Error(); err != nil {
		return err
	}
	_, err := output.buffer.WriteTo(writer)
	return err
}

// ImportAddressBookCSV validates every row before saving. Existing passwords,
// connection hashes and other client settings remain unchanged.
func ImportAddressBookCSV(ownerID uint, reader io.Reader) (AddressBookImportResult, error) {
	var result AddressBookImportResult
	if ownerID == 0 {
		return result, errors.New("account ID is required")
	}
	rows, err := parseAddressBookCSV(reader)
	if err != nil {
		return result, err
	}
	err = DB.Transaction(func(tx *gorm.DB) error {
		// Serialize imports with other address book writes for the same owner.
		if err := lockAddressBookOwner(tx, ownerID, 0); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errors.New("account does not exist")
			}
			return err
		}
		collectionIDs := make([]uint, 0)
		collections := make(map[uint]bool)
		for _, row := range rows {
			if row.CollectionID != 0 && !collections[row.CollectionID] {
				collectionIDs = append(collectionIDs, row.CollectionID)
				collections[row.CollectionID] = true
			}
		}
		const collectionBatchSize = 200
		for start := 0; start < len(collectionIDs); start += collectionBatchSize {
			end := start + collectionBatchSize
			if end > len(collectionIDs) {
				end = len(collectionIDs)
			}
			batch := collectionIDs[start:end]
			var found []uint
			if err := tx.Model(&model.AddressBookCollection{}).
				Where("user_id = ? AND id IN ?", ownerID, batch).
				Pluck("id", &found).Error; err != nil {
				return err
			}
			valid := make(map[uint]bool, len(found))
			for _, id := range found {
				valid[id] = true
			}
			for _, id := range batch {
				if !valid[id] {
					return fmt.Errorf("address book collection %d does not belong to this account", id)
				}
			}
		}
		for _, row := range rows {
			var existing model.AddressBook
			err := tx.Select("row_id,alias,hostname,username,platform,note,tags,force_always_relay").
				Where("user_id = ? AND collection_id = ? AND id = ?",
					ownerID, row.CollectionID, row.ID).First(&existing).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if errors.Is(err, gorm.ErrRecordNotFound) {
				encoded, err := json.Marshal(row.Tags)
				if err != nil {
					return err
				}
				newEntry := model.AddressBook{
					Id: row.ID, UserId: ownerID, CollectionId: row.CollectionID,
					Alias: row.Alias, Hostname: row.Hostname, Username: row.Username,
					Platform: row.Platform, Note: row.Note,
					Tags: custom_types.AutoJson(encoded), ForceAlwaysRelay: row.ForceRelay,
				}
				if err := tx.Create(&newEntry).Error; err != nil {
					return err
				}
				result.Created++
			} else {
				updates, err := row.updateValues()
				if err != nil {
					return err
				}
				current := map[string]interface{}{
					"alias": existing.Alias, "hostname": existing.Hostname, "username": existing.Username,
					"platform": existing.Platform, "note": existing.Note,
					"force_always_relay": existing.ForceAlwaysRelay, "tags": string(existing.Tags),
				}
				for key, value := range updates {
					if current[key] == value {
						delete(updates, key)
					}
				}
				if len(updates) != 0 {
					if err := tx.Model(&existing).Updates(updates).Error; err != nil {
						return err
					}
				}
				result.Updated++
			}
		}
		return nil
	})
	if err != nil {
		return AddressBookImportResult{}, err
	}
	return result, nil
}
