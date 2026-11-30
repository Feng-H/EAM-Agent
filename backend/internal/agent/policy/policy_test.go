package policy

import (
	"testing"

	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/testdb"
	"gorm.io/gorm"
)

func setupPolicyTest(t *testing.T) (*gorm.DB, uint) {
	t.Helper()
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	factoryID := org.Factory.ID

	users := []*model.User{
		{Username: "admin", Role: model.RoleAdmin, FactoryID: &factoryID},
		{Username: "engineer", Role: model.RoleEngineer, FactoryID: &factoryID},
		{Username: "operator", Role: model.RoleOperator},
	}
	for _, u := range users {
		if err := db.Create(u).Error; err != nil {
			t.Fatalf("seed user %s: %v", u.Username, err)
		}
	}
	return db, factoryID
}

// userIDs returns admin/engineer/operator ids assigned by the database.
func userIDs(t *testing.T, db *gorm.DB) (admin, engineer, operator uint) {
	t.Helper()
	find := func(username string) uint {
		var u model.User
		if err := db.Where("username = ?", username).First(&u).Error; err != nil {
			t.Fatalf("lookup user %s: %v", username, err)
		}
		return u.ID
	}
	return find("admin"), find("engineer"), find("operator")
}

func TestDeriveAgentContext_DefaultLanguage(t *testing.T) {
	db, _ := setupPolicyTest(t)
	admin, _, _ := userIDs(t, db)
	svc := NewPolicyService()

	ctx, err := svc.DeriveAgentContext(admin, "admin", "")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if ctx.Language != "zh-CN" {
		t.Errorf("Expected default language zh-CN, got %s", ctx.Language)
	}
}

func TestDeriveAgentContext_CustomLanguage(t *testing.T) {
	db, _ := setupPolicyTest(t)
	admin, _, _ := userIDs(t, db)
	svc := NewPolicyService()

	ctx, err := svc.DeriveAgentContext(admin, "admin", "en-US")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if ctx.Language != "en-US" {
		t.Errorf("Expected language en-US, got %s", ctx.Language)
	}
}

func TestDeriveAgentContext_FactoryID(t *testing.T) {
	db, factoryID := setupPolicyTest(t)
	_, engineer, _ := userIDs(t, db)
	svc := NewPolicyService()

	ctx, err := svc.DeriveAgentContext(engineer, "engineer", "")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if ctx.FactoryID == nil || *ctx.FactoryID != factoryID {
		t.Errorf("Expected FactoryID %d, got %v", factoryID, ctx.FactoryID)
	}
}

func TestDeriveAgentContext_UserNotFound(t *testing.T) {
	setupPolicyTest(t)
	svc := NewPolicyService()

	_, err := svc.DeriveAgentContext(999999, "admin", "")
	if err == nil {
		t.Error("Expected error for non-existent user")
	}
}

func TestValidateScope_AdminBypass(t *testing.T) {
	svc := NewPolicyService()
	factoryID := uint(99)
	ctx := &AgentContext{
		UserID:    1,
		Role:      "admin",
		FactoryID: &factoryID,
	}

	otherFactory := uint(50)
	err := svc.ValidateScope(ctx, &otherFactory)
	if err != nil {
		t.Errorf("Admin should bypass scope check, got: %v", err)
	}
}

func TestValidateScope_SameFactory(t *testing.T) {
	svc := NewPolicyService()
	factoryID := uint(10)
	ctx := &AgentContext{
		UserID:    2,
		Role:      "engineer",
		FactoryID: &factoryID,
	}

	err := svc.ValidateScope(ctx, &factoryID)
	if err != nil {
		t.Errorf("Same factory should be allowed, got: %v", err)
	}
}

func TestValidateScope_DifferentFactory(t *testing.T) {
	svc := NewPolicyService()
	factoryID := uint(10)
	ctx := &AgentContext{
		UserID:    2,
		Role:      "engineer",
		FactoryID: &factoryID,
	}

	otherFactory := uint(20)
	err := svc.ValidateScope(ctx, &otherFactory)
	if err == nil {
		t.Error("Expected error for different factory access")
	}
}

func TestValidateScope_NoFactory(t *testing.T) {
	svc := NewPolicyService()
	ctx := &AgentContext{
		UserID:    3,
		Role:      "operator",
		FactoryID: nil,
	}

	err := svc.ValidateScope(ctx, nil)
	if err == nil {
		t.Error("Expected error for user with no factory")
	}
}

func TestValidateScope_NilRequested(t *testing.T) {
	svc := NewPolicyService()
	factoryID := uint(10)
	ctx := &AgentContext{
		UserID:    2,
		Role:      "engineer",
		FactoryID: &factoryID,
	}

	err := svc.ValidateScope(ctx, nil)
	if err != nil {
		t.Errorf("Nil requested factory should be allowed, got: %v", err)
	}
}
