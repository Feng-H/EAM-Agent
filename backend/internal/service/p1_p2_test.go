package service

import (
	"testing"
	"time"

	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/repository"
	"github.com/ems/backend/internal/testdb"
)

func TestAutoAssignAndSLABreach(t *testing.T) {
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	svc := NewRepairOrderService()

	reporter := testdb.SeedUser(t, db, org, "op_sla", model.RoleOperator)
	worker := testdb.SeedUser(t, db, org, "maint_sla", model.RoleMaintenance)
	eng := testdb.SeedUser(t, db, org, "eng_sla", model.RoleEngineer)
	eq := testdb.SeedEquipment(t, db, org, "EQ-SLA")

	order, err := svc.CreateOrder(&CreateOrderRequest{
		EquipmentID:      eq.ID,
		FaultDescription: "motor overheating",
		Priority:         1,
		ReporterID:       reporter.ID,
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if order.Status != model.RepairPending {
		t.Fatalf("expected pending, got %s", order.Status)
	}

	res, err := svc.AutoAssign(10, eng.ID, repository.FactoryScope{org.Factory.ID})
	if err != nil {
		t.Fatalf("auto assign: %v", err)
	}
	if res.AssignedCount != 1 {
		t.Fatalf("expected 1 assigned, got %d", res.AssignedCount)
	}

	reloaded, _ := svc.GetByID(order.ID)
	if reloaded.Status != model.RepairAssigned || reloaded.AssignedTo == nil || *reloaded.AssignedTo != worker.ID {
		t.Fatalf("expected assigned to worker %d, got status=%s assigned=%v", worker.ID, reloaded.Status, reloaded.AssignedTo)
	}

	// Simulate SLA deadline in the past
	past := time.Now().Add(-1 * time.Hour)
	db.Model(&model.RepairOrder{}).Where("id = ?", order.ID).Update("response_deadline", &past)

	escalated, err := svc.CheckSLABreaches()
	if err != nil {
		t.Fatalf("check sla: %v", err)
	}
	if escalated != 1 {
		t.Fatalf("expected 1 escalated, got %d", escalated)
	}

	cnt, err := NewNotificationService().UnreadCount(eng.ID)
	if err != nil || cnt == 0 {
		t.Fatalf("expected unread SLA notification for engineer, got count=%d err=%v", cnt, err)
	}
}

func TestLifecycleMothballSkipsTaskGeneration(t *testing.T) {
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	admin := testdb.SeedUser(t, db, org, "admin_lc", model.RoleAdmin)
	eq := testdb.SeedEquipment(t, db, org, "EQ-LC")

	// Seed an inspection template for this equipment's type
	tpl := model.InspectionTemplate{EquipmentTypeID: eq.TypeID, Name: "Daily Check"}
	if err := db.Create(&tpl).Error; err != nil {
		t.Fatalf("create template: %v", err)
	}

	lc := NewLifecycleService()
	order, err := lc.CreateOrder(eq.ID, "mothball", nil, "line idle", admin.ID)
	if err != nil {
		t.Fatalf("create lifecycle order: %v", err)
	}
	if _, err := lc.ApproveOrder(order.ID, admin.ID); err != nil {
		t.Fatalf("approve lifecycle order: %v", err)
	}

	inspSvc := NewInspectionTaskService()
	res, err := inspSvc.GenerateTasks(admin.ID, &GenerateTasksRequest{
		EquipmentIDs: []uint{eq.ID},
		Date:         time.Now(),
	})
	if err != nil {
		t.Fatalf("generate tasks: %v", err)
	}
	if res.CreatedCount != 0 {
		t.Fatalf("expected 0 tasks for mothballed equipment, got %d", res.CreatedCount)
	}
}

func TestSparePartRequisitionAndTransfer(t *testing.T) {
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	sup := testdb.SeedUser(t, db, org, "sup_sp", model.RoleSupervisor)

	f2 := model.Factory{BaseID: org.Base.ID, Code: "FAC-2", Name: "Factory 2"}
	if err := db.Create(&f2).Error; err != nil {
		t.Fatalf("create f2: %v", err)
	}

	part := model.SparePart{Code: "SP-001", Name: "Bearing", SafetyStock: 5}
	if err := db.Create(&part).Error; err != nil {
		t.Fatalf("create part: %v", err)
	}

	flowSvc := NewSparePartFlowService()
	req, err := flowSvc.CreateRequisition(org.Factory.ID, part.ID, 10, "low stock", sup.ID)
	if err != nil {
		t.Fatalf("create req: %v", err)
	}
	if _, err := flowSvc.ApproveRequisition(req.ID, sup.ID); err != nil {
		t.Fatalf("approve req: %v", err)
	}
	if _, err := flowSvc.ReceiveRequisition(req.ID, sup.ID, 10); err != nil {
		t.Fatalf("receive req: %v", err)
	}

	tr, err := flowSvc.CreateTransfer(org.Factory.ID, f2.ID, part.ID, 4, sup.ID)
	if err != nil {
		t.Fatalf("create transfer: %v", err)
	}
	if _, err := flowSvc.ReceiveTransfer(tr.ID, sup.ID); err != nil {
		t.Fatalf("receive transfer: %v", err)
	}
}
