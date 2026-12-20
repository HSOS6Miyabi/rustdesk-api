package service

import (
	"errors"
	"testing"

	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

func TestControlRoleAssignmentPreservesQueryError(t *testing.T) {
	cleanup := setupGroupDB(t)
	defer cleanup()
	if err := DB.AutoMigrate(&model.ControlRole{}, &model.ControlRoleAssignment{}); err != nil {
		t.Fatal(err)
	}
	device := &model.Peer{Id: "role-error-fixture"}
	if err := DB.Create(device).Error; err != nil {
		t.Fatal(err)
	}
	role := &model.ControlRole{Name: "Fixture role"}
	if err := SaveControlRole(role); err != nil {
		t.Fatal(err)
	}
	sentinel := errors.New("injected role query failure")
	const callback = "test:control-role-query-error"
	if err := DB.Callback().Query().Before("gorm:query").Register(callback, func(tx *gorm.DB) {
		if tx.Statement.Table == "control_roles" {
			tx.AddError(sentinel)
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := DB.Callback().Query().Remove(callback); err != nil {
			t.Error(err)
		}
	}()
	err := SaveControlRoleAssignment(&model.ControlRoleAssignment{
		TargetType: "device", TargetId: device.Id, RoleId: role.Id,
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("true role query failure not preserved: %v", err)
	}
	var count int64
	if err := DB.Model(&model.ControlRoleAssignment{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("assignment written after role query failure: count=%d err=%v", count, err)
	}
}
