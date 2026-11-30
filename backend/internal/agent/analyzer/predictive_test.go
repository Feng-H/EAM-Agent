package analyzer

import (
	"testing"
	"time"

	agentrepo "github.com/ems/backend/internal/agent/repository"
	"github.com/ems/backend/internal/agent/tool"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/testdb"
	"gorm.io/gorm"
)

func setupPredictiveTest(t *testing.T) (*PredictiveAnalyzer, *gorm.DB, testdb.Org) {
	t.Helper()
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)

	rt := tool.NewRepairTool()
	mt := tool.NewMaintenanceTool()
	ret := tool.NewRetrievalTool(agentrepo.NewDBAgentRepository(db))
	return NewPredictiveAnalyzer(rt, mt, ret), db, org
}

func adminUser() model.User {
	return model.User{BaseModel: model.BaseModel{ID: 1}, Role: model.RoleAdmin}
}

// seedRepairOrder creates a repair order with all required foreign keys set.
func seedRepairOrder(t *testing.T, db *gorm.DB, reporterID, equipmentID uint, status model.RepairStatus) model.RepairOrder {
	t.Helper()
	order := model.RepairOrder{
		EquipmentID:      equipmentID,
		ReporterID:       reporterID,
		Status:           status,
		FaultDescription: "test fault",
	}
	if err := db.Create(&order).Error; err != nil {
		t.Fatalf("seed repair order: %v", err)
	}
	return order
}

func TestPredictRUL_NoRepairs(t *testing.T) {
	a, db, org := setupPredictiveTest(t)
	eq := testdb.SeedEquipment(t, db, org, "EQ-RUL1")

	pred, err := a.PredictRUL(eq.ID, adminUser())
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if pred.HealthScore < 0 || pred.HealthScore > 100 {
		t.Errorf("Health score out of range: %f", pred.HealthScore)
	}
	if pred.EstimatedRULDays < 0 {
		t.Errorf("Negative RUL days: %d", pred.EstimatedRULDays)
	}
	if pred.Recommendation == "" {
		t.Error("Expected non-empty recommendation")
	}
}

func TestPredictRUL_HighRepairCount(t *testing.T) {
	a, db, org := setupPredictiveTest(t)
	eq := testdb.SeedEquipment(t, db, org, "EQ-RUL2")
	reporter := testdb.SeedUser(t, db, org, "reporter", model.RoleOperator)

	for i := 0; i < 5; i++ {
		seedRepairOrder(t, db, reporter.ID, eq.ID, model.RepairClosed)
	}

	pred, err := a.PredictRUL(eq.ID, adminUser())
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if len(pred.RiskFactors) == 0 {
		t.Error("Expected risk factors for high repair count (>3)")
	}
}

func TestDetectSymptoms_MicroStop(t *testing.T) {
	a, db, org := setupPredictiveTest(t)
	eq := testdb.SeedEquipment(t, db, org, "EQ-MICRO")
	reporter := testdb.SeedUser(t, db, org, "reporter", model.RoleOperator)

	now := time.Now()
	for i := 0; i < 3; i++ {
		start := now.Add(time.Duration(-i*10) * time.Minute)
		end := start.Add(15 * time.Minute)
		order := model.RepairOrder{
			EquipmentID:      eq.ID,
			ReporterID:       reporter.ID,
			Status:           model.RepairClosed,
			FaultDescription: "微停",
			StartedAt:        &start,
			CompletedAt:      &end,
		}
		if err := db.Create(&order).Error; err != nil {
			t.Fatalf("seed repair order: %v", err)
		}
	}

	findings, err := a.DetectSymptoms(eq.ID, adminUser())
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	found := false
	for _, f := range findings {
		if f.Type == "micro_stop" {
			found = true
		}
	}
	if !found {
		t.Error("Expected micro_stop symptom for 3+ short repairs")
	}
}

func TestDetectSymptoms_NoSymptoms(t *testing.T) {
	a, db, org := setupPredictiveTest(t)
	eq := testdb.SeedEquipment(t, db, org, "EQ-CLEAN")

	findings, err := a.DetectSymptoms(eq.ID, adminUser())
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	for _, f := range findings {
		if f.Type != "pm_ineffective" {
			t.Errorf("Expected no real findings for clean equipment, got: %s", f.Title)
		}
	}
}

func TestCalculateTCO(t *testing.T) {
	a, db, org := setupPredictiveTest(t)
	eq := testdb.SeedEquipment(t, db, org, "EQ-TCO")
	purchaseDate := time.Now().AddDate(-2, 0, 0)
	if err := db.Model(&eq).Updates(map[string]interface{}{
		"purchase_price":     100000.0,
		"scrap_value":        10000.0,
		"hourly_loss":        500.0,
		"service_life_years": 10,
		"purchase_date":      purchaseDate,
	}).Error; err != nil {
		t.Fatalf("update equipment financials: %v", err)
	}
	reporter := testdb.SeedUser(t, db, org, "reporter", model.RoleOperator)

	order := seedRepairOrder(t, db, reporter.ID, eq.ID, model.RepairClosed)
	start := time.Now().Add(-5 * time.Hour)
	end := time.Now()
	if err := db.Model(&order).Updates(map[string]interface{}{
		"started_at":   start,
		"completed_at": end,
	}).Error; err != nil {
		t.Fatalf("update order timestamps: %v", err)
	}

	cost := model.RepairCostDetail{
		OrderID:       order.ID,
		SparePartCost: 5000.0,
		LaborCost:     2000.0,
		OtherCost:     500.0,
		DowntimeLoss:  2500.0,
	}
	if err := db.Create(&cost).Error; err != nil {
		t.Fatalf("seed cost detail: %v", err)
	}

	tco, err := a.CalculateTCO(eq.ID, adminUser())
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if tco.AccumulatedRepair == 0 {
		t.Error("Expected non-zero accumulated repair cost")
	}
	if tco.DepreciatedValue <= 0 {
		t.Errorf("Expected positive depreciated value, got %f", tco.DepreciatedValue)
	}
	if tco.TCO <= 0 {
		t.Errorf("Expected positive TCO, got %f", tco.TCO)
	}
}

func TestEvaluateRetirement_LowRatio(t *testing.T) {
	a, db, org := setupPredictiveTest(t)
	eq := testdb.SeedEquipment(t, db, org, "EQ-RET-LOW")
	purchaseDate := time.Now().AddDate(-1, 0, 0)
	if err := db.Model(&eq).Updates(map[string]interface{}{
		"purchase_price":     100000.0,
		"scrap_value":        10000.0,
		"hourly_loss":        100.0,
		"service_life_years": 10,
		"purchase_date":      purchaseDate,
	}).Error; err != nil {
		t.Fatalf("update equipment financials: %v", err)
	}
	reporter := testdb.SeedUser(t, db, org, "reporter", model.RoleOperator)

	order := seedRepairOrder(t, db, reporter.ID, eq.ID, model.RepairClosed)
	cost := model.RepairCostDetail{OrderID: order.ID, SparePartCost: 1000.0, LaborCost: 500.0}
	if err := db.Create(&cost).Error; err != nil {
		t.Fatalf("seed cost detail: %v", err)
	}

	result, err := a.EvaluateRetirement(eq.ID, adminUser())
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if result["decision"] != "continue" {
		t.Errorf("Expected 'continue' for low maintenance ratio, got %v", result["decision"])
	}
}

func TestEvaluateRetirement_HighRatio(t *testing.T) {
	a, db, org := setupPredictiveTest(t)
	eq := testdb.SeedEquipment(t, db, org, "EQ-RET-HIGH")
	purchaseDate := time.Now().AddDate(-5, 0, 0)
	if err := db.Model(&eq).Updates(map[string]interface{}{
		"purchase_price":     10000.0,
		"scrap_value":        1000.0,
		"hourly_loss":        50.0,
		"service_life_years": 10,
		"purchase_date":      purchaseDate,
	}).Error; err != nil {
		t.Fatalf("update equipment financials: %v", err)
	}
	reporter := testdb.SeedUser(t, db, org, "reporter", model.RoleOperator)

	order := seedRepairOrder(t, db, reporter.ID, eq.ID, model.RepairClosed)
	cost := model.RepairCostDetail{OrderID: order.ID, SparePartCost: 5000.0, LaborCost: 2000.0}
	if err := db.Create(&cost).Error; err != nil {
		t.Fatalf("seed cost detail: %v", err)
	}

	result, err := a.EvaluateRetirement(eq.ID, adminUser())
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	decision, _ := result["decision"].(string)
	if decision != "retire" && decision != "evaluate" {
		t.Errorf("Expected 'retire' or 'evaluate' for high maintenance ratio, got %v", result["decision"])
	}
}
