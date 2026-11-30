package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/testdb"
)

func TestEquipmentTypeService_Update(t *testing.T) {
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	svc := NewEquipmentTypeService()

	updated, err := svc.Update(org.EquipmentType.ID, "改名后的类型", "生产设备")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if updated.Name != "改名后的类型" {
		t.Errorf("Expected name 改名后的类型, got %q", updated.Name)
	}

	var stored model.EquipmentType
	if err := db.First(&stored, org.EquipmentType.ID).Error; err != nil {
		t.Fatalf("reload equipment type: %v", err)
	}
	if stored.Name != "改名后的类型" {
		t.Errorf("Expected persisted name 改名后的类型, got %q", stored.Name)
	}
}

func TestEquipmentTypeService_Update_NotFound(t *testing.T) {
	testdb.Setup(t)
	svc := NewEquipmentTypeService()

	if _, err := svc.Update(999999, "x", "y"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Expected ErrNotFound for missing type, got %v", err)
	}
}

func TestEquipmentTypeService_Delete_RefusesTypeWithEquipment(t *testing.T) {
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	testdb.SeedEquipment(t, db, org, "EQ-TYPE-GUARD")
	svc := NewEquipmentTypeService()

	err := svc.Delete(org.EquipmentType.ID)
	if err == nil {
		t.Fatal("Expected refusal to delete a type that still owns equipment")
	}
	if !strings.Contains(err.Error(), "existing equipment") {
		t.Errorf("Expected an 'existing equipment' refusal, got %v", err)
	}

	// The guard must not delete as a side effect.
	var stored model.EquipmentType
	if err := db.First(&stored, org.EquipmentType.ID).Error; err != nil {
		t.Errorf("equipment type must survive a refused delete: %v", err)
	}
}

func TestEquipmentTypeService_Delete_Unused(t *testing.T) {
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	svc := NewEquipmentTypeService()

	if err := svc.Delete(org.EquipmentType.ID); err != nil {
		t.Fatalf("Unexpected error deleting unused type: %v", err)
	}

	var stored model.EquipmentType
	if err := db.First(&stored, org.EquipmentType.ID).Error; err == nil {
		t.Error("Expected the unused type to be gone")
	}
}
