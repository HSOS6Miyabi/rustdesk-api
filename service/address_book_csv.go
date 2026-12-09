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
	if err := DB.Where("user_id = ?", ownerID).
		Order("collection_id ASC, id ASC, row_id ASC").
		Limit(AddressBookCSVMaxEntries + 1).Find(&entries).Error; err != nil {
		return err
	}
	if len(entries) > AddressBookCSVMaxEntries {
		return fmt.Errorf("one CSV export supports at most %d address book entries", AddressBookCSVMaxEntries)
	}
	// UTF-8 BOM enables Microsoft Excel to recognize Chinese text.
	if _, err := io.WriteString(writer, "\ufeff"); err != nil {
		return err
	}
	csvWriter := csv.NewWriter(writer)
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
	return csvWriter.Error()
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
		var ownerCount int64
		if err := tx.Model(&model.User{}).Where("id = ?", ownerID).Count(&ownerCount).Error; err != nil {
			return err
		}
		if ownerCount != 1 {
			return errors.New("account does not exist")
		}
		collections := make(map[uint]bool)
		for _, row := range rows {
			if row.CollectionID == 0 || collections[row.CollectionID] {
				continue
			}
			var count int64
			if err := tx.Model(&model.AddressBookCollection{}).
				Where("id = ? AND user_id = ?", row.CollectionID, ownerID).
				Count(&count).Error; err != nil {
				return err
			}
			if count != 1 {
				return fmt.Errorf("address book collection %d does not belong to this account", row.CollectionID)
			}
			collections[row.CollectionID] = true
		}
		for _, row := range rows {
			var existing model.AddressBook
			err := tx.Where("user_id = ? AND collection_id = ? AND id = ?",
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
