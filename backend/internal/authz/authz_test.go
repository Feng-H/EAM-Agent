package authz

import (
	"testing"

	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/repository"
	"github.com/ems/backend/internal/testdb"
)

func TestResolve_LegacyPrimaryFactory(t *testing.T) {
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	// SeedUser writes users.factory_id only, i.e. the pre-multi-factory shape.
	engineer := testdb.SeedUser(t, db, org, "engineer", model.RoleEngineer)

	scope := Resolve(engineer)
	if scope.Unrestricted {
		t.Fatal("an engineer must never be unrestricted")
	}
	if len(scope.FactoryIDs) != 1 || scope.FactoryIDs[0] != org.Factory.ID {
		t.Errorf("expected the legacy factory_id to be the scope, got %v", scope.FactoryIDs)
	}
	if !scope.Allows(org.Factory.ID) {
		t.Error("expected access to the primary factory")
	}
}

func TestResolve_ExplicitGrants(t *testing.T) {
	db := testdb.Setup(t)
	orgA := testdb.SeedOrgNamed(t, db, "A")
	orgB := testdb.SeedOrgNamed(t, db, "B")
	orgC := testdb.SeedOrgNamed(t, db, "C")
	engineer := testdb.SeedUser(t, db, orgA, "engineer", model.RoleEngineer)

	if err := repository.NewUserFactoryRepository().ReplaceForUser(engineer.ID, []uint{orgA.Factory.ID, orgB.Factory.ID}); err != nil {
		t.Fatalf("grant: %v", err)
	}

	scope := Resolve(engineer)
	if scope.Unrestricted {
		t.Fatal("an engineer must never be unrestricted")
	}
	if !scope.Allows(orgA.Factory.ID) || !scope.Allows(orgB.Factory.ID) {
		t.Errorf("expected access to both granted factories, got %v", scope.FactoryIDs)
	}
	if scope.Allows(orgC.Factory.ID) {
		t.Error("must not allow an ungranted factory")
	}
}

func TestResolve_AdminIsUnrestricted(t *testing.T) {
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	admin := testdb.SeedUser(t, db, org, "admin", model.RoleAdmin)

	scope := Resolve(admin)
	if !scope.Unrestricted {
		t.Fatal("admin must be unrestricted")
	}
	if !scope.Allows(org.Factory.ID) {
		t.Error("admin must allow any factory")
	}
	if id := FactoryIDs(admin); id != nil {
		t.Errorf("unrestricted users must produce no filter, got %v", id)
	}
}

func TestResolve_NoFactorySeesNothing(t *testing.T) {
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	user := testdb.SeedUser(t, db, org, "nofactory", model.RoleOperator)
	// Detach from every factory: default deny must follow.
	if err := db.Model(&model.User{}).Where("id = ?", user.ID).Update("factory_id", nil).Error; err != nil {
		t.Fatalf("detach: %v", err)
	}
	user.FactoryID = nil

	scope := Resolve(user)
	if scope.Unrestricted {
		t.Fatal("must not be unrestricted")
	}
	if scope.Allows(org.Factory.ID) {
		t.Error("a user with no factory must not see any factory")
	}
	if len(scope.FactoryIDs) != 0 {
		t.Errorf("expected an empty scope, got %v", scope.FactoryIDs)
	}
}

func TestScopeQuery_FiltersToScope(t *testing.T) {
	db := testdb.Setup(t)
	orgA := testdb.SeedOrgNamed(t, db, "A")
	orgB := testdb.SeedOrgNamed(t, db, "B")
	operator := testdb.SeedUser(t, db, orgA, "operator", model.RoleOperator)
	testdb.SeedUser(t, db, orgB, "other", model.RoleOperator)

	var users []model.User
	query := ScopeQuery(db.Model(&model.User{}), operator, "factory_id")
	if err := query.Find(&users).Error; err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(users) != 1 {
		t.Fatalf("expected only the operator's own factory, got %d rows", len(users))
	}
	if users[0].ID != operator.ID {
		t.Errorf("expected the operator, got user %d", users[0].ID)
	}
}

func TestReplaceForUser_ReplacesNotAppends(t *testing.T) {
	db := testdb.Setup(t)
	orgA := testdb.SeedOrgNamed(t, db, "A")
	orgB := testdb.SeedOrgNamed(t, db, "B")
	user := testdb.SeedUser(t, db, orgA, "u", model.RoleEngineer)
	repo := repository.NewUserFactoryRepository()

	if err := repo.ReplaceForUser(user.ID, []uint{orgA.Factory.ID, orgB.Factory.ID}); err != nil {
		t.Fatalf("first grant: %v", err)
	}
	if err := repo.ReplaceForUser(user.ID, []uint{orgB.Factory.ID}); err != nil {
		t.Fatalf("second grant: %v", err)
	}

	ids, err := repo.ListFactoryIDsByUser(user.ID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(ids) != 1 || ids[0] != orgB.Factory.ID {
		t.Errorf("expected only the second grant to remain, got %v", ids)
	}
}

func TestBackfillFromPrimaryFactory_FillsGapsOnly(t *testing.T) {
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	legacy := testdb.SeedUser(t, db, org, "legacy", model.RoleEngineer)

	repo := repository.NewUserFactoryRepository()
	created, err := repo.BackfillFromPrimaryFactory(db)
	if err != nil {
		t.Fatalf("backfill: %v", err)
	}
	if created != 1 {
		t.Errorf("expected one grant created, got %d", created)
	}

	// Idempotent: a second run creates nothing.
	created, err = repo.BackfillFromPrimaryFactory(db)
	if err != nil {
		t.Fatalf("second backfill: %v", err)
	}
	if created != 0 {
		t.Errorf("backfill must be idempotent, created %d on the second run", created)
	}

	ids, _ := repo.ListFactoryIDsByUser(legacy.ID)
	if len(ids) != 1 || ids[0] != org.Factory.ID {
		t.Errorf("expected the primary factory backfilled, got %v", ids)
	}
}
