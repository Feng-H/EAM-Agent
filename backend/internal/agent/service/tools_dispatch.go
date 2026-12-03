package service

import (
	"fmt"
	"strings"
	"time"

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

func (s *AgentService) handleReportRepair(user model.User, args map[string]interface{}) (interface{}, error) {
	var equipID uint
	if v, ok := args["equipment_id"].(float64); ok {
		equipID = uint(v)
	} else if v, ok := args["equipment_id"].(int); ok {
		equipID = uint(v)
	}
	desc, _ := args["fault_description"].(string)
	priority := 2
	if p, ok := args["priority"].(float64); ok {
		priority = int(p)
	}

	db := database.GetDB()
	var equipment model.Equipment
	if err := db.Joins("JOIN workshops ON workshops.id = equipment.workshop_id").First(&equipment, equipID).Error; err != nil {
		return nil, fmt.Errorf("equipment not found")
	}
	{
		var workshop model.Workshop
		db.First(&workshop, equipment.WorkshopID)
		if !authz.CanAccessFactory(user, workshop.FactoryID) {
			return nil, fmt.Errorf("permission denied: equipment belongs to another factory")
		}
	}

	order := model.RepairOrder{
		EquipmentID: equipID, FaultDescription: desc, Priority: priority,
		Status: model.RepairPending, ReporterID: user.ID,
	}
	if err := db.Create(&order).Error; err != nil {
		return nil, err
	}
	db.Model(&model.Equipment{}).Where("id = ?", equipID).Update("status", "maintenance")
	db.Create(&model.RepairLog{
		OrderID: order.ID,
		UserID:  user.ID,
		Action:  "created",
		Content: "创建维修工单",
	})
	return fmt.Sprintf("Repair order #%d created successfully", order.ID), nil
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

func (s *AgentService) handleUpdateRepairProgress(user model.User, args map[string]interface{}) (interface{}, error) {
	var orderID uint
	if v, ok := args["order_id"].(float64); ok {
		orderID = uint(v)
	} else if v, ok := args["order_id"].(int); ok {
		orderID = uint(v)
	}
	note, _ := args["progress_note"].(string)
	if orderID == 0 || strings.TrimSpace(note) == "" {
		return nil, fmt.Errorf("order_id and progress_note are required")
	}

	db := database.GetDB()
	var order model.RepairOrder
	if err := db.Preload("Equipment.Workshop").First(&order, orderID).Error; err != nil {
		return nil, fmt.Errorf("repair order #%d not found", orderID)
	}

	if order.Equipment == nil || order.Equipment.Workshop == nil || !authz.CanAccessFactory(user, order.Equipment.Workshop.FactoryID) {
		return nil, fmt.Errorf("permission denied: repair order belongs to another factory")
	}

	logEntry := model.RepairLog{
		OrderID: orderID,
		UserID:  user.ID,
		Action:  "agent_progress_update",
		Content: note,
	}
	if err := db.Create(&logEntry).Error; err != nil {
		return nil, fmt.Errorf("failed to append repair log: %w", err)
	}

	if order.Status == model.RepairAssigned {
		tr := repairflow.MustNext(order.Status, model.RepairInProgress)
		repairflow.Apply(&order, tr, time.Now())
		if err := db.Save(&order).Error; err != nil {
			return nil, fmt.Errorf("failed to advance repair order status: %w", err)
		}
	}

	return fmt.Sprintf("Progress note recorded on repair order #%d successfully", orderID), nil
}

func (s *AgentService) handleCloseRepairOrder(user model.User, args map[string]interface{}) (interface{}, error) {
	var orderID uint
	if v, ok := args["order_id"].(float64); ok {
		orderID = uint(v)
	} else if v, ok := args["order_id"].(int); ok {
		orderID = uint(v)
	}
	solution, _ := args["solution"].(string)
	faultReason, _ := args["fault_reason"].(string)
	if orderID == 0 || strings.TrimSpace(solution) == "" {
		return nil, fmt.Errorf("order_id and solution are required")
	}

	db := database.GetDB()
	var order model.RepairOrder
	if err := db.Preload("Equipment.Workshop").First(&order, orderID).Error; err != nil {
		return nil, fmt.Errorf("repair order #%d not found", orderID)
	}

	if order.Equipment == nil || order.Equipment.Workshop == nil || !authz.CanAccessFactory(user, order.Equipment.Workshop.FactoryID) {
		return nil, fmt.Errorf("permission denied: repair order belongs to another factory")
	}

	// Close through the workflow module: the agent must not skip
	// testing -> confirmed -> audited, and equipment status must return to
	// running like any other close. Illegal from the current state -> error.
	tr, err := repairflow.Next(order.Status, model.RepairClosed)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	repairflow.Apply(&order, tr, now)
	order.Solution = solution
	if faultReason != "" {
		order.FaultCode = faultReason
	}

	if err := db.Save(&order).Error; err != nil {
		return nil, fmt.Errorf("failed to update order: %w", err)
	}
	if tr.EquipmentBackToRunning {
		db.Model(&model.Equipment{}).Where("id = ?", order.EquipmentID).Update("status", "running")
	}

	db.Create(&model.RepairLog{
		OrderID: orderID,
		UserID:  user.ID,
		Action:  tr.Action,
		Content: fmt.Sprintf("%s (Closed by Agent: %s)", tr.Content, solution),
	})

	return fmt.Sprintf("Repair order #%d closed successfully", orderID), nil
}
