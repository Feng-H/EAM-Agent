package service

import (
	"errors"
	"fmt"
	"time"

	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/repository"
	"gorm.io/gorm"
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
	req, err := s.GetRequisition(id)
	if err != nil {
		return nil, err
	}
	if req.Status != "pending_approval" && req.Status != "draft" {
		return nil, errors.New("requisition cannot be approved in current status")
	}
	now := time.Now()
	req.Status = "ordered"
	req.ApprovedBy = &approverID
	req.ApprovedAt = &now
	if err := repository.DB.Save(req).Error; err != nil {
		return nil, err
	}
	return req, nil
}

func (s *SparePartFlowService) RejectRequisition(id, approverID uint) (*model.SparePartRequisition, error) {
	req, err := s.GetRequisition(id)
	if err != nil {
		return nil, err
	}
	if req.Status != "pending_approval" && req.Status != "draft" {
		return nil, errors.New("requisition cannot be rejected in current status")
	}
	now := time.Now()
	req.Status = "rejected"
	req.ApprovedBy = &approverID
	req.ApprovedAt = &now
	if err := repository.DB.Save(req).Error; err != nil {
		return nil, err
	}
	return req, nil
}

func (s *SparePartFlowService) ReceiveRequisition(id, userID uint, qty int) (*model.SparePartRequisition, error) {
	req, err := s.GetRequisition(id)
	if err != nil {
		return nil, err
	}
	if req.Status != "ordered" {
		return nil, errors.New("requisition must be ordered before receiving")
	}
	if qty <= 0 {
		qty = req.Quantity - req.ReceivedQty
	}
	if qty <= 0 {
		return nil, errors.New("no remaining quantity to receive")
	}
	if err := s.spareSvc.StockIn(req.SparePartID, req.FactoryID, qty, fmt.Sprintf("申购入库 #%d", req.ID), userID); err != nil {
		return nil, err
	}
	req.ReceivedQty += qty
	if req.ReceivedQty >= req.Quantity {
		now := time.Now()
		req.Status = "received"
		req.ReceivedAt = &now
	}
	if err := repository.DB.Save(req).Error; err != nil {
		return nil, err
	}
	return req, nil
}

func (s *SparePartFlowService) CreateTransfer(fromFactoryID, toFactoryID, sparePartID uint, qty int, userID uint) (*model.SparePartTransfer, error) {
	if fromFactoryID == toFactoryID {
		return nil, errors.New("source and destination factories must differ")
	}
	if qty <= 0 {
		return nil, errors.New("quantity must be positive")
	}
	if err := s.spareSvc.StockOut(sparePartID, fromFactoryID, qty, nil, nil, fmt.Sprintf("跨厂调出至工厂 #%d", toFactoryID), userID); err != nil {
		return nil, err
	}
	tr := &model.SparePartTransfer{
		FromFactoryID: fromFactoryID,
		ToFactoryID:   toFactoryID,
		SparePartID:   sparePartID,
		Quantity:      qty,
		Status:        "shipped",
		ShippedBy:     userID,
		ShippedAt:     time.Now(),
	}
	if err := repository.DB.Create(tr).Error; err != nil {
		return nil, err
	}
	return tr, nil
}

func (s *SparePartFlowService) ReceiveTransfer(id, userID uint) (*model.SparePartTransfer, error) {
	var tr model.SparePartTransfer
	if err := repository.DB.First(&tr, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if tr.Status != "shipped" {
		return nil, errors.New("transfer already received")
	}
	if err := s.spareSvc.StockIn(tr.SparePartID, tr.ToFactoryID, tr.Quantity, fmt.Sprintf("跨厂调入自工厂 #%d", tr.FromFactoryID), userID); err != nil {
		return nil, err
	}
	now := time.Now()
	tr.Status = "received"
	tr.ReceivedBy = &userID
	tr.ReceivedAt = &now
	if err := repository.DB.Save(&tr).Error; err != nil {
		return nil, err
	}
	return &tr, nil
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
