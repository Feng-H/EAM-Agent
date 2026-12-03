package v1

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ems/backend/internal/authz"
	"github.com/ems/backend/internal/dto"
	"github.com/ems/backend/internal/middleware"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/service"
	"github.com/ems/backend/internal/testdb"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func initTestHandlers(t *testing.T) (*gorm.DB, testdb.Org) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := testdb.Setup(t)
	InitAuth(db)
	InitEquipment(db)
	InitInspection()
	InitRepair()
	InitMaintenance()
	InitSparePart()
	return db, testdb.SeedOrg(t, db)
}

func runHandler(method, path string, body interface{}, user model.User, h gin.HandlerFunc, params ...gin.Param) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, path, &buf)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = params
	c.Set(middleware.ContextKeyUserID, user.ID)
	c.Set(middleware.ContextKeyRole, string(user.Role))
	c.Set(middleware.ContextKeyFactoryID, user.FactoryID)
	h(c)
	return w
}

func TestCurrentUserResolvesBaseIDScope(t *testing.T) {
	db, org1 := initTestHandlers(t)
	f2 := model.Factory{BaseID: org1.Base.ID, Code: "FAC-B2", Name: "Base Factory 2"}
	if err := db.Create(&f2).Error; err != nil {
		t.Fatalf("create f2: %v", err)
	}
	baseID := org1.Base.ID
	sup := model.User{
		Username:     "base_sup",
		PasswordHash: "x",
		Name:         "Base Sup",
		Role:         model.RoleSupervisor,
		BaseID:       &baseID,
		IsActive:     true,
	}
	if err := db.Create(&sup).Error; err != nil {
		t.Fatalf("create base_sup: %v", err)
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Set(middleware.ContextKeyUserID, sup.ID)
	c.Set(middleware.ContextKeyRole, string(sup.Role))

	resolved, ok := currentUser(c)
	if !ok {
		t.Fatal("expected currentUser ok")
	}
	scope := authz.Resolve(resolved)
	if !scope.Allows(org1.Factory.ID) || !scope.Allows(f2.ID) {
		t.Fatalf("expected base supervisor to access both factories (%d, %d), got %+v", org1.Factory.ID, f2.ID, scope)
	}
}

func TestUpdateRepairPreservesCostFieldsAndEnforcesFactoryScope(t *testing.T) {
	db, org1 := initTestHandlers(t)
	org2 := testdb.SeedOrgNamed(t, db, "OTHER_API")

	op1 := testdb.SeedUser(t, db, org1, "op_api1", model.RoleOperator)
	worker1 := testdb.SeedUser(t, db, org1, "w_api1", model.RoleMaintenance)
	worker2 := testdb.SeedUser(t, db, org2, "w_api2", model.RoleMaintenance)
	eng1 := testdb.SeedUser(t, db, org1, "eng_api1", model.RoleEngineer)
	eq1 := testdb.SeedEquipment(t, db, org1, "EQ-API1")

	order, err := repairOrderService.CreateOrder(&service.CreateOrderRequest{
		EquipmentID:      eq1.ID,
		FaultDescription: "broken",
		Priority:         1,
		ReporterID:       op1.ID,
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if _, err := repairOrderService.AssignOrder(order.ID, worker1.ID, eng1.ID); err != nil {
		t.Fatalf("assign: %v", err)
	}
	if err := repairOrderService.StartRepair(order.ID, worker1.ID); err != nil {
		t.Fatalf("start: %v", err)
	}

	// Cross-factory update must be rejected with 403.
	wDenied := runHandler(http.MethodPost, fmt.Sprintf("/repair/orders/%d/update", order.ID), dto.UpdateRepairRequest{
		Solution: "hack",
	}, worker2, UpdateRepair, gin.Param{Key: "id", Value: fmt.Sprintf("%d", order.ID)})
	if wDenied.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-factory UpdateRepair, got %d (%s)", wDenied.Code, wDenied.Body.String())
	}

	// Same-factory update preserves all 4 cost fields.
	wOK := runHandler(http.MethodPost, fmt.Sprintf("/repair/orders/%d/update", order.ID), dto.UpdateRepairRequest{
		Solution:      "replaced motor",
		ActualHours:   2.5,
		SparePartCost: 120.5,
		LaborCost:     300.0,
		OtherCost:     25.0,
		DowntimeLoss:  500.0,
		NextStatus:    "testing",
	}, worker1, UpdateRepair, gin.Param{Key: "id", Value: fmt.Sprintf("%d", order.ID)})
	if wOK.Code != http.StatusOK {
		t.Fatalf("expected 200 from UpdateRepair, got %d (%s)", wOK.Code, wOK.Body.String())
	}

	var cost model.RepairCostDetail
	if err := db.Where("order_id = ?", order.ID).First(&cost).Error; err != nil {
		t.Fatalf("load cost detail: %v", err)
	}
	if cost.SparePartCost != 120.5 || cost.LaborCost != 300.0 || cost.OtherCost != 25.0 || cost.DowntimeLoss != 500.0 {
		t.Fatalf("cost fields were not preserved: %+v", cost)
	}
}

func TestSparePartHandlers_AuthzAndRoleEnforcement(t *testing.T) {
	db, org1 := initTestHandlers(t)
	org2 := testdb.SeedOrgNamed(t, db, "SP_OTHER")

	op1 := testdb.SeedUser(t, db, org1, "op_sp", model.RoleOperator)
	eng1 := testdb.SeedUser(t, db, org1, "eng_sp1", model.RoleEngineer)
	eng2 := testdb.SeedUser(t, db, org2, "eng_sp2", model.RoleEngineer)

	part := model.SparePart{Code: "SP-HTTP-1", Name: "Sensor", SafetyStock: 2}
	if err := db.Create(&part).Error; err != nil {
		t.Fatalf("create part: %v", err)
	}
	if err := sparePartService.StockIn(part.ID, org1.Factory.ID, 10, "init", eng1.ID); err != nil {
		t.Fatalf("stock in: %v", err)
	}
	tr, err := sparePartFlowService.CreateTransfer(org1.Factory.ID, org2.Factory.ID, part.ID, 3, eng1.ID)
	if err != nil {
		t.Fatalf("create transfer: %v", err)
	}

	// Operator cannot stock-out or record consumption.
	wOp := runHandler(http.MethodPost, "/spareparts/stock-out", dto.StockOutRequest{
		SparePartID: part.ID, FactoryID: org1.Factory.ID, Quantity: 1,
	}, op1, StockOut)
	if wOp.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for operator StockOut, got %d", wOp.Code)
	}
	wOpCons := runHandler(http.MethodPost, "/spareparts/consumptions", dto.CreateConsumptionRequest{
		FactoryID: org1.Factory.ID, SparePartID: part.ID, Quantity: 1,
	}, op1, CreateConsumption)
	if wOpCons.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for operator CreateConsumption, got %d", wOpCons.Code)
	}

	// Source-factory engineer cannot receive transfer destined for org2.
	wWrongFac := runHandler(http.MethodPost, fmt.Sprintf("/spareparts/transfers/%d/receive", tr.ID), nil,
		eng1, ReceiveTransfer, gin.Param{Key: "id", Value: fmt.Sprintf("%d", tr.ID)})
	if wWrongFac.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when non-destination factory receives transfer, got %d (%s)", wWrongFac.Code, wWrongFac.Body.String())
	}

	// Destination-factory engineer can receive transfer.
	wRightFac := runHandler(http.MethodPost, fmt.Sprintf("/spareparts/transfers/%d/receive", tr.ID), nil,
		eng2, ReceiveTransfer, gin.Param{Key: "id", Value: fmt.Sprintf("%d", tr.ID)})
	if wRightFac.Code != http.StatusOK {
		t.Fatalf("expected 200 when destination factory receives transfer, got %d (%s)", wRightFac.Code, wRightFac.Body.String())
	}
}

func TestLifecycleHandlers_DualFactoryTransferAuthz(t *testing.T) {
	db, org1 := initTestHandlers(t)
	org2 := testdb.SeedOrgNamed(t, db, "LC_DEST")

	eng1 := testdb.SeedUser(t, db, org1, "eng_lc1", model.RoleEngineer)
	sup1 := testdb.SeedUser(t, db, org1, "sup_lc1", model.RoleSupervisor)
	admin := testdb.SeedUser(t, db, org1, "admin_lc_api", model.RoleAdmin)
	eq1 := testdb.SeedEquipment(t, db, org1, "EQ-LC-API")

	// Source-factory engineer can initiate cross-factory transfer request.
	wCreate := runHandler(http.MethodPost, "/equipment/lifecycle-orders", map[string]interface{}{
		"equipment_id":   eq1.ID,
		"order_type":     "transfer",
		"to_workshop_id": org2.Workshop.ID,
		"reason":         "rebalance",
	}, eng1, CreateLifecycleOrder)
	if wCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating transfer order, got %d (%s)", wCreate.Code, wCreate.Body.String())
	}
	var created model.EquipmentLifecycleOrder
	_ = json.Unmarshal(wCreate.Body.Bytes(), &created)

	// Single-factory supervisor lacks destination factory access -> 403.
	wSupDenied := runHandler(http.MethodPost, fmt.Sprintf("/equipment/lifecycle-orders/%d/approve", created.ID), nil,
		sup1, ApproveLifecycleOrder, gin.Param{Key: "id", Value: fmt.Sprintf("%d", created.ID)})
	if wSupDenied.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when single-factory supervisor approves cross-factory transfer, got %d (%s)", wSupDenied.Code, wSupDenied.Body.String())
	}

	// Admin has global access -> 200.
	wAdminOK := runHandler(http.MethodPost, fmt.Sprintf("/equipment/lifecycle-orders/%d/approve", created.ID), nil,
		admin, ApproveLifecycleOrder, gin.Param{Key: "id", Value: fmt.Sprintf("%d", created.ID)})
	if wAdminOK.Code != http.StatusOK {
		t.Fatalf("expected 200 when admin approves cross-factory transfer, got %d (%s)", wAdminOK.Code, wAdminOK.Body.String())
	}
}

func TestGenerateInspectionTasksHandler(t *testing.T) {
	db, org1 := initTestHandlers(t)
	org2 := testdb.SeedOrgNamed(t, db, "INSP_OTHER")
	eng1 := testdb.SeedUser(t, db, org1, "eng_insp", model.RoleEngineer)
	eq1 := testdb.SeedEquipment(t, db, org1, "EQ-INSP-1")
	eq2 := testdb.SeedEquipment(t, db, org2, "EQ-INSP-2")

	tpl := model.InspectionTemplate{EquipmentTypeID: eq1.TypeID, Name: "HTTP Daily"}
	if err := db.Create(&tpl).Error; err != nil {
		t.Fatalf("create tpl: %v", err)
	}

	today := time.Now().Format("2006-01-02")

	// Cross-factory equipment ID must be rejected.
	wDenied := runHandler(http.MethodPost, "/inspection/tasks/generate", dto.GenerateTasksRequest{
		EquipmentIDs: []uint{eq2.ID},
		Date:         today,
	}, eng1, GenerateInspectionTasks)
	if wDenied.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-factory task generation, got %d", wDenied.Code)
	}

	// Own-factory equipment succeeds.
	wOK := runHandler(http.MethodPost, "/inspection/tasks/generate", dto.GenerateTasksRequest{
		EquipmentIDs: []uint{eq1.ID},
		Date:         today,
	}, eng1, GenerateInspectionTasks)
	if wOK.Code != http.StatusOK {
		t.Fatalf("expected 200 generating inspection task, got %d (%s)", wOK.Code, wOK.Body.String())
	}
	var resp dto.GenerateTasksResponse
	_ = json.Unmarshal(wOK.Body.Bytes(), &resp)
	if resp.CreatedCount != 1 {
		t.Fatalf("expected CreatedCount=1, got %d", resp.CreatedCount)
	}
}

func TestFactoryAutoAssignAndOrderSLAExposed(t *testing.T) {
	db, org1 := initTestHandlers(t)
	admin := testdb.SeedUser(t, db, org1, "admin_dto", model.RoleAdmin)
	eq := testdb.SeedEquipment(t, db, org1, "EQ-DTO")

	enabled := true
	wUpd := runHandler(http.MethodPut, fmt.Sprintf("/organization/factories/%d", org1.Factory.ID), dto.FactoryRequest{
		BaseID:            org1.Base.ID,
		Code:              org1.Factory.Code,
		Name:              org1.Factory.Name,
		AutoAssignEnabled: &enabled,
	}, admin, UpdateFactory, gin.Param{Key: "id", Value: fmt.Sprintf("%d", org1.Factory.ID)})
	if wUpd.Code != http.StatusOK {
		t.Fatalf("expected 200 updating factory, got %d (%s)", wUpd.Code, wUpd.Body.String())
	}
	var facResp dto.FactoryResponse
	_ = json.Unmarshal(wUpd.Body.Bytes(), &facResp)
	if !facResp.AutoAssignEnabled {
		t.Fatal("expected AutoAssignEnabled=true in FactoryResponse")
	}

	wOrder := runHandler(http.MethodPost, "/repair/orders", dto.CreateRepairRequest{
		EquipmentID:      eq.ID,
		FaultDescription: "sla fields check",
		Priority:         1,
	}, admin, CreateRepairOrder)
	if wOrder.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating order, got %d (%s)", wOrder.Code, wOrder.Body.String())
	}
	var orderResp dto.RepairOrderResponse
	_ = json.Unmarshal(wOrder.Body.Bytes(), &orderResp)
	if orderResp.ResponseDeadline == nil || orderResp.ResolutionDeadline == nil {
		t.Fatalf("expected SLA deadlines in RepairOrderResponse, got %+v", orderResp)
	}
}
