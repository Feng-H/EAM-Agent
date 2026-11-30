package service

import (
	"errors"
	"fmt"
	"time"

	"github.com/ems/backend/internal/dto"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/repairflow"
	"github.com/ems/backend/internal/repository"
)

// RepairOrderService
type RepairOrderService struct {
	orderRepo *repository.RepairOrderRepository
	logRepo   *repository.RepairLogRepository
	equipRepo *repository.EquipmentRepository
	userRepo  *repository.UserRepository
}

func NewRepairOrderService() *RepairOrderService {
	return &RepairOrderService{
		orderRepo: repository.NewRepairOrderRepository(),
		logRepo:   repository.NewRepairLogRepository(),
		equipRepo: repository.NewEquipmentRepo(),
		userRepo:  repository.NewUserRepository(),
	}
}

// CreateOrderRequest creates a new repair order
type CreateOrderRequest struct {
	EquipmentID      uint
	FaultDescription string
	FaultCode        string
	Photos           []string
	Priority         int
	ReporterID       uint
}

func (s *RepairOrderService) CreateOrder(req *CreateOrderRequest) (*model.RepairOrder, error) {
	// Verify equipment exists
	equipment, err := s.equipRepo.GetByID(req.EquipmentID)
	if err != nil {
		return nil, ErrNotFound
	}

	// Set default priority
	priority := req.Priority
	if priority == 0 {
		priority = 2 // default to medium
	}

	order := &model.RepairOrder{
		EquipmentID:      req.EquipmentID,
		FaultDescription: req.FaultDescription,
		FaultCode:        req.FaultCode,
		Photos:           req.Photos,
		Priority:         priority,
		ReporterID:       req.ReporterID,
		Status:           model.RepairPending,
	}

	if err := s.orderRepo.Create(order); err != nil {
		return nil, err
	}

	// Update equipment status to maintenance
	equipment.Status = "maintenance"
	s.equipRepo.Update(equipment)

	// Create log
	s.createLog(order.ID, req.ReporterID, "created", "创建维修工单")

	return s.orderRepo.GetByID(order.ID)
}

// GetByID returns a repair order by ID
func (s *RepairOrderService) GetByID(id uint) (*model.RepairOrder, error) {
	return s.orderRepo.GetByID(id)
}

// List returns repair orders with filtering
type RepairOrderFilter struct {
	Status     string
	Priority   int
	AssignedTo uint
	DateFrom   time.Time
	DateTo     time.Time
	Page       int
	PageSize   int
}

func (s *RepairOrderService) List(filter *RepairOrderFilter) (*RepairOrderListResult, error) {
	repoFilter := repository.RepairOrderFilter{
		Status:     filter.Status,
		Priority:   filter.Priority,
		AssignedTo: filter.AssignedTo,
		DateFrom:   filter.DateFrom,
		DateTo:     filter.DateTo,
		Page:       filter.Page,
		PageSize:   filter.PageSize,
	}

	orders, total, err := s.orderRepo.List(repoFilter)
	if err != nil {
		return nil, err
	}

	return &RepairOrderListResult{
		Items: orders,
		Total: total,
	}, nil
}

// AssignOrder assigns a repair order to a technician
func (s *RepairOrderService) AssignOrder(orderID uint, assignTo uint, assignedBy uint) (*model.RepairOrder, error) {
	order, err := s.orderRepo.GetByID(orderID)
	if err != nil {
		return nil, ErrNotFound
	}

	if _, err := repairflow.Next(order.Status, model.RepairAssigned); err != nil {
		return nil, err
	}

	// Verify assignee exists
	if _, err := s.userRepo.GetByID(assignTo); err != nil {
		return nil, ErrNotFound
	}

	order.AssignedTo = &assignTo
	tr := repairflow.MustNext(order.Status, model.RepairAssigned)
	repairflow.Apply(order, tr, time.Now())
	if err := s.orderRepo.Update(order); err != nil {
		return nil, err
	}

	// Create log
	s.createLog(orderID, assignedBy, tr.Action, fmt.Sprintf("指派给维修工 #%d", assignTo))

	return s.orderRepo.GetByID(orderID)
}

// AutoAssign automatically assigns pending orders to available technicians
func (s *RepairOrderService) AutoAssign(limit int) (*AutoAssignResult, error) {
	pendingOrders, err := s.orderRepo.GetPendingOrders()
	if err != nil {
		return nil, err
	}

	result := &AutoAssignResult{
		AssignedCount: 0,
		OrderIDs:      []uint{},
	}

	// Simple round-robin assignment based on current workload
	// In production, this should consider skills, location, etc.
	var technicians []uint
	// Get users with maintenance role (simplified)
	// TODO: Query users by role

	for i, order := range pendingOrders {
		if i >= limit {
			break
		}

		if len(technicians) == 0 {
			// No technicians available
			continue
		}

		// Assign to technician with least workload
		assignee := s.findLeastBusyTechnician(technicians)
		if assignee > 0 {
			_, err := s.AssignOrder(order.ID, assignee, 1) // 1 for system
			if err == nil {
				result.AssignedCount++
				result.OrderIDs = append(result.OrderIDs, order.ID)
			}
		}
	}

	return result, nil
}

// StartRepair starts a repair task
func (s *RepairOrderService) StartRepair(orderID uint, userID uint) error {
	order, err := s.orderRepo.GetByID(orderID)
	if err != nil {
		return err
	}

	tr, err := repairflow.Next(order.Status, model.RepairInProgress)
	if err != nil {
		return err
	}

	now := time.Now()
	repairflow.Apply(order, tr, now)

	if err := s.orderRepo.Update(order); err != nil {
		return err
	}

	s.createLog(orderID, userID, tr.Action, tr.Content)

	return nil
}

// UpdateRepair updates repair progress
type UpdateRepairRequest struct {
	Solution      string
	SpareParts    string
	ActualHours   float64
	SparePartCost float64
	LaborCost     float64
	OtherCost     float64
	DowntimeLoss  float64
	Photos        []string
	NextStatus    string // testing, confirmed
}

func (s *RepairOrderService) UpdateRepair(orderID uint, userID uint, req *UpdateRepairRequest) error {
	order, err := s.orderRepo.GetByID(orderID)
	if err != nil {
		return err
	}

	if order.Status != model.RepairInProgress && order.Status != model.RepairTesting {
		return errors.New("order is not in updatable state")
	}

	order.Solution = req.Solution
	if len(req.Photos) > 0 {
		order.Photos = req.Photos
	}

	// Update costs
	cost := &model.RepairCostDetail{
		OrderID:       orderID,
		ActualHours:   req.ActualHours,
		SparePartCost: req.SparePartCost,
		LaborCost:     req.LaborCost,
		OtherCost:     req.OtherCost,
		DowntimeLoss:  req.DowntimeLoss,
	}
	if err := s.orderRepo.UpdateCostDetail(cost); err != nil {
		return err
	}

	// Handle status transition through the workflow module
	var tr *repairflow.Transition
	switch req.NextStatus {
	case "testing":
		t, err := repairflow.Next(order.Status, model.RepairTesting)
		if err != nil {
			return err
		}
		tr = &t
		tr.Content = "等待报修人确认"
	case "confirmed", "completed":
		t, err := repairflow.Next(order.Status, model.RepairConfirmed)
		if err != nil {
			return err
		}
		tr = &t
	}

	if tr != nil {
		repairflow.Apply(order, *tr, time.Now())
	}

	if err := s.orderRepo.Update(order); err != nil {
		return err
	}

	logAction := "updated"
	logContent := ""
	if tr != nil {
		logAction = tr.Action
		logContent = tr.Content
	}
	s.createLog(orderID, userID, logAction, logContent)

	return nil
}

// ConfirmRepair confirms or rejects a completed repair
func (s *RepairOrderService) ConfirmRepair(orderID uint, userID uint, accepted bool, comment string, photos []string) error {
	order, err := s.orderRepo.GetByID(orderID)
	if err != nil {
		return err
	}

	target := model.RepairConfirmed
	if !accepted {
		target = model.RepairInProgress
	}
	tr, err := repairflow.Next(order.Status, target)
	if err != nil {
		return err
	}

	repairflow.Apply(order, tr, time.Now())

	if len(photos) > 0 {
		order.Photos = photos
	}

	if err := s.orderRepo.Update(order); err != nil {
		return err
	}

	if accepted {
		s.createLog(orderID, userID, tr.Action, tr.Content)
	} else {
		s.createLog(orderID, userID, tr.Action, tr.Content+": "+comment)
	}
	return nil
}

// AuditRepair audits a confirmed repair (supervisor/engineer)
func (s *RepairOrderService) AuditRepair(orderID uint, userID uint, req *dto.AuditRepairRequest) error {
	order, err := s.orderRepo.GetByID(orderID)
	if err != nil {
		return err
	}

	// Approval walks the legal route confirmed → audited → closed; a rejection
	// loops back to in_progress. Both go through the workflow module.
	tr, err := repairflow.Next(order.Status, model.RepairAudited)
	if err != nil {
		return err
	}

	if req.Approved {
		closeTr, err := repairflow.Next(model.RepairAudited, model.RepairClosed)
		if err != nil {
			return err
		}
		// 送审: confirmed → audited
		repairflow.Apply(order, tr, time.Now())

		// Update costs from audit
		cost := &model.RepairCostDetail{
			OrderID:       orderID,
			ActualHours:   req.ActualHours,
			SparePartCost: req.SparePartCost,
			LaborCost:     req.LaborCost,
			OtherCost:     req.OtherCost,
			DowntimeLoss:  req.DowntimeLoss,
		}
		if err := s.orderRepo.UpdateCostDetail(cost); err != nil {
			return err
		}

		// 关闭: audited → closed (equipment back to running)
		repairflow.Apply(order, closeTr, time.Now())

		// Update equipment status back to running
		if equipment, err := s.equipRepo.GetByID(order.EquipmentID); err == nil {
			equipment.Status = "running"
			s.equipRepo.Update(equipment)
		}

		s.createLog(orderID, userID, closeTr.Action, closeTr.Content)
	} else {
		// Reject - send back to in_progress
		closeTr, err := repairflow.Next(order.Status, model.RepairInProgress)
		if err != nil {
			return err
		}
		repairflow.Apply(order, closeTr, time.Now())
		s.createLog(orderID, userID, closeTr.Action, closeTr.Content+": "+req.Comment)
	}

	return s.orderRepo.Update(order)
}

// GetStatistics returns repair statistics
func (s *RepairOrderService) GetStatistics() (*RepairStatistics, error) {
	stats, err := s.orderRepo.GetStatistics()
	if err != nil {
		return nil, err
	}

	avgRepairTime, _ := s.orderRepo.GetAvgRepairTime()
	avgResponseTime, _ := s.orderRepo.GetAvgResponseTime()

	return &RepairStatistics{
		TotalOrders:      stats["total"],
		PendingOrders:    stats["pending"],
		InProgressOrders: stats["in_progress"],
		CompletedOrders:  stats["completed"],
		TodayCompleted:   stats["today_completed"],
		TodayCreated:     stats["today_created"],
		AvgRepairTime:    avgRepairTime,
		AvgResponseTime:  avgResponseTime,
	}, nil
}

// GetUserStatistics returns current user's repair statistics
func (s *RepairOrderService) GetUserStatistics(userID uint) (*MyRepairStatistics, error) {
	stats, err := s.orderRepo.GetUserStatistics(userID)
	if err != nil {
		return nil, err
	}

	return &MyRepairStatistics{
		PendingCount:    int(stats["pending"]),
		InProgressCount: int(stats["in_progress"]),
		CompletedCount:  int(stats["completed"]),
		TodayCompleted:  int(stats["today_completed"]),
	}, nil
}

// GetMyTasks returns current user's active repair tasks
func (s *RepairOrderService) GetMyTasks(userID uint) ([]model.RepairOrder, error) {
	return s.orderRepo.GetByAssignee(userID)
}

// Helper functions
func (s *RepairOrderService) createLog(orderID uint, userID uint, action, content string) {
	log := &model.RepairLog{
		OrderID: orderID,
		UserID:  userID,
		Action:  action,
		Content: content,
	}
	s.logRepo.Create(log)
}

func (s *RepairOrderService) findLeastBusyTechnician(technicians []uint) uint {
	// Find technician with least active orders
	minCount := int64(999999)
	var selected uint

	for _, techID := range technicians {
		stats, _ := s.orderRepo.GetUserStatistics(techID)
		activeCount := stats["pending"] + stats["in_progress"]
		if activeCount < minCount {
			minCount = activeCount
			selected = techID
		}
	}

	return selected
}

// Types
type RepairOrderListResult struct {
	Items []model.RepairOrder
	Total int64
}

type RepairStatistics struct {
	TotalOrders      int64
	PendingOrders    int64
	InProgressOrders int64
	CompletedOrders  int64
	TodayCompleted   int64
	TodayCreated     int64
	AvgRepairTime    float64
	AvgResponseTime  float64
}

type MyRepairStatistics struct {
	PendingCount    int
	InProgressCount int
	CompletedCount  int
	TodayCompleted  int
}

type AutoAssignResult struct {
	AssignedCount int
	OrderIDs      []uint
}
