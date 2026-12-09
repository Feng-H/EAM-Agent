package repository_test

import (
	"testing"

	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/repository"
	"github.com/ems/backend/internal/testdb"
)

// Seed data surfaces real constraints (FKs, uniques) — build via testdb helpers.

func seedPartWithStock(t *testing.T, partCode string, factoryID uint, qty, safety int) *repository.SparePartInventoryRepository {
	t.Helper()
	partRepo := repository.NewSparePartRepository()
	invRepo := repository.NewSparePartInventoryRepository()
	part := &model.SparePart{Code: partCode, Name: partCode, SafetyStock: safety}
	if err := partRepo.Create(part); err != nil {
		t.Fatalf("create part %s: %v", partCode, err)
	}
	if err := invRepo.Upsert(part.ID, factoryID, qty); err != nil {
		t.Fatalf("upsert stock %s: %v", partCode, err)
	}
	return invRepo
}

func TestInventoryList_FactoryScope(t *testing.T) {
	db := testdb.Setup(t)
	orgA := testdb.SeedOrgNamed(t, db, "A")
	orgB := testdb.SeedOrgNamed(t, db, "B")
	invRepo := repository.NewSparePartInventoryRepository()
	_ = seedPartWithStock(t, "SP-A", orgA.Factory.ID, 10, 5)
	_ = seedPartWithStock(t, "SP-B", orgB.Factory.ID, 10, 5)

	// Scoped to factory A only: B's row must not appear.
	rows, total, err := invRepo.List(repository.InventoryFilter{FactoryIDs: []uint{orgA.Factory.ID}, Page: 1, PageSize: 50})
	if err != nil {
		t.Fatalf("list scoped: %v", err)
	}
	if total != 1 || len(rows) != 1 || rows[0].FactoryID != orgA.Factory.ID {
		t.Errorf("expected only factory A row, got total=%d rows=%+v", total, rows)
	}

	// Empty scope (non-nil): default deny — no rows.
	rows, total, err = invRepo.List(repository.InventoryFilter{FactoryIDs: []uint{}, Page: 1, PageSize: 50})
	if err != nil {
		t.Fatalf("list empty scope: %v", err)
	}
	if total != 0 || len(rows) != 0 {
		t.Errorf("empty scope must match nothing, got total=%d", total)
	}

	// Nil scope (admin): legacy behaviour — everything.
	_, total, err = invRepo.List(repository.InventoryFilter{Page: 1, PageSize: 50})
	if err != nil {
		t.Fatalf("list unscoped: %v", err)
	}
	if total != 2 {
		t.Errorf("unscoped must see both factories, got total=%d", total)
	}
}

func TestLowStockAlerts_FactoryScope(t *testing.T) {
	db := testdb.Setup(t)
	orgA := testdb.SeedOrgNamed(t, db, "A")
	orgB := testdb.SeedOrgNamed(t, db, "B")
	invRepo := repository.NewSparePartInventoryRepository()
	// qty below safety stock in both factories.
	_ = seedPartWithStock(t, "SP-LOW-A", orgA.Factory.ID, 1, 10)
	_ = seedPartWithStock(t, "SP-LOW-B", orgB.Factory.ID, 2, 10)

	alerts, err := invRepo.GetLowStockAlerts([]uint{orgA.Factory.ID})
	if err != nil {
		t.Fatalf("alerts scoped: %v", err)
	}
	if len(alerts) != 1 || alerts[0].FactoryID != orgA.Factory.ID {
		t.Errorf("expected only factory A alert, got %+v", alerts)
	}

	alerts, err = invRepo.GetLowStockAlerts([]uint{})
	if err != nil {
		t.Fatalf("alerts empty scope: %v", err)
	}
	if len(alerts) != 0 {
		t.Errorf("empty scope must see no alerts, got %d", len(alerts))
	}
}

func TestConsumptionList_FactoryScope(t *testing.T) {
	db := testdb.Setup(t)
	orgA := testdb.SeedOrgNamed(t, db, "A")
	orgB := testdb.SeedOrgNamed(t, db, "B")
	eqA := testdb.SeedEquipment(t, db, orgA, "EQ-A1")
	eqB := testdb.SeedEquipment(t, db, orgB, "EQ-B1")
	user := testdb.SeedUser(t, db, orgA, "worker", model.RoleMaintenance)

	partRepo := repository.NewSparePartRepository()
	part := &model.SparePart{Code: "SP-CONS", Name: "consumable"}
	if err := partRepo.Create(part); err != nil {
		t.Fatalf("create part: %v", err)
	}
	consRepo := repository.NewSparePartConsumptionRepository()
	mkOrder := func(eqID uint) uint {
		order := &model.RepairOrder{
			EquipmentID:      eqID,
			ReporterID:       user.ID,
			FaultDescription: "scope test",
			Status:           model.RepairPending,
		}
		if err := repository.DB.Create(order).Error; err != nil {
			t.Fatalf("create order eq=%d: %v", eqID, err)
		}
		return order.ID
	}
	for _, eqID := range []uint{eqA.ID, eqB.ID} {
		oid := mkOrder(eqID)
		cons := &model.SparePartConsumption{SparePartID: part.ID, OrderID: &oid, Quantity: 1, UserID: user.ID}
		if err := consRepo.Create(cons); err != nil {
			t.Fatalf("create consumption: %v", err)
		}
	}

	// Scoped to A: only A's consumption visible.
	rows, total, err := consRepo.List(repository.ConsumptionFilter{FactoryIDs: []uint{orgA.Factory.ID}, Page: 1, PageSize: 50})
	if err != nil {
		t.Fatalf("list scoped: %v", err)
	}
	if total != 1 || len(rows) != 1 {
		t.Errorf("expected exactly 1 consumption (factory A), got total=%d", total)
	}

	// Empty scope: nothing.
	_, total, err = consRepo.List(repository.ConsumptionFilter{FactoryIDs: []uint{}, Page: 1, PageSize: 50})
	if err != nil {
		t.Fatalf("list empty scope: %v", err)
	}
	if total != 0 {
		t.Errorf("empty scope must match nothing, got %d", total)
	}
}
