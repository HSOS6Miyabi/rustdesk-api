package service

import (
	"fmt"
	"sort"
	"strings"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

type SharedDeviceSource struct {
	Type string `json:"type"`
	Id uint `json:"id"`
	Name string `json:"name"`
}

type SharedDevice struct {
	model.Peer
	OwnerUsername string `json:"owner_username"`
	OwnerAvatar string `json:"owner_avatar"`
	Sources []SharedDeviceSource `json:"sources"`
}

type SharedDevicePage struct {
	List []SharedDevice `json:"list"`
	Total int64 `json:"total"`
	Page uint `json:"page"`
	PageSize uint `json:"page_size"`
}

// SharedDeviceOwnerQuery selects shared owners in the database. The caller
// may use it as a subquery without transferring membership IDs into Go.
func SharedDeviceOwnerQuery(user *model.User, sourceType string, sourceId uint) (*gorm.DB, error) {
	if user == nil || user.Id == 0 {
		return nil, fmt.Errorf("user is required")
	}
	memberships := DB.Model(&model.GroupMembership{}).Select("group_id").Where("user_id = ?", user.Id)
	groups := func(kind int) *gorm.DB {
		return DB.Model(&model.Group{}).Select("id").
			Where("id > 0 AND (id = ? OR id IN (?)) AND type = ?", user.GroupId, memberships, kind)
	}
	anchorGroups := groups(model.GroupTypeAnchor)
	shareGroups := groups(model.GroupTypeShare).Where("NOT EXISTS (?)", anchorGroups)
	// Apply the source filter after determining anchor-group precedence.
	if sourceId != 0 {
		shareGroups = shareGroups.Where("id = ?", sourceId)
		anchorGroups = groups(model.GroupTypeAnchor).Where("id = ?", sourceId)
	}
	primary := DB.Model(&model.User{}).Select("id AS owner_id").
		Where("id <> ? AND id <> 0 AND group_id IN (?)", user.Id, shareGroups)
	additional := DB.Model(&model.GroupMembership{}).Select("user_id AS owner_id").
		Where("user_id <> ? AND user_id <> 0 AND group_id IN (?)", user.Id, shareGroups)
	anchors := validGroupAnchors(DB).Select("user_id AS owner_id").
		Where("user_id <> ? AND user_id <> 0 AND group_id IN (?)", user.Id, anchorGroups)
	contacts := DB.Model(&model.Contact{}).Select("owner_user_id AS owner_id").
		Where("recipient_user_id = ? AND owner_user_id <> ?", user.Id, user.Id)
	if sourceId != 0 {
		contacts = contacts.Where("owner_user_id = ?", sourceId)
	}
	switch sourceType {
	case "group":
		return DB.Raw("? UNION ALL ? UNION ALL ?", primary, additional, anchors), nil
	case "contact":
		return contacts, nil
	case "", "all":
		return DB.Raw("? UNION ALL ? UNION ALL ? UNION ALL ?", primary, additional, anchors, contacts), nil
	default:
		return nil, fmt.Errorf("unsupported source type")
	}
}

func sharedOwnerSources(user *model.User) (map[uint][]SharedDeviceSource, error) {
	return sharedOwnerSourcesFor(user, nil)
}

// A non-nil candidate list restricts source metadata to the requested owners.
func sharedOwnerSourcesFor(user *model.User, candidates []uint) (map[uint][]SharedDeviceSource, error) {
	owners := make(map[uint][]SharedDeviceSource)
	if candidates != nil && len(candidates) == 0 { return owners, nil }
	restrict := func(query *gorm.DB, column string) *gorm.DB {
		if candidates != nil { return query.Where(column+" IN ?", candidates) }
		return query
	}
	if user == nil || user.Id == 0 { return nil, fmt.Errorf("user is required") }
	groups, hasAnchor, err := AllService.GroupService.directoryGroups(user)
	if err != nil { return nil, err }
	groupNames := make(map[uint]string, len(groups))
	shareIds, anchorIds := make([]uint, 0), make([]uint, 0)
	for _, group := range groups {
		groupNames[group.Id] = group.Name
		switch group.Type {
		case model.GroupTypeShare:
			if !hasAnchor { shareIds = append(shareIds, group.Id) }
		case model.GroupTypeAnchor:
			anchorIds = append(anchorIds, group.Id)
		}
	}
	seenGroup := make(map[uint]map[uint]bool)
	addGroup := func(owner, groupId uint) {
		if owner == 0 || owner == user.Id { return }
		if seenGroup[owner] == nil { seenGroup[owner] = make(map[uint]bool) }
		if seenGroup[owner][groupId] { return }
		seenGroup[owner][groupId] = true
		owners[owner] = append(owners[owner], SharedDeviceSource{
			Type:"group", Id:groupId, Name:groupNames[groupId],
		})
	}
	if len(shareIds) > 0 {
		var primary []struct{ Id uint; GroupId uint }
		if err := restrict(DB.Model(&model.User{}).Select("id,group_id").
			Where("group_id IN ?", shareIds), "id").Scan(&primary).Error; err != nil { return nil, err }
		for _, row := range primary { addGroup(row.Id, row.GroupId) }
		var extra []model.GroupMembership
		if err := restrict(DB.Where("group_id IN ?", shareIds), "user_id").Find(&extra).Error; err != nil { return nil, err }
		for _, row := range extra { addGroup(row.UserId, row.GroupId) }
	}
	if len(anchorIds) > 0 {
		var anchors []model.GroupAnchor
		if err := restrict(validGroupAnchors(DB).Where("group_id IN ?", anchorIds), "user_id").Find(&anchors).Error; err != nil { return nil, err }
		for _, row := range anchors { addGroup(row.UserId, row.GroupId) }
	}
	var contacts []model.Contact
	if err := restrict(DB.Where("recipient_user_id = ?", user.Id), "owner_user_id").Find(&contacts).Error; err != nil {
		return nil, err
	}
	for _, grant := range contacts {
		if grant.OwnerUserId == user.Id { continue }
		owners[grant.OwnerUserId] = append(owners[grant.OwnerUserId], SharedDeviceSource{
			Type: "contact", Id: grant.OwnerUserId, Name: "联系人",
		})
	}
	return owners, nil
}

func (ps *PeerService) SharedDeviceList(user *model.User, page, size uint, filter, sourceType string, sourceId uint, sortArgs ...string) (*SharedDevicePage, error) {
	if user == nil || user.Id == 0 {
		return nil, fmt.Errorf("user is required")
	}
	if page == 0 { page = 1 }
	if size == 0 { size = 20 }
	if size > 100 { size = 100 }
	page, size = NormalizePagination(page, size)
	if sourceType != "" && sourceType != "all" && sourceType != "contact" && sourceType != "group" {
		return nil, fmt.Errorf("unsupported source type")
	}
	result := &SharedDevicePage{List: []SharedDevice{}, Page: page, PageSize: size}
	var sortField, sortDir string
	if len(sortArgs)>=2 { sortField=sortArgs[0];sortDir=strings.ToLower(sortArgs[1]) }
	sortValid:=sortDir=="asc"||sortDir=="desc"
	bySources := sortValid && sortField == "sources"
	filterSources := func(owners map[uint][]SharedDeviceSource) {
		for id, sources := range owners {
			filtered := sources[:0]
			for _, source := range sources {
				if sourceType != "" && sourceType != "all" && source.Type != sourceType { continue }
				if sourceId != 0 && source.Id != sourceId { continue }
				filtered = append(filtered, source)
			}
			if len(filtered) == 0 { delete(owners, id) } else { owners[id] = filtered }
		}
	}
	var owners map[uint][]SharedDeviceSource
	var ids []uint
	query := DB.Model(&model.Peer{})
	if bySources {
		// Source-label ordering requires the labels of all matching owners.
		var err error
		owners, err = sharedOwnerSources(user)
		if err != nil { return nil, err }
		filterSources(owners)
		if len(owners) == 0 { return result, nil }
		ids = make([]uint, 0, len(owners))
		for id := range owners { ids = append(ids, id) }
		sort.Slice(ids, func(i,j int) bool { return ids[i] < ids[j] })
		query = query.Where("peers.user_id IN ?", ids)
	} else {
		ownerQuery, err := SharedDeviceOwnerQuery(user, sourceType, sourceId)
		if err != nil { return nil, err }
		query = query.Where("peers.user_id IN (?)", ownerQuery)
	}
	names := make(map[uint]string)
	avatars := make(map[uint]string)
	loadOwners := func(ownerIDs []uint) error {
		if len(ownerIDs) == 0 { return nil }
		var users []model.User
		if err := DB.Select("id, username, avatar").Where("id IN ?", ownerIDs).Find(&users).Error; err != nil { return err }
		for _, account := range users {
			names[account.Id] = account.Username
			avatars[account.Id] = account.AvatarURL()
		}
		return nil
	}

	query = directoryPeerKeyword(query, filter, "peers.")
	if err := query.Count(&result.Total).Error; err != nil { return nil, err }
	ordered:=query.Order("peers.last_online_time DESC, peers.row_id DESC")
	if sortValid&&sortField=="owner_username" {
		ordered = ordered.Joins("LEFT JOIN users AS owners ON owners.id = peers.user_id").Select("peers.*")
		ApplyComputedSort(ordered,"LOWER(owners.username)",nil,sortDir,"peers.row_id")
	}
	if sortValid&&sortField=="sources" {
		if err := loadOwners(ids); err != nil { return nil, err }
		var sql strings.Builder
		sql.WriteString("CASE peers.user_id")
		params:=make([]interface{},0,len(ids)*2)
		for _,id:=range ids {
			sources:=owners[id]
			sourceLabels:=make([]string,0,len(sources))
			for _,source:=range sources {
				name:=source.Name
				if source.Type=="contact" {name=names[id]}
				sourceLabels=append(sourceLabels,source.Type+":"+name)
			}
			sort.Strings(sourceLabels)
			sql.WriteString(" WHEN ? THEN ?")
			params=append(params,id,strings.ToLower(strings.Join(sourceLabels,"、")))
		}
		sql.WriteString(" ELSE '' END")
		ApplyComputedSort(ordered,sql.String(),params,sortDir,"peers.row_id")
	}
	var peers []model.Peer
	if err := ordered.Scopes(Paginate(page, size), SortScope(sortArgs...)).Find(&peers).Error; err != nil { return nil, err }
	if !bySources {
		pageOwners := make([]uint, 0, len(peers))
		seen := make(map[uint]bool, len(peers))
		for _, peer := range peers {
			if !seen[peer.UserId] {
				seen[peer.UserId] = true
				pageOwners = append(pageOwners, peer.UserId)
			}
		}
		if err := loadOwners(pageOwners); err != nil { return nil, err }
		var err error
		owners, err = sharedOwnerSourcesFor(user, pageOwners)
		if err != nil { return nil, err }
		filterSources(owners)
	}
	for _, peer := range peers {
		sources := owners[peer.UserId]
		if len(sources) == 0 { continue }
		for i := range sources {
			if sources[i].Type == "contact" { sources[i].Name = names[peer.UserId] }
		}
		result.List = append(result.List, SharedDevice{
			Peer: peer,
			OwnerUsername: names[peer.UserId],
			OwnerAvatar: avatars[peer.UserId],
			Sources: sources,
		})
	}
	return result, nil
}

func (ps *PeerService) SharedDeviceSources(user *model.User) ([]SharedDeviceSource, error) {
	if user == nil || user.Id == 0 { return nil, fmt.Errorf("user is required") }
	groups, hasAnchor, err := AllService.GroupService.directoryGroups(user)
	if err != nil { return nil, err }
	var shareIDs, anchorIDs []uint
	for _, group := range groups {
		if group.Type == model.GroupTypeShare && !hasAnchor { shareIDs = append(shareIDs, group.Id) }
		if group.Type == model.GroupTypeAnchor { anchorIDs = append(anchorIDs, group.Id) }
	}
	active := make(map[uint]bool)
	readGroups := func(query *gorm.DB) error {
		var ids []uint
		if err := query.Distinct().Pluck("group_id", &ids).Error; err != nil { return err }
		for _, id := range ids { active[id] = true }
		return nil
	}
	if len(shareIDs) > 0 {
		if err := readGroups(DB.Model(&model.User{}).Where("group_id IN ? AND id <> ? AND id <> 0", shareIDs, user.Id)); err != nil { return nil, err }
		if err := readGroups(DB.Model(&model.GroupMembership{}).Where("group_id IN ? AND user_id <> ? AND user_id <> 0", shareIDs, user.Id)); err != nil { return nil, err }
	}
	if len(anchorIDs) > 0 {
		if err := readGroups(validGroupAnchors(DB).Where("group_id IN ? AND user_id <> ? AND user_id <> 0", anchorIDs, user.Id)); err != nil { return nil, err }
	}
	result := make([]SharedDeviceSource, 0, len(active))
	for _, group := range groups {
		if active[group.Id] { result = append(result, SharedDeviceSource{Type:"group", Id:group.Id, Name:group.Name}) }
	}
	var contacts []struct { Id uint; Name string }
	if err := DB.Table("contacts").
		Select("contacts.owner_user_id AS id, COALESCE(users.username, '') AS name").
		Joins("LEFT JOIN users ON users.id = contacts.owner_user_id").
		Where("contacts.recipient_user_id = ? AND contacts.owner_user_id <> ?", user.Id, user.Id).
		Scan(&contacts).Error; err != nil { return nil, err }
	for _, contact := range contacts {
		result = append(result, SharedDeviceSource{Type:"contact", Id:contact.Id, Name:contact.Name})
	}
	sort.Slice(result,func(i,j int) bool {
		if result[i].Type != result[j].Type { return result[i].Type < result[j].Type }
		return result[i].Name < result[j].Name
	})
	return result,nil
}

// SharedDeviceOwnerIDs returns the account IDs whose device inventories the user may access.
func SharedDeviceOwnerIDs(user *model.User) ([]uint,error) {
 owners,err:=sharedOwnerSources(user)
 if err!=nil{return nil,err}
 ids:=make([]uint,0,len(owners))
 for id:=range owners{ids=append(ids,id)}
 sort.Slice(ids,func(i,j int)bool{return ids[i]<ids[j]})
 return ids,nil
}
