package admin

import (
	"github.com/lejianwen/rustdesk-api/v2/model"
)

type UserForm struct {
	Id       uint   `json:"id"`
	Username string `json:"username" validate:"required,gte=2,lte=32"`
	Password string `json:"password,omitempty" validate:"omitempty,gte=8,lte=72"`
	Email    string `json:"email"` //validate:"required,email" email不强制
	//Password string           `json:"password" validate:"required,gte=4,lte=20"`
	Nickname string           `json:"nickname"`
	Avatar   string           `json:"avatar"`
	GroupId  uint             `json:"group_id" validate:"required"`
	IsAdmin  *bool            `json:"is_admin" `
	Status   model.StatusCode `json:"status" validate:"required,gte=0"`
	Remark   string           `json:"remark"`
}

func (uf *UserForm) FromUser(user *model.User) *UserForm {
	uf.Id = user.Id
	uf.Username = user.Username
	uf.Nickname = user.Nickname
	uf.Email = user.Email
	uf.Avatar = user.AvatarURL()
	uf.GroupId = user.GroupId
	uf.IsAdmin = user.IsAdmin
	uf.Status = user.Status
	uf.Remark = user.Remark
	return uf
}
func (uf *UserForm) ToUser() *model.User {
	user := &model.User{}
	user.Id = uf.Id
	user.Username = uf.Username
	user.Nickname = uf.Nickname
	user.Email = uf.Email
	user.GroupId = uf.GroupId
	user.IsAdmin = uf.IsAdmin
	user.Status = uf.Status
	user.Remark = uf.Remark
	return user
}

type UserUpdateForm struct {
	Id       uint             `json:"id"`
	Username string           `json:"username" validate:"required,gte=2,lte=32"`
	Nickname *string          `json:"nickname"`
	Email    *string          `json:"email"`
	GroupId  uint             `json:"group_id" validate:"required"`
	IsAdmin  *bool            `json:"is_admin"`
	Status   model.StatusCode `json:"status" validate:"required,oneof=1 2"`
	Remark   *string          `json:"remark"`
}

func (f *UserUpdateForm) ToUpdate() (*model.User, []string) {
	user := &model.User{IdModel: model.IdModel{Id: f.Id}, Username: f.Username,
		GroupId: f.GroupId, IsAdmin: f.IsAdmin, Status: f.Status}
	fields := []string{"username", "group_id", "status"}
	if f.IsAdmin != nil { fields = append(fields, "is_admin") }
	for _, entry := range []struct {
		column string
		value *string
		destination *string
	}{
		{"nickname", f.Nickname, &user.Nickname},
		{"email", f.Email, &user.Email},
		{"remark", f.Remark, &user.Remark},
	} {
		if entry.value != nil {
			*entry.destination = *entry.value
			fields = append(fields, entry.column)
		}
	}
	return user, fields
}

type PageQuery struct {
	Page     uint `form:"page"`
	PageSize uint `form:"page_size" binding:"omitempty,max=1000"`
	SortBy string `form:"sort_by"`
	SortDir string `form:"sort_dir"`
}

type UserQuery struct {
	PageQuery
	Username string `form:"username"`
	Keyword string `form:"keyword"`
}
type UserPasswordForm struct {
	Id       uint   `json:"id" validate:"required"`
	Password string `json:"password" validate:"required,gte=8,lte=72"`
}

type ChangeCurPasswordForm struct {
	OldPassword string `json:"old_password" validate:"omitempty,gte=4,lte=72"`
	NewPassword string `json:"new_password" validate:"required,gte=8,lte=72"`
}
type GroupUsersQuery struct {
	IsMy   int  `json:"is_my"`
	UserId uint `json:"user_id"`
}

type RegisterForm struct {
	Username        string `json:"username" validate:"required,gte=2,lte=32"`
	Email           string `json:"email"` // validate:"required,email"
	Nickname        string `json:"nickname"`
	Password        string `json:"password" validate:"required,gte=4,lte=32"`
	ConfirmPassword string `json:"confirm_password" validate:"required,gte=4,lte=32"`
}

type UserTokenBatchDeleteForm struct {
	Ids []uint `json:"ids" validate:"required"`
}
