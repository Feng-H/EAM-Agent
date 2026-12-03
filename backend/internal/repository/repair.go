package repository

import (
	"errors"
	"time"

	"github.com/ems/backend/internal/model"
	"gorm.io/gorm"
)

// RepairOrder Repository
type RepairOrderRepository struct {
	db *gorm.DB
}

func NewRepairOrderRepository() *RepairOrderRepository {
	return &RepairOrderRepository{db: DB}
}

func (r *RepairOrderRepository) Create(order *model.RepairOrder) error {
	return r.db.Create(order).Error
}

func (r *RepairOrderRepository) GetByID(id uint) (*model.RepairOrder, error) {
	var order model.RepairOrder
	err := r.db.Preload("Equipment").Preload("Equipment.Type").Preload("Equipment.Workshop").
		Preload("Reporter").Preload("Assignee").
		Preload("CostDetail").
		First(&order, id).Error
	if err != nil {
		return nil, err
	}
	return &order, nil
}

type RepairOrderFilter struct {
	Status       string
	Priority     int
	AssignedTo   uint
	FactoryID    uint // Filter by factory
	FactoryScope FactoryScope
	DateFrom     time.Time
	DateTo       time.Time
	Page         int
	PageSize     int
}

func (r *RepairOrderRepository) List(filter RepairOrderFilter) ([]model.RepairOrder, int64, error) {
	var orders []model.RepairOrder
	var total int64

	query := r.db.Model(&model.RepairOrder{})

	if filter.FactoryID > 0 || !filter.FactoryScope.IsUnrestricted() {
		query = query.Joins("JOIN equipment ON repair_orders.equipment_id = equipment.id").
			Joins("JOIN workshops ON equipment.workshop_id = workshops.id")
		if filter.FactoryID > 0 {
			query = query.Where("workshops.factory_id = ?", filter.FactoryID)
		}
		if !filter.FactoryScope.IsUnrestricted() {
			if len(filter.FactoryScope) == 0 {
				query = query.Where("1 = 0")
			} else {
				query = query.Where("workshops.factory_id IN ?", []uint(filter.FactoryScope))
			}
		}
	}

	if filter.Status != "" {
		query = query.Where("repair_orders.status = ?", filter.Status)
	}
	if filter.Priority > 0 {
		query = query.Where("repair_orders.priority = ?", filter.Priority)
	}
	if filter.AssignedTo > 0 {
		query = query.Where("repair_orders.assigned_to = ?", filter.AssignedTo)
	}
	if !filter.DateFrom.IsZero() {
		query = query.Where("repair_orders.created_at >= ?", filter.DateFrom)
	}
	if !filter.DateTo.IsZero() {
		query = query.Where("repair_orders.created_at <= ?", filter.DateTo)
	}

	// Count total
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	// Pagination
	offset := (filter.Page - 1) * filter.PageSize
	err := query.Preload("Equipment").Preload("Equipment.Type").
		Preload("Reporter").Preload("Assignee").
		Preload("CostDetail").
		Order("repair_orders.priority ASC, repair_orders.created_at DESC").
		Offset(offset).Limit(filter.PageSize).Find(&orders).Error

	return orders, total, err
}

func (r *RepairOrderRepository) Update(order *model.RepairOrder) error {
	return r.db.Save(order).Error
}

func (r *RepairOrderRepository) UpdateCostDetail(cost *model.RepairCostDetail) error {
	if cost.OrderID == 0 {
		return errors.New("OrderID is required")
	}
	var existing model.RepairCostDetail
	err := r.db.Where("order_id = ?", cost.OrderID).First(&existing).Error
	if err == nil {
		cost.ID = existing.ID
		return r.db.Save(cost).Error
	}
	return r.db.Create(cost).Error
}

func (r *RepairOrderRepository) Delete(id uint) error {
	return r.db.Delete(&model.RepairOrder{}, id).Error
}

// Get by equipment ID
func (r *RepairOrderRepository) GetByEquipmentID(equipmentID uint, limit int) ([]model.RepairOrder, error) {
	var orders []model.RepairOrder
	err := r.db.Where("equipment_id = ?", equipmentID).
		Order("created_at DESC").
		Limit(limit).
		Find(&orders).Error
	return orders, err
}

// Get pending orders for assignment
func (r *RepairOrderRepository) GetPendingOrders() ([]model.RepairOrder, error) {
	var orders []model.RepairOrder
	err := r.db.Where("status = ?", "pending").
		Preload("Equipment").Preload("Equipment.Type").
		Preload("Reporter").
		Order("priority ASC, created_at ASC").
		Find(&orders).Error
	return orders, err
}

// Get orders by assignee
func (r *RepairOrderRepository) GetByAssignee(assigneeID uint) ([]model.RepairOrder, error) {
	var orders []model.RepairOrder
	err := r.db.Where("assigned_to = ? AND status IN ?", assigneeID, []string{"assigned", "in_progress", "testing"}).
		Preload("Equipment").
		Order("priority ASC, created_at ASC").
		Find(&orders).Error
	return orders, err
}

func (r *RepairOrderRepository) scopedOrders(scope FactoryScope) *gorm.DB {
	q := r.db.Model(&model.RepairOrder{})
	if !scope.IsUnrestricted() {
		q = q.Joins("JOIN equipment ON repair_orders.equipment_id = equipment.id").
			Joins("JOIN workshops ON equipment.workshop_id = workshops.id")
		if len(scope) == 0 {
			q = q.Where("1 = 0")
		} else {
			q = q.Where("workshops.factory_id IN ?", []uint(scope))
		}
	}
	return q
}

// Get statistics
func (r *RepairOrderRepository) GetStatistics(scope FactoryScope) (map[string]int64, error) {
	stats := make(map[string]int64)

	var total, pending, inProgress, completed, todayCompleted, todayCreated int64
	r.scopedOrders(scope).Count(&total)
	r.scopedOrders(scope).Where("repair_orders.status = ?", "pending").Count(&pending)
	r.scopedOrders(scope).Where("repair_orders.status IN ?", []string{"assigned", "in_progress", "testing"}).Count(&inProgress)
	r.scopedOrders(scope).Where("repair_orders.status = ?", "closed").Count(&completed)

	// Today completed
	today := time.Now().Format("2006-01-02")
	r.scopedOrders(scope).
		Where("repair_orders.status = ? AND DATE(repair_orders.closed_at) = ?", "closed", today).
		Count(&todayCompleted)

	// Today created
	r.scopedOrders(scope).
		Where("DATE(repair_orders.created_at) = ?", today).
		Count(&todayCreated)

	stats["total"] = total
	stats["pending"] = pending
	stats["in_progress"] = inProgress
	stats["completed"] = completed
	stats["today_completed"] = todayCompleted
	stats["today_created"] = todayCreated

	return stats, nil
}

// Get user statistics
func (r *RepairOrderRepository) GetUserStatistics(userID uint) (map[string]int64, error) {
	stats := make(map[string]int64)

	var pending, inProgress, completed, todayCompleted int64
	// Assigned pending
	r.db.Model(&model.RepairOrder{}).
		Where("assigned_to = ? AND status = ?", userID, "assigned").
		Count(&pending)

	// In progress
	r.db.Model(&model.RepairOrder{}).
		Where("assigned_to = ? AND status IN ?", userID, []string{"in_progress", "testing"}).
		Count(&inProgress)

	// Completed
	r.db.Model(&model.RepairOrder{}).
		Where("assigned_to = ? AND status = ?", userID, "closed").
		Count(&completed)

	// Today completed
	today := time.Now().Format("2006-01-02")
	r.db.Model(&model.RepairOrder{}).
		Where("assigned_to = ? AND status = ? AND DATE(closed_at) = ?", userID, "closed", today).
		Count(&todayCompleted)

	stats["pending"] = pending
	stats["in_progress"] = inProgress
	stats["completed"] = completed
	stats["today_completed"] = todayCompleted

	return stats, nil
}

// Calculate average repair time (in hours)
func (r *RepairOrderRepository) GetAvgRepairTime(scope FactoryScope) (float64, error) {
	var avgHours float64
	err := r.scopedOrders(scope).
		Select("COALESCE(AVG(EXTRACT(EPOCH FROM (repair_orders.closed_at - repair_orders.created_at)) / 3600), 0)").
		Where("repair_orders.status = ? AND repair_orders.closed_at IS NOT NULL", "closed").
		Scan(&avgHours).Error
	return avgHours, err
}

// Calculate average response time (in minutes) from created to started
func (r *RepairOrderRepository) GetAvgResponseTime(scope FactoryScope) (float64, error) {
	var avgMinutes float64
	err := r.scopedOrders(scope).
		Select("COALESCE(AVG(EXTRACT(EPOCH FROM (repair_orders.started_at - repair_orders.created_at)) / 60), 0)").
		Where("repair_orders.started_at IS NOT NULL").
		Scan(&avgMinutes).Error
	return avgMinutes, err
}

func (r *RepairOrderRepository) GetStatisticsByEquipmentID(equipmentID uint) (map[string]interface{}, error) {
	var repairCount int64
	var totalDowntime float64

	// Count completed repairs
	r.db.Model(&model.RepairOrder{}).
		Where("equipment_id = ? AND status IN ?", equipmentID, []string{"audited", "closed"}).
		Count(&repairCount)

	// Sum downtime (using PostgreSQL interval extraction)
	r.db.Model(&model.RepairOrder{}).
		Select("COALESCE(SUM(EXTRACT(EPOCH FROM (completed_at - started_at)) / 3600), 0)").
		Where("equipment_id = ? AND started_at IS NOT NULL AND completed_at IS NOT NULL", equipmentID).
		Scan(&totalDowntime)

	mttr := 0.0
	if repairCount > 0 { mttr = totalDowntime / float64(repairCount) }

	return map[string]interface{}{
		"repair_count":   repairCount,
		"total_downtime": totalDowntime,
		"mttr":           mttr,
	}, nil
}

func (r *RepairOrderRepository) GetCostByEquipmentID(equipmentID uint) (map[string]interface{}, error) {
	var sparePartCost, laborCost, otherCost, downtimeLoss float64

	// Join with RepairCostDetail
	r.db.Table("repair_cost_details").
		Select("COALESCE(SUM(spare_part_cost), 0), COALESCE(SUM(labor_cost), 0), COALESCE(SUM(other_cost), 0), COALESCE(SUM(downtime_loss), 0)").
		Joins("JOIN repair_orders ON repair_orders.id = repair_cost_details.order_id").
		Where("repair_orders.equipment_id = ?", equipmentID).
		Row().Scan(&sparePartCost, &laborCost, &otherCost, &downtimeLoss)

	return map[string]interface{}{
		"total_cost":      sparePartCost + laborCost + otherCost + downtimeLoss,
		"spare_part_cost": sparePartCost,
		"labor_cost":      laborCost,
		"other_cost":      otherCost,
		"downtime_loss":   downtimeLoss,
	}, nil
}

// RepairLog Repository
type RepairLogRepository struct {
	db *gorm.DB
}

func NewRepairLogRepository() *RepairLogRepository {
	return &RepairLogRepository{db: DB}
}

func (r *RepairLogRepository) Create(log *model.RepairLog) error {
	return r.db.Create(log).Error
}

func (r *RepairLogRepository) GetByOrderID(orderID uint) ([]model.RepairLog, error) {
	var logs []model.RepairLog
	err := r.db.Where("order_id = ?", orderID).
		Preload("User").
		Order("created_at ASC").
		Find(&logs).Error
	return logs, err
}
