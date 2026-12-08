package admin

import "github.com/lejianwen/rustdesk-api/v2/model"

type PeerForm struct {
	RowId    uint   `json:"row_id" `
	Id       string `json:"id"`
	Cpu      string `json:"cpu"`
	Hostname string `json:"hostname"`
	Memory   string `json:"memory"`
	Os       string `json:"os"`
	Username string `json:"username"`
	Uuid     string `json:"uuid"`
	Version  string `json:"version"`
	GroupId  uint   `json:"group_id"`
	Alias    string `json:"alias"`
	Note     string `json:"note"`
}

type PeerUpdateForm struct {
	RowId    uint    `json:"row_id"`
	Id       *string `json:"id"`
	Cpu      *string `json:"cpu"`
	Hostname *string `json:"hostname"`
	Memory   *string `json:"memory"`
	Os       *string `json:"os"`
	Username *string `json:"username"`
	Uuid     *string `json:"uuid"`
	Version  *string `json:"version"`
	GroupId  *uint   `json:"group_id"`
	Alias    *string `json:"alias"`
	Note     *string `json:"note"`
}

func (f *PeerUpdateForm) ToUpdate() (*model.Peer, []string) {
	peer := &model.Peer{RowId: f.RowId}
	fields := make([]string, 0, 11)
	for _, entry := range []struct {
		column string
		value *string
		destination *string
	}{
		{"id", f.Id, &peer.Id}, {"uuid", f.Uuid, &peer.Uuid},
		{"cpu", f.Cpu, &peer.Cpu}, {"hostname", f.Hostname, &peer.Hostname},
		{"memory", f.Memory, &peer.Memory}, {"os", f.Os, &peer.Os},
		{"username", f.Username, &peer.Username}, {"version", f.Version, &peer.Version},
		{"alias", f.Alias, &peer.Alias}, {"note", f.Note, &peer.Note},
	} {
		if entry.value == nil { continue }
		if (entry.column == "id" || entry.column == "uuid") && *entry.value == "" { continue }
		*entry.destination = *entry.value
		fields = append(fields, entry.column)
	}
	if f.GroupId != nil {
		peer.GroupId = *f.GroupId
		fields = append(fields, "group_id")
	}
	return peer, fields
}

type PeerBatchDeleteForm struct {
	RowIds []uint `json:"row_ids" validate:"required"`
}

// ToPeer
func (f *PeerForm) ToPeer() *model.Peer {
	return &model.Peer{
		RowId:    f.RowId,
		Id:       f.Id,
		Cpu:      f.Cpu,
		Hostname: f.Hostname,
		Memory:   f.Memory,
		Os:       f.Os,
		Username: f.Username,
		Uuid:     f.Uuid,
		Version:  f.Version,
		GroupId:  f.GroupId,
		Alias:    f.Alias,
		Note:     f.Note,
	}
}

type PeerQuery struct {
	PageQuery
	TimeAgo  int    `json:"time_ago" form:"time_ago"`
	Id       string `json:"id" form:"id"`
	Hostname string `json:"hostname" form:"hostname"`
	Uuids    string `json:"uuids" form:"uuids"`
	Ip       string `json:"ip" form:"ip"`
	Username string `json:"username" form:"username"`
	Alias    string `json:"alias" form:"alias"`
	Keyword  string `json:"keyword" form:"keyword"`
}

type SimpleDataQuery struct {
	Ids []string `json:"ids" form:"ids"`
}
