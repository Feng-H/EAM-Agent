package service

import (
	"testing"

	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/testdb"
)

func TestAgentService_HandleGetEquipmentFinancials(t *testing.T) {
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	eq := testdb.SeedEquipment(t, db, org, "EQ-FIN")
	if err := db.Model(&eq).Updates(map[string]interface{}{
		"purchase_price":     50000.0,
		"scrap_value":        5000.0,
		"hourly_loss":        100.0,
		"service_life_years": 10,
	}).Error; err != nil {
		t.Fatalf("update equipment financials: %v", err)
	}

	user := model.User{
		BaseModel: model.BaseModel{ID: 1},
		Role:      model.RoleAdmin,
	}

	svc := NewAgentService()
	args := map[string]interface{}{"equipment_id": float64(eq.ID)}

	result, err := svc.handleGetEquipmentFinancials(user, args)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	financials, ok := result.(map[string]interface{})
	if !ok {
		t.Fatal("Expected map[string]interface{} result")
	}

	if financials["purchase_price"] != 50000.0 {
		t.Errorf("Expected purchase_price 50000.0, got %v", financials["purchase_price"])
	}
	if financials["scrap_value"] != 5000.0 {
		t.Errorf("Expected scrap_value 5000.0, got %v", financials["scrap_value"])
	}
	if financials["hourly_loss"] != 100.0 {
		t.Errorf("Expected hourly_loss 100.0, got %v", financials["hourly_loss"])
	}
}

func TestAgentService_HandleGetRepairCosts(t *testing.T) {
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	eq := testdb.SeedEquipment(t, db, org, "EQ-COSTS")
	reporter := testdb.SeedUser(t, db, org, "reporter", model.RoleOperator)

	order := model.RepairOrder{
		EquipmentID:      eq.ID,
		ReporterID:       reporter.ID,
		Status:           model.RepairClosed,
		FaultDescription: "test fault",
	}
	if err := db.Create(&order).Error; err != nil {
		t.Fatalf("seed repair order: %v", err)
	}

	cost := model.RepairCostDetail{
		OrderID:       order.ID,
		SparePartCost: 1000.0,
		LaborCost:     500.0,
		OtherCost:     100.0,
		DowntimeLoss:  200.0,
	}
	if err := db.Create(&cost).Error; err != nil {
		t.Fatalf("seed cost detail: %v", err)
	}

	user := model.User{
		BaseModel: model.BaseModel{ID: 1},
		Role:      model.RoleAdmin,
	}

	svc := NewAgentService()
	args := map[string]interface{}{"equipment_id": float64(eq.ID)}

	result, err := svc.handleGetRepairCosts(user, args)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	costs, ok := result.(map[string]interface{})
	if !ok {
		t.Fatal("Expected map[string]interface{} result")
	}

	if costs["total_cost"] != 1800.0 {
		t.Errorf("Expected total_cost 1800.0, got %v", costs["total_cost"])
	}
	if costs["downtime_loss"] != 200.0 {
		t.Errorf("Expected downtime_loss 200.0, got %v", costs["downtime_loss"])
	}
}
