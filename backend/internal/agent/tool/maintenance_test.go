package tool

import (
	"testing"

	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/repository"
	"github.com/ems/backend/internal/testdb"
	"gorm.io/gorm"
)

func setupMaintenanceToolTest(t *testing.T) (*MaintenanceTool, *gorm.DB, testdb.Org) {
	t.Helper()
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	return NewMaintenanceTool(), db, org
}

// seedPlan creates a maintenance plan for the org's equipment type.
func seedPlan(t *testing.T, db *gorm.DB, org testdb.Org, name string) model.MaintenancePlan {
	t.Helper()
	plan := model.MaintenancePlan{
		Name:            name,
		EquipmentTypeID: org.EquipmentType.ID,
		CycleDays:       30,
	}
	if err := db.Create(&plan).Error; err != nil {
		t.Fatalf("seed maintenance plan: %v", err)
	}
	return plan
}

// seedTask creates a maintenance task with every required foreign key set.
func seedTask(t *testing.T, db *gorm.DB, equipmentID, planID, assigneeID uint, status string) model.MaintenanceTask {
	t.Helper()
	task := model.MaintenanceTask{
		EquipmentID:   equipmentID,
		PlanID:        planID,
		AssignedTo:    assigneeID,
		ScheduledDate: "2026-11-30",
		Status:        status,
	}
	if err := db.Create(&task).Error; err != nil {
		t.Fatalf("seed maintenance task: %v", err)
	}
	return task
}

func TestGetMaintenanceCompliance_AllCompleted(t *testing.T) {
	mt, db, org := setupMaintenanceToolTest(t)
	eq := testdb.SeedEquipment(t, db, org, "EQ-MC1")
	worker := testdb.SeedUser(t, db, org, "worker", model.RoleMaintenance)
	plan := seedPlan(t, db, org, "Plan")

	for i := 0; i < 3; i++ {
		seedTask(t, db, eq.ID, plan.ID, worker.ID, model.MaintenanceCompleted)
	}

	user := model.User{BaseModel: model.BaseModel{ID: 1}, Role: model.RoleAdmin}
	result, err := mt.GetMaintenanceCompliance(eq.ID, user)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if result["total_tasks"] != int64(3) {
		t.Errorf("Expected total_tasks 3, got %v (%T)", result["total_tasks"], result["total_tasks"])
	}
	if result["completed_tasks"] != int64(3) {
		t.Errorf("Expected completed_tasks 3, got %v (%T)", result["completed_tasks"], result["completed_tasks"])
	}
	if result["compliance_rate"] != 1.0 {
		t.Errorf("Expected compliance_rate 1.0, got %v", result["compliance_rate"])
	}
}

func TestGetMaintenanceCompliance_Partial(t *testing.T) {
	mt, db, org := setupMaintenanceToolTest(t)
	eq := testdb.SeedEquipment(t, db, org, "EQ-MC2")
	worker := testdb.SeedUser(t, db, org, "worker", model.RoleMaintenance)
	plan := seedPlan(t, db, org, "Plan")

	seedTask(t, db, eq.ID, plan.ID, worker.ID, model.MaintenanceCompleted)
	seedTask(t, db, eq.ID, plan.ID, worker.ID, model.MaintenancePending)

	user := model.User{BaseModel: model.BaseModel{ID: 1}, Role: model.RoleAdmin}
	result, err := mt.GetMaintenanceCompliance(eq.ID, user)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if result["total_tasks"] != int64(2) {
		t.Errorf("Expected total_tasks 2, got %v", result["total_tasks"])
	}
	if result["completed_tasks"] != int64(1) {
		t.Errorf("Expected completed_tasks 1, got %v", result["completed_tasks"])
	}
}

func TestGetMaintenanceCompliance_NoTasks(t *testing.T) {
	mt, db, org := setupMaintenanceToolTest(t)
	eq := testdb.SeedEquipment(t, db, org, "EQ-MC3")

	user := model.User{BaseModel: model.BaseModel{ID: 1}, Role: model.RoleAdmin}
	result, err := mt.GetMaintenanceCompliance(eq.ID, user)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if result["total_tasks"] != int64(0) {
		t.Errorf("Expected 0 tasks, got %v", result["total_tasks"])
	}
	if result["compliance_rate"] != 0.0 {
		t.Errorf("Expected 0 compliance rate for no tasks, got %v", result["compliance_rate"])
	}
}

func TestGetTasksByFilter_FactoryIsolation(t *testing.T) {
	mt, db, org1 := setupMaintenanceToolTest(t)
	org2 := testdb.SeedOrgNamed(t, db, "T2")

	eq1 := testdb.SeedEquipment(t, db, org1, "EQ-F1")
	eq2 := testdb.SeedEquipment(t, db, org2, "EQ-F2")

	worker1 := testdb.SeedUser(t, db, org1, "worker1", model.RoleMaintenance)
	worker2 := testdb.SeedUser(t, db, org2, "worker2", model.RoleMaintenance)

	plan1 := seedPlan(t, db, org1, "Plan1")
	plan2 := seedPlan(t, db, org2, "Plan2")

	seedTask(t, db, eq1.ID, plan1.ID, worker1.ID, model.MaintenancePending)
	seedTask(t, db, eq2.ID, plan2.ID, worker2.ID, model.MaintenancePending)

	user := model.User{
		BaseModel: model.BaseModel{ID: worker1.ID},
		Role:      model.RoleEngineer,
		FactoryID: &org1.Factory.ID,
	}

	tasks, _, err := mt.GetTasksByFilter(
		repository.MaintenanceTaskFilter{Page: 1, PageSize: 100},
		user,
	)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("Expected exactly 1 task for factory1, got %d", len(tasks))
	}
	if tasks[0].EquipmentID != eq1.ID {
		t.Errorf("Expected task for equipment %d (factory1), got %d", eq1.ID, tasks[0].EquipmentID)
	}
}

func TestGetPlanByEquipmentType_Found(t *testing.T) {
	mt, db, org := setupMaintenanceToolTest(t)
	plan := seedPlan(t, db, org, "二级保养计划")

	found, err := mt.GetPlanByEquipmentType(org.EquipmentType.ID)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if found == nil {
		t.Fatal("Expected plan to be found")
	}
	if found.ID != plan.ID {
		t.Errorf("Expected plan %d, got %d", plan.ID, found.ID)
	}
}

func TestGetPlanByEquipmentType_NotFound(t *testing.T) {
	mt, _, _ := setupMaintenanceToolTest(t)

	plan, err := mt.GetPlanByEquipmentType(9999)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if plan != nil {
		t.Error("Expected nil plan for non-existent type")
	}
}
