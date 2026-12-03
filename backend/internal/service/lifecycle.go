package service

import (
	"errors"
	"time"

	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/repository"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type LifecycleService struct{}

func NewLifecycleService() *LifecycleService {
	return &LifecycleService{}
}

func validateLifecycleTransition(equip *model.Equipment, orderType string, toWorkshopID *uint) error {
	phase := equip.LifecyclePhase
	if phase == "" {
		phase = "in_service"
	}
	if phase == "scrapped" || equip.Status == "scrapped" {
		return errors.New("scrapped equipment cannot undergo lifecycle changes")
	}

	switch orderType {
	case "acceptance":
		if phase != "commissioning" {
			return errors.New("acceptance order requires equipment in commissioning phase")
		}
	case "mothball":
		if phase != "in_service" && phase != "commissioning" {
			return errors.New("equipment cannot be mothballed in current lifecycle phase")
		}
	case "unseal":
		if phase != "mothballed" {
			return errors.New("only mothballed equipment can be unsealed")
		}
	case "transfer":
		if toWorkshopID == nil || *toWorkshopID == 0 {
			return errors.New("to_workshop_id is required for transfer")
		}
		if *toWorkshopID == equip.WorkshopID {
			return errors.New("destination workshop must differ from current workshop")
		}
	case "scrap":
		// Allowed for any non-scrapped equipment
	default:
		return errors.New("invalid order_type")
	}
	return nil
}

func (s *LifecycleService) CreateOrder(equipmentID uint, orderType string, toWorkshopID *uint, reason string, requestedBy uint) (*model.EquipmentLifecycleOrder, error) {
	var equip model.Equipment
	if err := repository.DB.Preload("Workshop").First(&equip, equipmentID).Error; err != nil {
		return nil, ErrNotFound
	}
	if equip.Workshop == nil {
		return nil, errors.New("equipment has no workshop")
	}
	if err := validateLifecycleTransition(&equip, orderType, toWorkshopID); err != nil {
		return nil, err
	}
	if orderType == "transfer" {
		var destWS model.Workshop
		if err := repository.DB.First(&destWS, *toWorkshopID).Error; err != nil {
			return nil, errors.New("destination workshop not found")
		}
	}

	var pendingCount int64
	repository.DB.Model(&model.EquipmentLifecycleOrder{}).
		Where("equipment_id = ? AND status = ?", equipmentID, "pending").
		Count(&pendingCount)
	if pendingCount > 0 {
		return nil, errors.New("equipment already has a pending lifecycle order")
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
	var result model.EquipmentLifecycleOrder
	err := repository.DB.Transaction(func(tx *gorm.DB) error {
		var order model.EquipmentLifecycleOrder
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&order, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if order.Status != "pending" {
			return errors.New("order already processed")
		}

		var equip model.Equipment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&equip, order.EquipmentID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if err := validateLifecycleTransition(&equip, order.OrderType, order.ToWorkshopID); err != nil {
			return err
		}

		switch order.OrderType {
		case "acceptance", "unseal":
			equip.LifecyclePhase = "in_service"
			equip.Status = "running"
		case "transfer":
			var destWS model.Workshop
			if err := tx.First(&destWS, *order.ToWorkshopID).Error; err != nil {
				return errors.New("destination workshop not found")
			}
			equip.WorkshopID = *order.ToWorkshopID
		case "mothball":
			equip.LifecyclePhase = "mothballed"
			equip.Status = "stopped"
		case "scrap":
			equip.LifecyclePhase = "scrapped"
			equip.Status = "scrapped"
		}

		if err := tx.Save(&equip).Error; err != nil {
			return err
		}

		now := time.Now()
		res := tx.Model(&model.EquipmentLifecycleOrder{}).
			Where("id = ? AND status = ?", order.ID, "pending").
			Updates(map[string]interface{}{
				"status":      "approved",
				"approved_by": approverID,
				"approved_at": &now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errors.New("order already processed")
		}

		order.Status = "approved"
		order.ApprovedBy = &approverID
		order.ApprovedAt = &now
		result = order
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (s *LifecycleService) RejectOrder(id uint, approverID uint) (*model.EquipmentLifecycleOrder, error) {
	now := time.Now()
	res := repository.DB.Model(&model.EquipmentLifecycleOrder{}).
		Where("id = ? AND status = ?", id, "pending").
		Updates(map[string]interface{}{
			"status":      "rejected",
			"approved_by": approverID,
			"approved_at": &now,
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		var existing model.EquipmentLifecycleOrder
		if err := repository.DB.First(&existing, id).Error; err != nil {
			return nil, ErrNotFound
		}
		return nil, errors.New("order already processed")
	}
	return s.GetOrder(id)
}
