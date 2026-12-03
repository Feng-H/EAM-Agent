package service

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/testdb"
	"github.com/ems/backend/pkg/database"
)

func TestProposal_SecurityLocksAndLifecycle(t *testing.T) {
	db := testdb.Setup(t)
	database.DB = db
	t.Cleanup(func() { database.DB = nil })
	org := testdb.SeedOrg(t, db)
	org2 := testdb.SeedOrgNamed(t, db, "OTHER_P")

	op := testdb.SeedUser(t, db, org, "op_prop", model.RoleOperator)
	eng := testdb.SeedUser(t, db, org, "eng_prop", model.RoleEngineer)
	worker := testdb.SeedUser(t, db, org, "worker_prop", model.RoleMaintenance)
	eq1 := testdb.SeedEquipment(t, db, org, "EQ-P1")
	eq2 := testdb.SeedEquipment(t, db, org2, "EQ-P2")

	order1 := model.RepairOrder{EquipmentID: eq1.ID, ReporterID: op.ID, Status: model.RepairPending, FaultDescription: "f1"}
	order2 := model.RepairOrder{EquipmentID: eq2.ID, ReporterID: op.ID, Status: model.RepairPending, FaultDescription: "f2"}
	if err := db.Create(&order1).Error; err != nil {
		t.Fatalf("seed order1: %v", err)
	}
	if err := db.Create(&order2).Error; err != nil {
		t.Fatalf("seed order2: %v", err)
	}

	svc := NewAgentService()

	var executedMu sync.Mutex
	executedCount := 0
	SetProposalExecutor(func(actionType, payloadJSON string, confirmer model.User, proposerUserID uint, proposalID uint) (string, error) {
		executedMu.Lock()
		defer executedMu.Unlock()
		executedCount++
		return "ok", nil
	})
	defer SetProposalExecutor(nil)

	// 1. Caller-supplied required_role must be ignored; assign_repair always locks to engineer.
	prop, err := svc.CreateProposal(op, org.Factory.ID, "assign_repair", "Assign", "summary", map[string]interface{}{
		"order_id":  order1.ID,
		"assign_to": worker.ID,
	}, nil, "operator")
	if err != nil {
		t.Fatalf("create proposal: %v", err)
	}
	if prop.RequiredRole != string(model.RoleEngineer) {
		t.Fatalf("expected locked required_role=engineer, got %s", prop.RequiredRole)
	}

	// 2. Cross-factory target order must be rejected even if factory_id matches caller.
	if _, err := svc.CreateProposal(eng, org.Factory.ID, "assign_repair", "Cross", "bad", map[string]interface{}{
		"order_id":  order2.ID,
		"assign_to": worker.ID,
	}, nil, ""); err == nil {
		t.Fatal("expected cross-factory order proposal to be rejected")
	}

	// 3. Operator cannot confirm or reject an engineer-level proposal.
	if _, err := svc.ConfirmProposal(prop.ID, op); err == nil {
		t.Fatal("expected operator confirm to fail")
	}
	if _, err := svc.RejectProposal(prop.ID, op); err == nil {
		t.Fatal("expected operator reject to fail")
	}

	// 4. Engineer can confirm once; second confirm must fail (no double execution).
	confirmed, err := svc.ConfirmProposal(prop.ID, eng)
	if err != nil {
		t.Fatalf("confirm proposal: %v", err)
	}
	if confirmed.Status != "confirmed" || confirmed.ConfirmedBy == nil || *confirmed.ConfirmedBy != eng.ID {
		t.Fatalf("unexpected confirmed state: %+v", confirmed)
	}
	if _, err := svc.ConfirmProposal(prop.ID, eng); err == nil {
		t.Fatal("expected second confirm to fail")
	}
	if executedCount != 1 {
		t.Fatalf("expected executor to run once, ran %d times", executedCount)
	}

	// 5. Expired proposals cannot be rejected or confirmed.
	propExp, err := svc.CreateProposal(eng, org.Factory.ID, "update_repair_progress", "Progress", "note", map[string]interface{}{
		"order_id":      order1.ID,
		"progress_note": "checked belt",
	}, nil, "")
	if err != nil {
		t.Fatalf("create exp proposal: %v", err)
	}
	past := time.Now().Add(-1 * time.Hour)
	db.Model(&model.AgentProposal{}).Where("id = ?", propExp.ID).Update("expires_at", &past)
	if _, err := svc.RejectProposal(propExp.ID, worker); err == nil {
		t.Fatal("expected expired proposal reject to fail")
	}
}

func TestToolsDispatch_WriteBoundariesAndPushLog(t *testing.T) {
	db := testdb.Setup(t)
	database.DB = db
	t.Cleanup(func() { database.DB = nil })
	org := testdb.SeedOrg(t, db)
	op := testdb.SeedUser(t, db, org, "op_td", model.RoleOperator)
	eng := testdb.SeedUser(t, db, org, "eng_td", model.RoleEngineer)
	worker := testdb.SeedUser(t, db, org, "worker_td", model.RoleMaintenance)
	eq := testdb.SeedEquipment(t, db, org, "EQ-TD")

	order := model.RepairOrder{EquipmentID: eq.ID, ReporterID: op.ID, Status: model.RepairConfirmed, FaultDescription: "noise"}
	if err := db.Create(&order).Error; err != nil {
		t.Fatalf("seed order: %v", err)
	}

	svc := NewAgentService()

	SetReportRepairCreator(func(equipmentID uint, faultDesc string, priority int, reporterID uint) (*model.RepairOrder, error) {
		o := &model.RepairOrder{EquipmentID: equipmentID, FaultDescription: faultDesc, Priority: priority, ReporterID: reporterID, Status: model.RepairPending}
		if err := db.Create(o).Error; err != nil {
			return nil, err
		}
		return o, nil
	})
	defer SetReportRepairCreator(nil)

	// report_repair delegates directly.
	repRes, err := svc.handleReportRepair(op, map[string]interface{}{
		"equipment_id":      float64(eq.ID),
		"fault_description": "leak",
	})
	if err != nil {
		t.Fatalf("report_repair: %v", err)
	}
	repMap := repRes.(map[string]interface{})
	if repMap["order_id"].(uint) == 0 {
		t.Fatal("expected created order_id")
	}

	// update_repair_progress and close_repair_order create pending proposals instead of mutating RepairOrder.
	updRes, err := svc.handleUpdateRepairProgress(worker, map[string]interface{}{
		"order_id":      float64(order.ID),
		"progress_note": "replaced seal",
	})
	if err != nil {
		t.Fatalf("update_repair_progress: %v", err)
	}
	if updRes.(map[string]interface{})["status"] != "pending_confirmation" {
		t.Fatalf("expected pending_confirmation, got %v", updRes)
	}

	closeRes, err := svc.handleCloseRepairOrder(eng, map[string]interface{}{
		"order_id": float64(order.ID),
		"solution": "fixed",
	})
	if err != nil {
		t.Fatalf("close_repair_order: %v", err)
	}
	if closeRes.(map[string]interface{})["status"] != "pending_confirmation" {
		t.Fatalf("expected pending_confirmation, got %v", closeRes)
	}

	var reloaded model.RepairOrder
	db.First(&reloaded, order.ID)
	if reloaded.Status != model.RepairConfirmed {
		t.Fatalf("order status must remain confirmed before proposal confirmation, got %s", reloaded.Status)
	}

	// Verify NotifyEvent writes AgentPushLog without touching AgentArtifact (SessionID=0 FK).
	gotWebhook := make(chan string, 1)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotWebhook <- r.Header.Get("X-EMS-Signature")
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	if err := svc.Subscribe(eng.ID, "ng_inspection", true, nil, ts.URL, "topsecret"); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	svc.NotifyEvent("ng_inspection", eq.ID, map[string]interface{}{
		"factory_id": org.Factory.ID,
		"title":      "NG Alert",
		"summary":    "Pump leak",
	})

	select {
	case sig := <-gotWebhook:
		if sig == "" {
			t.Fatal("expected HMAC signature header")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for webhook delivery")
	}

	var logCnt, artCnt int64
	db.Model(&model.AgentPushLog{}).Count(&logCnt)
	db.Model(&model.AgentArtifact{}).Count(&artCnt)
	if logCnt == 0 {
		t.Fatal("expected AgentPushLog row to be created")
	}
	if artCnt != 0 {
		t.Fatalf("expected 0 AgentArtifact rows for non-session event push, got %d", artCnt)
	}
}
