package service

import (
	"fmt"
	"strings"

	"github.com/ems/backend/internal/agent/dto"
	"github.com/ems/backend/internal/authz"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/repairflow"
	internalRepo "github.com/ems/backend/internal/repository"
	"github.com/ems/backend/pkg/database"
)

func (s *AgentService) handleSQLDataAnalyst(user model.User, args map[string]interface{}) (interface{}, error) {
	query, ok := args["sql_query"].(string)
	if !ok {
		return nil, fmt.Errorf("missing sql_query argument")
	}
	return s.sqlAnalystTool.ExecuteQuery(query, user)
}

func (s *AgentService) handleSearchEquipment(user model.User, args map[string]interface{}) (interface{}, error) {
	keyword, _ := args["keyword"].(string)
	db := database.GetDB()
	var equipments []model.Equipment
	query := db.Preload("Workshop").Preload("Workshop.Factory")
	if ids := authz.FactoryIDs(user); ids != nil {
		query = query.Joins("JOIN workshops ON equipment.workshop_id = workshops.id").
			Where("workshops.factory_id IN ?", ids)
	}
	err := query.Where("equipment.name ILIKE ? OR equipment.code ILIKE ?", "%"+keyword+"%", "%"+keyword+"%").
		Limit(10).Find(&equipments).Error
	return equipments, err
}

func (s *AgentService) handleGetEquipmentHealth(user model.User, args map[string]interface{}) (interface{}, error) {
	var id uint
	if v, ok := args["equipment_id"].(float64); ok {
		id = uint(v)
	} else if v, ok := args["equipment_id"].(int); ok {
		id = uint(v)
	}
	return s.GetEquipmentPrediction(id, user)
}

func (s *AgentService) handleGetSparePartInventory(user model.User, args map[string]interface{}) (interface{}, error) {
	var partID uint
	if v, ok := args["spare_part_id"].(float64); ok {
		partID = uint(v)
	} else if v, ok := args["spare_part_id"].(int); ok {
		partID = uint(v)
	}

	db := database.GetDB()
	var inventories []model.SparePartInventory
	query := db.Preload("Factory").Preload("SparePart").Where("spare_part_id = ?", partID)
	if ids := authz.FactoryIDs(user); ids != nil {
		query = query.Where("factory_id IN ?", ids)
	} else if fid, ok := args["factory_id"]; ok {
		query = query.Where("factory_id = ?", fid)
	}
	err := query.Find(&inventories).Error
	return inventories, err
}

func parseUintArg(args map[string]interface{}, key string) uint {
	if v, ok := args[key].(float64); ok && v > 0 {
		return uint(v)
	}
	if v, ok := args[key].(int); ok && v > 0 {
		return uint(v)
	}
	return 0
}

func (s *AgentService) handleReportRepair(user model.User, args map[string]interface{}) (interface{}, error) {
	equipID := parseUintArg(args, "equipment_id")
	desc, _ := args["fault_description"].(string)
	if equipID == 0 || strings.TrimSpace(desc) == "" {
		return nil, fmt.Errorf("equipment_id and fault_description are required")
	}
	priority := 2
	if p, ok := args["priority"].(float64); ok && p > 0 {
		priority = int(p)
	}

	db := agentDB()
	var equipment model.Equipment
	if err := db.Preload("Workshop").First(&equipment, equipID).Error; err != nil {
		return nil, fmt.Errorf("equipment not found")
	}
	if equipment.Workshop == nil || !authz.CanAccessFactory(user, equipment.Workshop.FactoryID) {
		return nil, fmt.Errorf("permission denied: equipment belongs to another factory")
	}
	if equipment.LifecyclePhase == "mothballed" || equipment.LifecyclePhase == "scrapped" || equipment.Status == "scrapped" {
		return nil, fmt.Errorf("equipment is mothballed or scrapped")
	}
	if defaultReportRepairCreator == nil {
		return nil, fmt.Errorf("report repair creator not configured")
	}

	order, err := defaultReportRepairCreator(equipID, desc, priority, user.ID)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"order_id":            order.ID,
		"status":              order.Status,
		"response_deadline":   order.ResponseDeadline,
		"resolution_deadline": order.ResolutionDeadline,
		"message":             fmt.Sprintf("Repair order #%d created successfully", order.ID),
	}, nil
}

func (s *AgentService) handleGetEquipmentFinancials(user model.User, args map[string]interface{}) (interface{}, error) {
	var id uint
	if v, ok := args["equipment_id"].(float64); ok {
		id = uint(v)
	} else if v, ok := args["equipment_id"].(int); ok {
		id = uint(v)
	}

	repo := internalRepo.NewEquipmentRepo()
	equipment, err := repo.GetByID(id)
	if err != nil {
		return nil, fmt.Errorf("equipment not found")
	}

	// Permission check
	if equipment.Workshop == nil || !authz.CanAccessFactory(user, equipment.Workshop.FactoryID) {
		return nil, fmt.Errorf("permission denied")
	}

	return map[string]interface{}{
		"purchase_price":     equipment.PurchasePrice,
		"scrap_value":        equipment.ScrapValue,
		"hourly_loss":        equipment.HourlyLoss,
		"purchase_date":      equipment.PurchaseDate,
		"service_life_years": equipment.ServiceLifeYears,
	}, nil
}

func (s *AgentService) handleGetRepairCosts(user model.User, args map[string]interface{}) (interface{}, error) {
	var id uint
	if v, ok := args["equipment_id"].(float64); ok {
		id = uint(v)
	} else if v, ok := args["equipment_id"].(int); ok {
		id = uint(v)
	}
	return s.repairTool.GetCostByEquipmentID(id, user)
}

func (s *AgentService) handleGetEquipmentProfile(user model.User, args map[string]interface{}) (interface{}, error) {
	var id uint
	if v, ok := args["equipment_id"].(float64); ok {
		id = uint(v)
	} else if v, ok := args["equipment_id"].(int); ok {
		id = uint(v)
	}
	return s.retrievalTool.GetEquipmentProfile(id, user)
}

func (s *AgentService) handleGetFailureStats(user model.User, args map[string]interface{}) (interface{}, error) {
	var id uint
	if v, ok := args["equipment_id"].(float64); ok {
		id = uint(v)
	} else if v, ok := args["equipment_id"].(int); ok {
		id = uint(v)
	}
	return s.repairTool.GetFailureStats(id, user)
}

func (s *AgentService) handleGetMaintenanceCompliance(user model.User, args map[string]interface{}) (interface{}, error) {
	var id uint
	if v, ok := args["equipment_id"].(float64); ok {
		id = uint(v)
	} else if v, ok := args["equipment_id"].(int); ok {
		id = uint(v)
	}
	return s.maintenanceTool.GetMaintenanceCompliance(id, user)
}

func (s *AgentService) handleGetFailureDistribution(user model.User, args map[string]interface{}) (interface{}, error) {
	var typeID uint
	if v, ok := args["equipment_type_id"].(float64); ok {
		typeID = uint(v)
	} else if v, ok := args["equipment_type_id"].(int); ok {
		typeID = uint(v)
	}
	if typeID == 0 {
		typeID = 12
	} // Default for now to match old behavior
	auditReq := &dto.RepairAuditRequest{EquipmentTypeID: typeID}
	return s.repairAuditAnalyzer.Analyze(auditReq, user)
}

func (s *AgentService) handleSearchManualKnowledge(user model.User, args map[string]interface{}) (interface{}, error) {
	query, _ := args["query"].(string)
	return s.retrievalTool.SearchManualKnowledge(query, nil, user)
}

func (s *AgentService) handlePredictRUL(user model.User, args map[string]interface{}) (interface{}, error) {
	var id uint
	if v, ok := args["equipment_id"].(float64); ok {
		id = uint(v)
	} else if v, ok := args["equipment_id"].(int); ok {
		id = uint(v)
	}
	return s.predictiveAnalyzer.PredictRUL(id, user)
}

func (s *AgentService) handleDetectSymptoms(user model.User, args map[string]interface{}) (interface{}, error) {
	var id uint
	if v, ok := args["equipment_id"].(float64); ok {
		id = uint(v)
	} else if v, ok := args["equipment_id"].(int); ok {
		id = uint(v)
	}
	return s.predictiveAnalyzer.DetectSymptoms(id, user)
}

func (s *AgentService) handleGetTCOAnalysis(user model.User, args map[string]interface{}) (interface{}, error) {
	var id uint
	if v, ok := args["equipment_id"].(float64); ok {
		id = uint(v)
	} else if v, ok := args["equipment_id"].(int); ok {
		id = uint(v)
	}
	return s.predictiveAnalyzer.CalculateTCO(id, user)
}

func (s *AgentService) handleEvaluateRetirement(user model.User, args map[string]interface{}) (interface{}, error) {
	var id uint
	if v, ok := args["equipment_id"].(float64); ok {
		id = uint(v)
	} else if v, ok := args["equipment_id"].(int); ok {
		id = uint(v)
	}
	return s.predictiveAnalyzer.EvaluateRetirement(id, user)
}

func (s *AgentService) handleAssignRepair(user model.User, args map[string]interface{}) (interface{}, error) {
	orderID := parseUintArg(args, "order_id")
	assignTo := parseUintArg(args, "assign_to")
	if orderID == 0 || assignTo == 0 {
		return nil, fmt.Errorf("order_id and assign_to are required")
	}

	db := agentDB()
	var order model.RepairOrder
	if err := db.Preload("Equipment.Workshop").First(&order, orderID).Error; err != nil {
		return nil, fmt.Errorf("repair order #%d not found", orderID)
	}
	if order.Equipment == nil || order.Equipment.Workshop == nil || !authz.CanAccessFactory(user, order.Equipment.Workshop.FactoryID) {
		return nil, fmt.Errorf("permission denied: repair order belongs to another factory")
	}
	if _, err := repairflow.Next(order.Status, model.RepairAssigned); err != nil {
		return nil, err
	}

	proposal, err := s.CreateProposal(
		user,
		order.Equipment.Workshop.FactoryID,
		"assign_repair",
		fmt.Sprintf("指派维修工单 #%d", orderID),
		fmt.Sprintf("拟将工单 #%d 指派给维修工 #%d，等待授权人员确认。", orderID, assignTo),
		map[string]interface{}{"order_id": orderID, "assign_to": assignTo},
		[]string{fmt.Sprintf("repair_order:%d", orderID)},
		"",
	)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"status":      "pending_confirmation",
		"proposal_id": proposal.ID,
		"action_type": proposal.ActionType,
		"expires_at":  proposal.ExpiresAt,
		"message":     fmt.Sprintf("Proposal #%d created for assigning repair order #%d; awaiting confirmation.", proposal.ID, orderID),
	}, nil
}

func (s *AgentService) handleUpdateRepairProgress(user model.User, args map[string]interface{}) (interface{}, error) {
	orderID := parseUintArg(args, "order_id")
	note, _ := args["progress_note"].(string)
	if orderID == 0 || strings.TrimSpace(note) == "" {
		return nil, fmt.Errorf("order_id and progress_note are required")
	}

	db := agentDB()
	var order model.RepairOrder
	if err := db.Preload("Equipment.Workshop").First(&order, orderID).Error; err != nil {
		return nil, fmt.Errorf("repair order #%d not found", orderID)
	}
	if order.Equipment == nil || order.Equipment.Workshop == nil || !authz.CanAccessFactory(user, order.Equipment.Workshop.FactoryID) {
		return nil, fmt.Errorf("permission denied: repair order belongs to another factory")
	}

	proposal, err := s.CreateProposal(
		user,
		order.Equipment.Workshop.FactoryID,
		"update_repair_progress",
		fmt.Sprintf("更新维修工单 #%d 进度", orderID),
		note,
		map[string]interface{}{"order_id": orderID, "progress_note": note},
		[]string{fmt.Sprintf("repair_order:%d", orderID)},
		"",
	)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"status":      "pending_confirmation",
		"proposal_id": proposal.ID,
		"action_type": proposal.ActionType,
		"expires_at":  proposal.ExpiresAt,
		"message":     fmt.Sprintf("Proposal #%d created for updating repair order #%d progress; awaiting confirmation.", proposal.ID, orderID),
	}, nil
}

func (s *AgentService) handleCloseRepairOrder(user model.User, args map[string]interface{}) (interface{}, error) {
	orderID := parseUintArg(args, "order_id")
	solution, _ := args["solution"].(string)
	faultReason, _ := args["fault_reason"].(string)
	if orderID == 0 || strings.TrimSpace(solution) == "" {
		return nil, fmt.Errorf("order_id and solution are required")
	}

	db := agentDB()
	var order model.RepairOrder
	if err := db.Preload("Equipment.Workshop").First(&order, orderID).Error; err != nil {
		return nil, fmt.Errorf("repair order #%d not found", orderID)
	}
	if order.Equipment == nil || order.Equipment.Workshop == nil || !authz.CanAccessFactory(user, order.Equipment.Workshop.FactoryID) {
		return nil, fmt.Errorf("permission denied: repair order belongs to another factory")
	}
	if order.Status != model.RepairConfirmed {
		if _, err := repairflow.Next(order.Status, model.RepairClosed); err != nil {
			return nil, err
		}
	}

	proposal, err := s.CreateProposal(
		user,
		order.Equipment.Workshop.FactoryID,
		"close_repair_order",
		fmt.Sprintf("审核关闭维修工单 #%d", orderID),
		fmt.Sprintf("拟关闭工单 #%d，解决方案：%s", orderID, solution),
		map[string]interface{}{"order_id": orderID, "solution": solution, "fault_reason": faultReason},
		[]string{fmt.Sprintf("repair_order:%d", orderID)},
		"",
	)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"status":      "pending_confirmation",
		"proposal_id": proposal.ID,
		"action_type": proposal.ActionType,
		"expires_at":  proposal.ExpiresAt,
		"message":     fmt.Sprintf("Proposal #%d created for closing repair order #%d; awaiting confirmation.", proposal.ID, orderID),
	}, nil
}
