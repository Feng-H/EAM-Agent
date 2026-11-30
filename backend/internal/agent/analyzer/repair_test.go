package analyzer

import (
	"testing"
	"time"

	"github.com/ems/backend/internal/agent/dto"
	agentrepo "github.com/ems/backend/internal/agent/repository"
	"github.com/ems/backend/internal/agent/tool"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/testdb"
	"gorm.io/gorm"
)

func setupRepairAuditTest(t *testing.T) (*RepairAuditAnalyzer, *gorm.DB, testdb.Org) {
	t.Helper()
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	rt := tool.NewRepairTool()
	ret := tool.NewRetrievalTool(agentrepo.NewDBAgentRepository(db))
	return NewRepairAuditAnalyzer(ret, rt), db, org
}

// seedAuditOrder creates a repair order for the audit analyzer fixtures.
func seedAuditOrder(t *testing.T, db *gorm.DB, reporterID, equipmentID uint, fault string, created time.Time) model.RepairOrder {
	t.Helper()
	order := model.RepairOrder{
		EquipmentID:      equipmentID,
		ReporterID:       reporterID,
		Status:           model.RepairClosed,
		FaultDescription: fault,
	}
	order.CreatedAt = created
	if err := db.Create(&order).Error; err != nil {
		t.Fatalf("seed repair order: %v", err)
	}
	return order
}

func TestAnalyze_NoAnomalies(t *testing.T) {
	a, db, org := setupRepairAuditTest(t)
	testdb.SeedEquipment(t, db, org, "EQ-AUDIT-CLEAN")

	user := model.User{BaseModel: model.BaseModel{ID: 1}, Role: model.RoleAdmin}
	req := &dto.RepairAuditRequest{}

	data, err := a.Analyze(req, user)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if data == nil {
		t.Fatal("Expected non-nil data")
	}
}

func TestAnalyze_RepeatFailure(t *testing.T) {
	a, db, org := setupRepairAuditTest(t)
	eq := testdb.SeedEquipment(t, db, org, "EQ-AUDIT-REPEAT")
	reporter := testdb.SeedUser(t, db, org, "reporter", model.RoleOperator)

	now := time.Now()
	seedAuditOrder(t, db, reporter.ID, eq.ID, "电机异响严重", now)
	seedAuditOrder(t, db, reporter.ID, eq.ID, "电机异响频繁", now.Add(-24*time.Hour))

	user := model.User{BaseModel: model.BaseModel{ID: 1}, Role: model.RoleAdmin}
	req := &dto.RepairAuditRequest{}

	data, err := a.Analyze(req, user)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	found := false
	for _, anomaly := range data.Anomalies {
		if anomaly.AnomalyType == "repeat_failure" {
			found = true
		}
	}
	if !found {
		t.Error("Expected repeat_failure anomaly for similar faults within 72h")
	}
}

func TestAnalyze_HighCost(t *testing.T) {
	a, db, org := setupRepairAuditTest(t)
	eq := testdb.SeedEquipment(t, db, org, "EQ-AUDIT-COST")
	reporter := testdb.SeedUser(t, db, org, "reporter", model.RoleOperator)

	order := seedAuditOrder(t, db, reporter.ID, eq.ID, "液压系统故障", time.Now())
	cost := model.RepairCostDetail{OrderID: order.ID, SparePartCost: 4000.0, LaborCost: 2000.0}
	if err := db.Create(&cost).Error; err != nil {
		t.Fatalf("seed cost detail: %v", err)
	}

	user := model.User{BaseModel: model.BaseModel{ID: 1}, Role: model.RoleAdmin}
	req := &dto.RepairAuditRequest{}

	data, err := a.Analyze(req, user)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	found := false
	for _, anomaly := range data.Anomalies {
		if anomaly.AnomalyType == "high_cost" {
			found = true
		}
	}
	if !found {
		t.Error("Expected high_cost anomaly for repair > 5000")
	}
}

func TestIsSimilar_MatchingKeywords(t *testing.T) {
	a := &RepairAuditAnalyzer{}
	if !a.isSimilar("电机异响", "电机异响频繁") {
		t.Error("Expected similar for matching keyword '电机'")
	}
	if !a.isSimilar("轴承温度过高", "轴承温度异常") {
		t.Error("Expected similar for matching keyword '轴承'")
	}
}

func TestIsSimilar_NoMatch(t *testing.T) {
	a := &RepairAuditAnalyzer{}
	if a.isSimilar("设备外观磨损", "液压油需要更换") {
		t.Error("Expected not similar for unrelated descriptions")
	}
}
