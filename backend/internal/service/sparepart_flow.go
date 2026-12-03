package service

import (
	"errors"
	"fmt"
	"time"

	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/repository"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SparePartFlowService struct {
	spareSvc *SparePartService
}

func NewSparePartFlowService() *SparePartFlowService {
	return &SparePartFlowService{spareSvc: NewSparePartService()}
}

func (s *SparePartFlowService) CreateRequisition(factoryID, sparePartID uint, qty int, reason string, userID uint) (*model.SparePartRequisition, error) {
	if qty <= 0 {
		return nil, errors.New("quantity must be positive")
	}
	var fac model.Factory
	if err := repository.DB.First(&fac, factoryID).Error; err != nil {
		return nil, ErrNotFound
	}
	var part model.SparePart
	if err := repository.DB.First(&part, sparePartID).Error; err != nil {
		return nil, ErrNotFound
	}
	req := &model.SparePartRequisition{
		FactoryID:   factoryID,
		SparePartID: sparePartID,
		Quantity:    qty,
		Reason:      reason,
		Status:      "pending_approval",
		RequestedBy: userID,
	}
	if err := repository.DB.Create(req).Error; err != nil {
		return nil, err
	}
	return req, nil
}

func (s *SparePartFlowService) ListRequisitions(scope repository.FactoryScope, status string) ([]model.SparePartRequisition, error) {
	q := repository.DB.Preload("SparePart").Model(&model.SparePartRequisition{})
	if !scope.IsUnrestricted() {
		if len(scope) == 0 {
			return []model.SparePartRequisition{}, nil
		}
		q = q.Where("factory_id IN ?", []uint(scope))
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var items []model.SparePartRequisition
	err := q.Order("created_at DESC").Limit(100).Find(&items).Error
	return items, err
}

func (s *SparePartFlowService) GetRequisition(id uint) (*model.SparePartRequisition, error) {
	var req model.SparePartRequisition
	if err := repository.DB.Preload("SparePart").First(&req, id).Error; err != nil {
		return nil, ErrNotFound
	}
	return &req, nil
}

func (s *SparePartFlowService) ApproveRequisition(id, approverID uint) (*model.SparePartRequisition, error) {
	now := time.Now()
	res := repository.DB.Model(&model.SparePartRequisition{}).
		Where("id = ? AND status IN ?", id, []string{"pending_approval", "draft"}).
		Updates(map[string]interface{}{
			"status":      "ordered",
			"approved_by": approverID,
			"approved_at": &now,
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		if _, err := s.GetRequisition(id); err != nil {
			return nil, ErrNotFound
		}
		return nil, errors.New("requisition cannot be approved in current status")
	}
	return s.GetRequisition(id)
}

func (s *SparePartFlowService) RejectRequisition(id, approverID uint) (*model.SparePartRequisition, error) {
	now := time.Now()
	res := repository.DB.Model(&model.SparePartRequisition{}).
		Where("id = ? AND status IN ?", id, []string{"pending_approval", "draft"}).
		Updates(map[string]interface{}{
			"status":      "rejected",
			"approved_by": approverID,
			"approved_at": &now,
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		if _, err := s.GetRequisition(id); err != nil {
			return nil, ErrNotFound
		}
		return nil, errors.New("requisition cannot be rejected in current status")
	}
	return s.GetRequisition(id)
}

func (s *SparePartFlowService) ReceiveRequisition(id, userID uint, qty int) (*model.SparePartRequisition, error) {
	var updated model.SparePartRequisition
	err := repository.DB.Transaction(func(tx *gorm.DB) error {
		var req model.SparePartRequisition
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&req, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if req.Status != "ordered" {
			return errors.New("requisition must be ordered before receiving")
		}
		remaining := req.Quantity - req.ReceivedQty
		if remaining <= 0 {
			return errors.New("no remaining quantity to receive")
		}
		if qty <= 0 {
			qty = remaining
		}
		if qty > remaining {
			return fmt.Errorf("receive quantity %d exceeds remaining %d", qty, remaining)
		}
		if err := s.spareSvc.stockInTx(tx, req.SparePartID, req.FactoryID, qty, fmt.Sprintf("申购入库 #%d", req.ID), userID); err != nil {
			return err
		}
		req.ReceivedQty += qty
		if req.ReceivedQty >= req.Quantity {
			now := time.Now()
			req.Status = "received"
			req.ReceivedAt = &now
		}
		if err := tx.Save(&req).Error; err != nil {
			return err
		}
		updated = req
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetRequisition(updated.ID)
}

func (s *SparePartFlowService) CreateTransfer(fromFactoryID, toFactoryID, sparePartID uint, qty int, userID uint) (*model.SparePartTransfer, error) {
	if fromFactoryID == toFactoryID {
		return nil, errors.New("source and destination factories must differ")
	}
	if qty <= 0 {
		return nil, errors.New("quantity must be positive")
	}

	var tr *model.SparePartTransfer
	err := repository.DB.Transaction(func(tx *gorm.DB) error {
		var toFactory model.Factory
		if err := tx.First(&toFactory, toFactoryID).Error; err != nil {
			return errors.New("destination factory not found")
		}
		if err := s.spareSvc.stockOutTx(tx, sparePartID, fromFactoryID, qty, nil, nil, fmt.Sprintf("跨厂调出至工厂 #%d", toFactoryID), userID, false); err != nil {
			return err
		}
		tr = &model.SparePartTransfer{
			FromFactoryID: fromFactoryID,
			ToFactoryID:   toFactoryID,
			SparePartID:   sparePartID,
			Quantity:      qty,
			Status:        "shipped",
			ShippedBy:     userID,
			ShippedAt:     time.Now(),
		}
		return tx.Create(tr).Error
	})
	if err != nil {
		return nil, err
	}
	s.spareSvc.maybeNotifyLowStock(sparePartID, fromFactoryID)
	return tr, nil
}

func (s *SparePartFlowService) GetTransfer(id uint) (*model.SparePartTransfer, error) {
	var tr model.SparePartTransfer
	if err := repository.DB.Preload("SparePart").First(&tr, id).Error; err != nil {
		return nil, ErrNotFound
	}
	return &tr, nil
}

func (s *SparePartFlowService) ReceiveTransfer(id, userID uint) (*model.SparePartTransfer, error) {
	var updated model.SparePartTransfer
	err := repository.DB.Transaction(func(tx *gorm.DB) error {
		var tr model.SparePartTransfer
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&tr, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if tr.Status != "shipped" {
			return errors.New("transfer already received")
		}
		if err := s.spareSvc.stockInTx(tx, tr.SparePartID, tr.ToFactoryID, tr.Quantity, fmt.Sprintf("跨厂调入自工厂 #%d", tr.FromFactoryID), userID); err != nil {
			return err
		}
		now := time.Now()
		res := tx.Model(&model.SparePartTransfer{}).
			Where("id = ? AND status = ?", tr.ID, "shipped").
			Updates(map[string]interface{}{
				"status":      "received",
				"received_by": userID,
				"received_at": &now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errors.New("transfer already received")
		}
		tr.Status = "received"
		tr.ReceivedBy = &userID
		tr.ReceivedAt = &now
		updated = tr
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

func (s *SparePartFlowService) ListTransfers(scope repository.FactoryScope) ([]model.SparePartTransfer, error) {
	q := repository.DB.Preload("SparePart").Model(&model.SparePartTransfer{})
	if !scope.IsUnrestricted() {
		if len(scope) == 0 {
			return []model.SparePartTransfer{}, nil
		}
		ids := []uint(scope)
		q = q.Where("from_factory_id IN ? OR to_factory_id IN ?", ids, ids)
	}
	var items []model.SparePartTransfer
	err := q.Order("created_at DESC").Limit(100).Find(&items).Error
	return items, err
}
