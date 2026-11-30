package service

import (
	"testing"

	"github.com/ems/backend/internal/dto"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/testdb"
)

// The workflow module owns legality; these tests prove the service layer
// actually routes every status write through it, on a real database.

func newRepairFixtures(t *testing.T) (*RepairOrderService, model.User, model.Equipment, model.User, model.User) {
	t.Helper()
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	svc := NewRepairOrderService()
	admin := testdb.SeedUser(t, db, org, "admin", model.RoleAdmin)
	reporter := testdb.SeedUser(t, db, org, "reporter", model.RoleOperator)
	worker := testdb.SeedUser(t, db, org, "worker", model.RoleMaintenance)
	eq := testdb.SeedEquipment(t, db, org, "EQ-WF")
	return svc, admin, eq, reporter, worker
}

func mustCreate(t *testing.T, svc *RepairOrderService, eq model.Equipment, reporterID uint) *model.RepairOrder {
	t.Helper()
	order, err := svc.CreateOrder(&CreateOrderRequest{
		EquipmentID:      eq.ID,
		FaultDescription: "workflow test fault",
		ReporterID:       reporterID,
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	return order
}

func statusOf(t *testing.T, svc *RepairOrderService, id uint) model.RepairStatus {
	t.Helper()
	got, err := svc.GetByID(id)
	if err != nil {
		t.Fatalf("reload order: %v", err)
	}
	return got.Status
}

func TestWorkflow_FullHappyPath(t *testing.T) {
	svc, admin, eq, reporter, worker := newRepairFixtures(t)
	order := mustCreate(t, svc, eq, reporter.ID)

	if order.Status != model.RepairPending {
		t.Fatalf("expected pending, got %s", order.Status)
	}

	steps := []struct {
		name string
		run  func() error
		want model.RepairStatus
	}{
		{"assign", func() error {
			_, err := svc.AssignOrder(order.ID, worker.ID, admin.ID)
			return err
		}, model.RepairAssigned},
		{"start", func() error { return svc.StartRepair(order.ID, worker.ID) }, model.RepairInProgress},
		{"submit testing", func() error {
			return svc.UpdateRepair(order.ID, worker.ID, &UpdateRepairRequest{Solution: "fixed", NextStatus: "testing"})
		}, model.RepairTesting},
		{"reporter confirms", func() error {
			return svc.ConfirmRepair(order.ID, admin.ID, true, "", nil)
		}, model.RepairConfirmed},
		{"audit approves", func() error {
			return svc.AuditRepair(order.ID, admin.ID, &dto.AuditRepairRequest{Approved: true, Comment: "wf"})
		}, model.RepairClosed},
	}

	for _, step := range steps {
		if err := step.run(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if got := statusOf(t, svc, order.ID); got != step.want {
			t.Fatalf("%s: expected %s, got %s", step.name, step.want, got)
		}
	}

	// Closing the loop must return the equipment to running.
	eqAfter, err := svc.equipRepo.GetByID(eq.ID)
	if err != nil {
		t.Fatalf("reload equipment: %v", err)
	}
	if eqAfter.Status != "running" {
		t.Errorf("equipment must be running after close, got %q", eqAfter.Status)
	}
}

func TestWorkflow_SkipIsRejected(t *testing.T) {
	svc, admin, eq, reporter, worker := newRepairFixtures(t)
	order := mustCreate(t, svc, eq, reporter.ID)

	// pending → in_progress skips assignment.
	if err := svc.StartRepair(order.ID, worker.ID); err == nil {
		t.Fatal("starting from pending must be rejected")
	}

	// pending → closed was exactly what the agent tool used to do.
	if err := svc.AuditRepair(order.ID, admin.ID, &dto.AuditRepairRequest{Approved: true}); err == nil {
		t.Fatal("auditing from pending must be rejected")
	}

	// Refused writes must not mutate the order.
	if got := statusOf(t, svc, order.ID); got != model.RepairPending {
		t.Errorf("order must remain pending after refused writes, got %s", got)
	}
}

func TestWorkflow_RejectionLoops(t *testing.T) {
	svc, admin, eq, reporter, worker := newRepairFixtures(t)
	order := mustCreate(t, svc, eq, reporter.ID)

	if _, err := svc.AssignOrder(order.ID, worker.ID, admin.ID); err != nil {
		t.Fatalf("assign: %v", err)
	}
	if err := svc.StartRepair(order.ID, worker.ID); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := svc.UpdateRepair(order.ID, worker.ID, &UpdateRepairRequest{Solution: "s", NextStatus: "testing"}); err != nil {
		t.Fatalf("submit testing: %v", err)
	}

	// Reporter rejects: back to in_progress.
	if err := svc.ConfirmRepair(order.ID, admin.ID, false, "没有修好", nil); err != nil {
		t.Fatalf("reject: %v", err)
	}
	if got := statusOf(t, svc, order.ID); got != model.RepairInProgress {
		t.Fatalf("expected in_progress after rejection, got %s", got)
	}

	// Resubmit via testing, confirm again, then audit-reject: back to in_progress.
	if err := svc.UpdateRepair(order.ID, worker.ID, &UpdateRepairRequest{Solution: "s2", NextStatus: "testing"}); err != nil {
		t.Fatalf("resubmit: %v", err)
	}
	if err := svc.ConfirmRepair(order.ID, admin.ID, true, "", nil); err != nil {
		t.Fatalf("re-confirm: %v", err)
	}
	if err := svc.AuditRepair(order.ID, admin.ID, &dto.AuditRepairRequest{Approved: false, Comment: "不通过"}); err != nil {
		t.Fatalf("audit reject: %v", err)
	}
	if got := statusOf(t, svc, order.ID); got != model.RepairInProgress {
		t.Errorf("expected in_progress after audit rejection, got %s", got)
	}
}
