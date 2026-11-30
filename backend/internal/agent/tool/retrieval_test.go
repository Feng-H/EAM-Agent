package tool

import (
	"testing"

	agentrepo "github.com/ems/backend/internal/agent/repository"
	"github.com/ems/backend/internal/agent/dto"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/testdb"
	"gorm.io/gorm"
)

func setupRetrievalTest(t *testing.T) (*RetrievalTool, *gorm.DB, testdb.Org) {
	t.Helper()
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	return NewRetrievalTool(agentrepo.NewDBAgentRepository(db)), db, org
}

func TestGetEquipmentProfile_Found(t *testing.T) {
	rt, db, org := setupRetrievalTest(t)
	eq := testdb.SeedEquipment(t, db, org, "CNC-001")

	user := model.User{BaseModel: model.BaseModel{ID: 1}, Role: model.RoleAdmin}
	result, err := rt.GetEquipmentProfile(eq.ID, user)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if result["code"] != "CNC-001" {
		t.Errorf("Expected code CNC-001, got %v", result["code"])
	}
	if result["type_name"] != org.EquipmentType.Name {
		t.Errorf("Expected type_name %s, got %v", org.EquipmentType.Name, result["type_name"])
	}
	if result["workshop_name"] != org.Workshop.Name {
		t.Errorf("Expected workshop_name %s, got %v", org.Workshop.Name, result["workshop_name"])
	}
	if result["factory_name"] != org.Factory.Name {
		t.Errorf("Expected factory_name %s, got %v", org.Factory.Name, result["factory_name"])
	}
}

func TestGetEquipmentProfile_NotFound(t *testing.T) {
	rt, _, _ := setupRetrievalTest(t)

	user := model.User{BaseModel: model.BaseModel{ID: 1}, Role: model.RoleAdmin}
	if _, err := rt.GetEquipmentProfile(9999, user); err == nil {
		t.Error("Expected error for non-existent equipment")
	}
}

func TestGetEquipmentProfile_PermissionDenied(t *testing.T) {
	rt, db, org := setupRetrievalTest(t)
	eq := testdb.SeedEquipment(t, db, org, "CNC-DENY")

	otherFactory := org.Factory.ID + 1
	user := model.User{
		BaseModel: model.BaseModel{ID: 2},
		Role:      model.RoleEngineer,
		FactoryID: &otherFactory,
	}

	if _, err := rt.GetEquipmentProfile(eq.ID, user); err == nil {
		t.Error("Expected permission denied for different factory")
	}
}

func TestSearchManualKnowledge_EmptyQuery(t *testing.T) {
	rt, _, _ := setupRetrievalTest(t)

	user := model.User{BaseModel: model.BaseModel{ID: 1}, Role: model.RoleAdmin}
	results, err := rt.SearchManualKnowledge("", nil, user)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("Expected 0 results for empty query, got %d", len(results))
	}
}

func TestSearchManualKnowledge_KnowledgeWeight(t *testing.T) {
	rt, db, org := setupRetrievalTest(t)
	author := testdb.SeedUser(t, db, org, "author", model.RoleEngineer)

	article := model.KnowledgeArticle{
		Title:           "轴承异响诊断",
		FaultPhenomenon: "设备运行时出现间歇性异响",
		Solution:        "检查轴承润滑状态",
		CreatedBy:       author.ID,
	}
	if err := db.Create(&article).Error; err != nil {
		t.Fatalf("seed knowledge article: %v", err)
	}

	user := model.User{BaseModel: model.BaseModel{ID: 1}, Role: model.RoleAdmin}
	found := false
	for _, r := range mustSearch(t, rt, "轴承异响", user) {
		if r.EvidenceType != "knowledge" {
			continue
		}
		found = true
		if r.Score < 0.70 {
			t.Errorf("Expected base score >= 0.70 for knowledge article, got %f", r.Score)
		}
	}
	if !found {
		t.Fatal("Expected at least 1 knowledge result")
	}
}

func TestSearchManualKnowledge_LimitToFive(t *testing.T) {
	rt, db, org := setupRetrievalTest(t)
	author := testdb.SeedUser(t, db, org, "author", model.RoleEngineer)

	for i := 0; i < 8; i++ {
		article := model.KnowledgeArticle{
			Title:           "电机保养",
			FaultPhenomenon: "电机温度过高",
			Solution:        "检查散热系统",
			CreatedBy:       author.ID,
		}
		if err := db.Create(&article).Error; err != nil {
			t.Fatalf("seed knowledge article: %v", err)
		}
	}

	user := model.User{BaseModel: model.BaseModel{ID: 1}, Role: model.RoleAdmin}
	if results := mustSearch(t, rt, "电机", user); len(results) > 5 {
		t.Errorf("Expected at most 5 results, got %d", len(results))
	}
}

func mustSearch(t *testing.T, rt *RetrievalTool, query string, user model.User) []dto.EvidenceItem {
	t.Helper()
	results, err := rt.SearchManualKnowledge(query, nil, user)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	return results
}
