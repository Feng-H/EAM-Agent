package service

import (
	"errors"
	"time"

	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/repository"
)

type LifecycleService struct{}

func NewLifecycleService() *LifecycleService {
	return &LifecycleService{}
}

func (s *LifecycleService) CreateOrder(equipmentID uint, orderType string, toWorkshopID *uint, reason string, requestedBy uint) (*model.EquipmentLifecycleOrder, error) {
	var equip model.Equipment
	if err := repository.DB.Preload("Workshop").First(&equip, equipmentID).Error; err != nil {
		return nil, ErrNotFound
	}
	if equip.Workshop == nil {
		return nil, errors.New("equipment has no workshop")
	}
	switch orderType {
	case "acceptance", "transfer", "mothball", "unseal", "scrap":
	default:
		return nil, errors.New("invalid order_type")
	}
	if orderType == "transfer" && (toWorkshopID == nil || *toWorkshopID == 0) {
		return nil, errors.New("to_workshop_id is required for transfer")
	}

	fromWS := equip.WorkshopID
	order := &model.EquipmentLifecycleOrder{
		EquipmentID:    equipmentID,
		FactoryID:      equip.Workshop.FactoryID,
		OrderType:      orderType,
		FromWorkshopID: &fromWS,
		ToWorkshopID:   toWorkshopID,
		Reason:         reason,
		Status:         "pending",
		RequestedBy:    requestedBy,
	}
	if err := repository.DB.Create(order).Error; err != nil {
		return nil, err
	}
	return order, nil
}

func (s *LifecycleService) ListOrders(scope repository.FactoryScope, status string) ([]model.EquipmentLifecycleOrder, error) {
	q := repository.DB.Preload("Equipment").Model(&model.EquipmentLifecycleOrder{})
	if !scope.IsUnrestricted() {
		if len(scope) == 0 {
			return []model.EquipmentLifecycleOrder{}, nil
		}
		q = q.Where("factory_id IN ?", []uint(scope))
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var items []model.EquipmentLifecycleOrder
	err := q.Order("created_at DESC").Limit(100).Find(&items).Error
	return items, err
}

func (s *LifecycleService) GetOrder(id uint) (*model.EquipmentLifecycleOrder, error) {
	var order model.EquipmentLifecycleOrder
	if err := repository.DB.Preload("Equipment").First(&order, id).Error; err != nil {
		return nil, ErrNotFound
	}
	return &order, nil
}

func (s *LifecycleService) ApproveOrder(id uint, approverID uint) (*model.EquipmentLifecycleOrder, error) {
	order, err := s.GetOrder(id)
	if err != nil {
		return nil, err
	}
	if order.Status != "pending" {
		return nil, errors.New("order already processed")
	}

	var equip model.Equipment
	if err := repository.DB.First(&equip, order.EquipmentID).Error; err != nil {
		return nil, ErrNotFound
	}

	switch order.OrderType {
	case "acceptance", "unseal":
		equip.LifecyclePhase = "in_service"
		equip.Status = "running"
	case "transfer":
		if order.ToWorkshopID != nil && *order.ToWorkshopID > 0 {
			equip.WorkshopID = *order.ToWorkshopID
		}
	case "mothball":
		equip.LifecyclePhase = "mothballed"
		equip.Status = "stopped"
	case "scrap":
		equip.LifecyclePhase = "scrapped"
		equip.Status = "scrapped"
	}

	if err := repository.DB.Save(&equip).Error; err != nil {
		return nil, err
	}

	now := time.Now()
	order.Status = "approved"
	order.ApprovedBy = &approverID
	order.ApprovedAt = &now
	if err := repository.DB.Save(order).Error; err != nil {
		return nil, err
	}
	return order, nil
}

func (s *LifecycleService) RejectOrder(id uint, approverID uint) (*model.EquipmentLifecycleOrder, error) {
	order, err := s.GetOrder(id)
	if err != nil {
		return nil, err
	}
	if order.Status != "pending" {
		return nil, errors.New("order already processed")
	}
	now := time.Now()
	order.Status = "rejected"
	order.ApprovedBy = &approverID
	order.ApprovedAt = &now
	if err := repository.DB.Save(order).Error; err != nil {
		return nil, err
	}
	return order, nil
}
