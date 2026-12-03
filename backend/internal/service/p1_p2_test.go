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

func TestSLABreach_AtomicNoDuplicate(t *testing.T) {
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	org2 := testdb.SeedOrgNamed(t, db, "OTHER")
	svc := NewRepairOrderService()

	reporter := testdb.SeedUser(t, db, org, "op_sla2", model.RoleOperator)
	eng := testdb.SeedUser(t, db, org, "eng_sla2", model.RoleEngineer)
	sup := testdb.SeedUser(t, db, org, "sup_sla2", model.RoleSupervisor)
	eq := testdb.SeedEquipment(t, db, org, "EQ-SLA2")

	order, err := svc.CreateOrder(&CreateOrderRequest{
		EquipmentID:      eq.ID,
		FaultDescription: "vibration",
		Priority:         1,
		ReporterID:       reporter.ID,
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}

	past := time.Now().Add(-45 * time.Minute)
	db.Model(&model.RepairOrder{}).Where("id = ?", order.ID).Update("response_deadline", &past)

	// Scanning another factory's scope must not escalate org's order.
	if escalated, err := svc.CheckSLABreaches(repository.FactoryScope{org2.Factory.ID}); err != nil || escalated != 0 {
		t.Fatalf("expected 0 escalated for other factory scope, got %d err=%v", escalated, err)
	}

	// First scan escalates to Level 1; immediate second scan must not double-escalate.
	if escalated, err := svc.CheckSLABreaches(repository.FactoryScope{org.Factory.ID}); err != nil || escalated != 1 {
		t.Fatalf("expected 1 level-1 escalation, got %d err=%v", escalated, err)
	}
	if escalated, err := svc.CheckSLABreaches(repository.FactoryScope{org.Factory.ID}); err != nil || escalated != 0 {
		t.Fatalf("expected 0 duplicate level-1 escalation, got %d err=%v", escalated, err)
	}

	// Backdate sla_breached_at by 35 minutes -> Level 2 escalates once.
	breachedAt := time.Now().Add(-35 * time.Minute)
	db.Model(&model.RepairOrder{}).Where("id = ?", order.ID).Update("sla_breached_at", &breachedAt)
	if escalated, err := svc.CheckSLABreaches(); err != nil || escalated != 1 {
		t.Fatalf("expected 1 level-2 escalation, got %d err=%v", escalated, err)
	}
	if escalated, err := svc.CheckSLABreaches(); err != nil || escalated != 0 {
		t.Fatalf("expected 0 duplicate level-2 escalation, got %d err=%v", escalated, err)
	}

	if cnt, err := NewNotificationService().UnreadCount(eng.ID); err != nil || cnt == 0 {
		t.Fatalf("expected level-1 notification for engineer, got cnt=%d err=%v", cnt, err)
	}
	if cnt, err := NewNotificationService().UnreadCount(sup.ID); err != nil || cnt == 0 {
		t.Fatalf("expected level-2 notification for supervisor, got cnt=%d err=%v", cnt, err)
	}
}

func TestLifecycle_GuardsSyncAndTransfer(t *testing.T) {
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	org2 := testdb.SeedOrgNamed(t, db, "DEST")
	admin := testdb.SeedUser(t, db, org, "admin_lc2", model.RoleAdmin)
	eq := testdb.SeedEquipment(t, db, org, "EQ-LC2")

	equipSvc := NewEquipmentService()
	lc := NewLifecycleService()
	repairSvc := NewRepairOrderService()

	// Seal syncs LifecyclePhase = mothballed and blocks repair creation.
	if err := equipSvc.Seal(eq.ID); err != nil {
		t.Fatalf("seal: %v", err)
	}
	got, _ := equipSvc.GetByID(eq.ID)
	if got.LifecyclePhase != "mothballed" || got.Status != "stopped" {
		t.Fatalf("expected mothballed/stopped after seal, got %s/%s", got.LifecyclePhase, got.Status)
	}
	if _, err := repairSvc.CreateOrder(&CreateOrderRequest{
		EquipmentID:      eq.ID,
		FaultDescription: "should fail on mothballed",
		ReporterID:       admin.ID,
	}); err == nil {
		t.Fatal("expected error creating repair order for mothballed equipment")
	}

	// Unseal via lifecycle order restores in_service/running, and duplicate pending is blocked.
	unsealOrder, err := lc.CreateOrder(eq.ID, "unseal", nil, "resume production", admin.ID)
	if err != nil {
		t.Fatalf("create unseal order: %v", err)
	}
	if _, err := lc.CreateOrder(eq.ID, "scrap", nil, "duplicate pending", admin.ID); err == nil {
		t.Fatal("expected error creating duplicate pending lifecycle order")
	}
	if _, err := lc.ApproveOrder(unsealOrder.ID, admin.ID); err != nil {
		t.Fatalf("approve unseal: %v", err)
	}
	// Double approval must fail.
	if _, err := lc.ApproveOrder(unsealOrder.ID, admin.ID); err == nil {
		t.Fatal("expected error double-approving lifecycle order")
	}

	// Cross-factory transfer moves workshop.
	transferOrder, err := lc.CreateOrder(eq.ID, "transfer", &org2.Workshop.ID, "relocate", admin.ID)
	if err != nil {
		t.Fatalf("create transfer order: %v", err)
	}
	if _, err := lc.ApproveOrder(transferOrder.ID, admin.ID); err != nil {
		t.Fatalf("approve transfer: %v", err)
	}
	got, _ = equipSvc.GetByID(eq.ID)
	if got.WorkshopID != org2.Workshop.ID {
		t.Fatalf("expected workshop %d after transfer, got %d", org2.Workshop.ID, got.WorkshopID)
	}

	// Scrap blocks resurrection via lifecycle orders or Enable/Seal.
	scrapOrder, err := lc.CreateOrder(eq.ID, "scrap", nil, "end of life", admin.ID)
	if err != nil {
		t.Fatalf("create scrap order: %v", err)
	}
	if _, err := lc.ApproveOrder(scrapOrder.ID, admin.ID); err != nil {
		t.Fatalf("approve scrap: %v", err)
	}
	if _, err := lc.CreateOrder(eq.ID, "unseal", nil, "resurrect", admin.ID); err == nil {
		t.Fatal("expected error creating unseal on scrapped equipment")
	}
	if err := equipSvc.Enable(eq.ID); err == nil {
		t.Fatal("expected error enabling scrapped equipment")
	}
}

func TestSparePartFlow_GuardsAndNoFakeConsumption(t *testing.T) {
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	org2 := testdb.SeedOrgNamed(t, db, "SP2")
	sup := testdb.SeedUser(t, db, org, "sup_sp2", model.RoleSupervisor)

	part := model.SparePart{Code: "SP-002", Name: "Valve", SafetyStock: 5}
	if err := db.Create(&part).Error; err != nil {
		t.Fatalf("create part: %v", err)
	}

	flowSvc := NewSparePartFlowService()
	spareSvc := NewSparePartService()

	req, err := flowSvc.CreateRequisition(org.Factory.ID, part.ID, 10, "restock", sup.ID)
	if err != nil {
		t.Fatalf("create req: %v", err)
	}
	if _, err := flowSvc.ApproveRequisition(req.ID, sup.ID); err != nil {
		t.Fatalf("approve req: %v", err)
	}
	// Over-receiving must be rejected.
	if _, err := flowSvc.ReceiveRequisition(req.ID, sup.ID, 11); err == nil {
		t.Fatal("expected error for over-receiving requisition")
	}
	if _, err := flowSvc.ReceiveRequisition(req.ID, sup.ID, 6); err != nil {
		t.Fatalf("partial receive: %v", err)
	}
	if _, err := flowSvc.ReceiveRequisition(req.ID, sup.ID, 4); err != nil {
		t.Fatalf("final receive: %v", err)
	}
	if _, err := flowSvc.ReceiveRequisition(req.ID, sup.ID, 1); err == nil {
		t.Fatal("expected error double-receiving completed requisition")
	}

	// Transfer deducts source without writing SparePartConsumption rows.
	tr, err := flowSvc.CreateTransfer(org.Factory.ID, org2.Factory.ID, part.ID, 4, sup.ID)
	if err != nil {
		t.Fatalf("create transfer: %v", err)
	}
	var consumptionCount int64
	db.Model(&model.SparePartConsumption{}).Where("spare_part_id = ?", part.ID).Count(&consumptionCount)
	if consumptionCount != 0 {
		t.Fatalf("transfer must not create fake consumption rows, got %d", consumptionCount)
	}
	if _, err := flowSvc.ReceiveTransfer(tr.ID, sup.ID); err != nil {
		t.Fatalf("receive transfer: %v", err)
	}
	if _, err := flowSvc.ReceiveTransfer(tr.ID, sup.ID); err == nil {
		t.Fatal("expected error double-receiving transfer")
	}

	// RecordConsumption delegates to StockOut and deducts inventory.
	if err := spareSvc.RecordConsumption(part.ID, org.Factory.ID, 2, nil, nil, sup.ID, "used"); err != nil {
		t.Fatalf("record consumption: %v", err)
	}
	var srcInv, dstInv model.SparePartInventory
	db.Where("spare_part_id = ? AND factory_id = ?", part.ID, org.Factory.ID).First(&srcInv)
	db.Where("spare_part_id = ? AND factory_id = ?", part.ID, org2.Factory.ID).First(&dstInv)
	if srcInv.Quantity != 4 || dstInv.Quantity != 4 {
		t.Fatalf("unexpected inventory quantities: src=%d dst=%d (want 4, 4)", srcInv.Quantity, dstInv.Quantity)
	}
}

func TestInspectionNG_TriggersRepairWithSLAAndNotification(t *testing.T) {
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	op := testdb.SeedUser(t, db, org, "op_ng", model.RoleOperator)
	eng := testdb.SeedUser(t, db, org, "eng_ng", model.RoleEngineer)
	eq := testdb.SeedEquipment(t, db, org, "EQ-NG")

	tpl := model.InspectionTemplate{EquipmentTypeID: eq.TypeID, Name: "NG Check"}
	if err := db.Create(&tpl).Error; err != nil {
		t.Fatalf("create template: %v", err)
	}
	item := model.InspectionItem{TemplateID: tpl.ID, Name: "Oil Pressure"}
	if err := db.Create(&item).Error; err != nil {
		t.Fatalf("create item: %v", err)
	}

	inspSvc := NewInspectionTaskService()
	task, err := inspSvc.CreateTask(&CreateTaskRequest{
		EquipmentID:   eq.ID,
		TemplateID:    tpl.ID,
		AssignedTo:    op.ID,
		ScheduledDate: time.Now(),
	})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}

	res, err := inspSvc.CompleteInspection(op.ID, task.ID, []CompleteInspectionRecord{
		{ItemID: item.ID, Result: "NG", Remark: "pressure too low"},
	}, nil, nil)
	if err != nil {
		t.Fatalf("complete inspection: %v", err)
	}
	if res.NGCount != 1 {
		t.Fatalf("expected 1 NG item, got %d", res.NGCount)
	}

	var orders []model.RepairOrder
	db.Where("equipment_id = ?", eq.ID).Find(&orders)
	if len(orders) != 1 {
		t.Fatalf("expected 1 repair order from NG inspection, got %d", len(orders))
	}
	if orders[0].ResponseDeadline == nil || orders[0].ResolutionDeadline == nil {
		t.Fatal("expected NG-triggered repair order to have SLA deadlines")
	}

	if cnt, err := NewNotificationService().UnreadCount(eng.ID); err != nil || cnt == 0 {
		t.Fatalf("expected notification for engineer on NG inspection, got cnt=%d err=%v", cnt, err)
	}
}

func TestMaintenanceComplete_ConsumesSparePartsAndRejectsInsufficientStock(t *testing.T) {
	db := testdb.Setup(t)
	org := testdb.SeedOrg(t, db)
	worker := testdb.SeedUser(t, db, org, "worker_mp", model.RoleMaintenance)
	eq := testdb.SeedEquipment(t, db, org, "EQ-MP")

	plan := model.MaintenancePlan{
		Name:            "Monthly PM",
		EquipmentTypeID: eq.TypeID,
		CycleDays:       30,
	}
	if err := db.Create(&plan).Error; err != nil {
		t.Fatalf("create plan: %v", err)
	}
	item := model.MaintenancePlanItem{PlanID: plan.ID, Name: "Change Filter"}
	if err := db.Create(&item).Error; err != nil {
		t.Fatalf("create item: %v", err)
	}
	task := model.MaintenanceTask{
		PlanID:        plan.ID,
		EquipmentID:   eq.ID,
		AssignedTo:    worker.ID,
		ScheduledDate: time.Now().Format("2006-01-02"),
		DueDate:       time.Now().Format("2006-01-02"),
		Status:        "in_progress",
	}
	if err := db.Create(&task).Error; err != nil {
		t.Fatalf("create task: %v", err)
	}

	part := model.SparePart{Code: "SP-PM-1", Name: "Filter", SafetyStock: 2}
	if err := db.Create(&part).Error; err != nil {
		t.Fatalf("create part: %v", err)
	}
	spareSvc := NewSparePartService()
	if err := spareSvc.StockIn(part.ID, org.Factory.ID, 5, "seed", worker.ID); err != nil {
		t.Fatalf("stock in: %v", err)
	}

	maintSvc := NewMaintenanceTaskService()

	// Insufficient stock fails atomically without completing the task.
	if _, err := maintSvc.CompleteMaintenance(&CompleteMaintenanceRequest{
		TaskID: task.ID,
		UserID: worker.ID,
		Records: []MaintenanceItemRecord{
			{ItemID: item.ID, Result: "OK"},
		},
		SpareParts: []MaintenanceSparePartConsumption{
			{SparePartID: part.ID, Quantity: 6},
		},
	}); err == nil {
		t.Fatal("expected error when spare part stock is insufficient")
	}
	var stillInProgress model.MaintenanceTask
	db.First(&stillInProgress, task.ID)
	if stillInProgress.Status != "in_progress" {
		t.Fatalf("task status must remain in_progress after stock failure, got %s", stillInProgress.Status)
	}

	// Valid consumption completes task and deducts stock + writes consumption row.
	if _, err := maintSvc.CompleteMaintenance(&CompleteMaintenanceRequest{
		TaskID: task.ID,
		UserID: worker.ID,
		Records: []MaintenanceItemRecord{
			{ItemID: item.ID, Result: "OK"},
		},
		SpareParts: []MaintenanceSparePartConsumption{
			{SparePartID: part.ID, Quantity: 3},
		},
	}); err != nil {
		t.Fatalf("complete maintenance: %v", err)
	}

	var inv model.SparePartInventory
	db.Where("spare_part_id = ? AND factory_id = ?", part.ID, org.Factory.ID).First(&inv)
	if inv.Quantity != 2 {
		t.Fatalf("expected remaining quantity 2, got %d", inv.Quantity)
	}
	var consCnt int64
	db.Model(&model.SparePartConsumption{}).Where("task_id = ? AND spare_part_id = ?", task.ID, part.ID).Count(&consCnt)
	if consCnt != 1 {
		t.Fatalf("expected 1 SparePartConsumption row linked to task, got %d", consCnt)
	}
}
