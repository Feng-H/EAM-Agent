package tool

import (
	"math"
	"testing"
	"time"

	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/repository"
	"github.com/ems/backend/internal/testdb"
	"gorm.io/gorm"
)

// setupRepairToolTest wires the tool to a real PostgreSQL fixture and seeds the
// organization chain every equipment row needs (foreign keys are enforced here,
// unlike the memory store the tests used to seed).
func setupRepairToolTest(t *testing.T) (*RepairTool, *gorm.DB, testdb.Org, model.User) {
	t.Helper()
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	admin := testdb.SeedUser(t, db, org, "reporter", model.RoleAdmin)
	return NewRepairTool(), db, org, admin
}

// seedOrder creates a repair order with the reporter foreign key satisfied and
// returns it with a database-assigned ID.
func seedOrder(t *testing.T, db *gorm.DB, reporterID, equipmentID uint, status model.RepairStatus) model.RepairOrder {
	t.Helper()
	order := model.RepairOrder{
		EquipmentID:      equipmentID,
		ReporterID:       reporterID,
		Status:           status,
		FaultDescription: "test fault",
	}
	if err := db.Create(&order).Error; err != nil {
		t.Fatalf("seed order: %v", err)
	}
	return order
}

func adminUser() model.User {
	return model.User{BaseModel: model.BaseModel{ID: 1}, Role: model.RoleAdmin}
}

func TestGetCostByEquipmentID_Aggregation(t *testing.T) {
	rt, db, org, admin := setupRepairToolTest(t)
	eq := testdb.SeedEquipment(t, db, org, "EQ-COST")

	o1 := seedOrder(t, db, admin.ID, eq.ID, model.RepairClosed)
	o2 := seedOrder(t, db, admin.ID, eq.ID, model.RepairClosed)

	costs := []*model.RepairCostDetail{
		{OrderID: o1.ID, SparePartCost: 1000.0, LaborCost: 500.0, OtherCost: 100.0, DowntimeLoss: 200.0},
		{OrderID: o2.ID, SparePartCost: 2000.0, LaborCost: 300.0, OtherCost: 50.0, DowntimeLoss: 100.0},
	}
	for _, c := range costs {
		if err := db.Create(c).Error; err != nil {
			t.Fatalf("seed cost detail: %v", err)
		}
	}

	result, err := rt.GetCostByEquipmentID(eq.ID, adminUser())
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	expectedTotal := 3000.0 + 800.0 + 150.0 + 300.0 // 4250
	if result["total_cost"] != expectedTotal {
		t.Errorf("Expected total_cost %f, got %v", expectedTotal, result["total_cost"])
	}
	if result["spare_part_cost"] != 3000.0 {
		t.Errorf("Expected spare_part_cost 3000, got %v", result["spare_part_cost"])
	}
}

func TestGetCostByEquipmentID_Empty(t *testing.T) {
	rt, db, org, _ := setupRepairToolTest(t)
	eq := testdb.SeedEquipment(t, db, org, "EQ-EMPTY")

	result, err := rt.GetCostByEquipmentID(eq.ID, adminUser())
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if result["total_cost"] != 0.0 {
		t.Errorf("Expected zero total_cost for no repairs, got %v", result["total_cost"])
	}
}

func TestGetFailureStats_MTTR(t *testing.T) {
	rt, db, org, admin := setupRepairToolTest(t)
	eq := testdb.SeedEquipment(t, db, org, "EQ-MTTR")

	now := time.Now()
	start := now.Add(-4 * time.Hour)
	order := seedOrder(t, db, admin.ID, eq.ID, model.RepairClosed)
	order.StartedAt = &start
	order.CompletedAt = &now
	if err := db.Save(&order).Error; err != nil {
		t.Fatalf("update order timestamps: %v", err)
	}

	result, err := rt.GetFailureStats(eq.ID, adminUser())
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if result["repair_count"] != int64(1) {
		t.Errorf("Expected repair_count 1, got %v (%T)", result["repair_count"], result["repair_count"])
	}
	if downtime, ok := result["total_downtime"].(float64); !ok {
		t.Errorf("Expected float64 total_downtime, got %T", result["total_downtime"])
	} else if math.Abs(downtime-4.0) > 0.01 {
		t.Errorf("Expected total_downtime 4.0h for one 4h repair, got %v", downtime)
	}
	if mttr, ok := result["mttr"].(float64); !ok {
		t.Errorf("Expected float64 mttr, got %T", result["mttr"])
	} else if math.Abs(mttr-4.0) > 0.01 {
		t.Errorf("Expected MTTR 4.0h for one 4h repair, got %v", mttr)
	}
}

func TestGetFailureStats_IgnoresOpenOrders(t *testing.T) {
	rt, db, org, admin := setupRepairToolTest(t)
	eq := testdb.SeedEquipment(t, db, org, "EQ-OPEN")

	seedOrder(t, db, admin.ID, eq.ID, model.RepairPending)

	result, err := rt.GetFailureStats(eq.ID, adminUser())
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if result["repair_count"] != int64(0) {
		t.Errorf("Expected 0 repair count for pending orders (not audited/closed), got %v", result["repair_count"])
	}
}

func TestGetFailureStats_PermissionDenied(t *testing.T) {
	rt, db, org, _ := setupRepairToolTest(t)
	eq := testdb.SeedEquipment(t, db, org, "EQ-DENY")

	otherOrg := testdb.SeedOrgNamed(t, db, "OTHER")
	user := model.User{
		BaseModel: model.BaseModel{ID: 2},
		Role:      model.RoleEngineer,
		FactoryID: &otherOrg.Factory.ID,
	}

	if _, err := rt.GetFailureStats(eq.ID, user); err == nil {
		t.Error("Expected permission denied for different factory")
	}
}

func TestGetOrdersByFilter_ZeroAndMultiFactoryScope(t *testing.T) {
	rt, db, org1, admin := setupRepairToolTest(t)
	org2 := testdb.SeedOrgNamed(t, db, "RF2")
	org3 := testdb.SeedOrgNamed(t, db, "RF3")

	eq1 := testdb.SeedEquipment(t, db, org1, "EQ-RO1")
	eq2 := testdb.SeedEquipment(t, db, org2, "EQ-RO2")
	eq3 := testdb.SeedEquipment(t, db, org3, "EQ-RO3")

	seedOrder(t, db, admin.ID, eq1.ID, model.RepairPending)
	seedOrder(t, db, admin.ID, eq2.ID, model.RepairPending)
	seedOrder(t, db, admin.ID, eq3.ID, model.RepairPending)

	// User with 0 factories must see 0 orders, not all orders.
	noFacUser := model.User{BaseModel: model.BaseModel{ID: 9991}, Role: model.RoleEngineer}
	orders, _, err := rt.GetOrdersByFilter(repository.RepairOrderFilter{Page: 1, PageSize: 50}, noFacUser)
	if err != nil {
		t.Fatalf("GetOrdersByFilter 0-factory: %v", err)
	}
	if len(orders) != 0 {
		t.Fatalf("expected 0 orders for user with no factories, got %d", len(orders))
	}

	// User with 2 factories must see only those 2 factories, excluding org3.
	multiUser := testdb.SeedUser(t, db, org1, "eng_multi_ro", model.RoleEngineer)
	if err := db.Create(&model.UserFactory{UserID: multiUser.ID, FactoryID: org1.Factory.ID}).Error; err != nil {
		t.Fatalf("grant f1: %v", err)
	}
	if err := db.Create(&model.UserFactory{UserID: multiUser.ID, FactoryID: org2.Factory.ID}).Error; err != nil {
		t.Fatalf("grant f2: %v", err)
	}
	orders, _, err = rt.GetOrdersByFilter(repository.RepairOrderFilter{Page: 1, PageSize: 50}, multiUser)
	if err != nil {
		t.Fatalf("GetOrdersByFilter multi-factory: %v", err)
	}
	if len(orders) != 2 {
		t.Fatalf("expected 2 orders for 2-factory user, got %d", len(orders))
	}
	for _, o := range orders {
		if o.EquipmentID == eq3.ID {
			t.Fatalf("multi-factory user leaked order from factory 3")
		}
	}
}
