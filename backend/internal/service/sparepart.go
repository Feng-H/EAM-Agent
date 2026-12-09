package service

import (
	"errors"
	"fmt"

	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/repository"
	"github.com/ems/backend/pkg/database"
	"gorm.io/gorm"
)

// SparePartService
type SparePartService struct {
	partRepo        *repository.SparePartRepository
	inventoryRepo   *repository.SparePartInventoryRepository
	consumptionRepo *repository.SparePartConsumptionRepository
	txRepo          *repository.SparePartTransactionRepository
	userRepo        *repository.UserRepository
}

func NewSparePartService() *SparePartService {
	return &SparePartService{
		partRepo:        repository.NewSparePartRepository(),
		inventoryRepo:   repository.NewSparePartInventoryRepository(),
		consumptionRepo: repository.NewSparePartConsumptionRepository(),
		txRepo:          repository.NewSparePartTransactionRepository(),
		userRepo:        repository.NewUserRepository(),
	}
}

func (s *SparePartService) CreatePart(code, name, specification, unit string, factoryID *uint, safetyStock int) (*model.SparePart, error) {
	// Check if code exists
	if _, err := s.partRepo.GetByCode(code); err == nil {
		return nil, errors.New("code already exists")
	}

	part := &model.SparePart{
		Code:          code,
		Name:          name,
		Specification: specification,
		Unit:          unit,
		FactoryID:     factoryID,
		SafetyStock:   safetyStock,
	}

	if err := s.partRepo.Create(part); err != nil {
		return nil, err
	}

	return s.partRepo.GetByID(part.ID)
}

func (s *SparePartService) GetPartByID(id uint) (*model.SparePart, error) {
	return s.partRepo.GetByID(id)
}

func (s *SparePartService) ListParts(filter repository.SparePartFilter) (*SparePartListResult, error) {
	parts, total, err := s.partRepo.List(filter)
	if err != nil {
		return nil, err
	}

	return &SparePartListResult{
		Items: parts,
		Total: total,
	}, nil
}

func (s *SparePartService) UpdatePart(id uint, code, name, specification, unit string, factoryID *uint, safetyStock int) error {
	part, err := s.partRepo.GetByID(id)
	if err != nil {
		return ErrNotFound
	}

	// Check if new code conflicts
	if code != part.Code {
		if existing, _ := s.partRepo.GetByCode(code); existing != nil {
			return errors.New("code already exists")
		}
	}

	part.Code = code
	part.Name = name
	part.Specification = specification
	part.Unit = unit
	part.FactoryID = factoryID
	part.SafetyStock = safetyStock

	return s.partRepo.Update(part)
}

func (s *SparePartService) DeletePart(id uint) error {
	return s.partRepo.Delete(id)
}

// Inventory operations
func (s *SparePartService) dbConn() *gorm.DB {
	if repository.DB != nil {
		return repository.DB
	}
	return database.GetDB()
}

func (s *SparePartService) stockInTx(tx *gorm.DB, partID, factoryID uint, quantity int, remark string, userID uint) error {
	if quantity <= 0 {
		return errors.New("quantity must be greater than 0")
	}
	var part model.SparePart
	if err := tx.First(&part, partID).Error; err != nil {
		return ErrNotFound
	}

	res := tx.Model(&model.SparePartInventory{}).
		Where("spare_part_id = ? AND factory_id = ?", partID, factoryID).
		Update("quantity", gorm.Expr("quantity + ?", quantity))
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		inv := model.SparePartInventory{
			SparePartID: partID,
			FactoryID:   factoryID,
			Quantity:    quantity,
		}
		if err := tx.Create(&inv).Error; err != nil {
			// Retry atomic increment in case a concurrent insert won the unique constraint race.
			retry := tx.Model(&model.SparePartInventory{}).
				Where("spare_part_id = ? AND factory_id = ?", partID, factoryID).
				Update("quantity", gorm.Expr("quantity + ?", quantity))
			if retry.Error != nil {
				return retry.Error
			}
			if retry.RowsAffected == 0 {
				return err
			}
		}
	}

	txRecord := &model.SparePartTransaction{
		SparePartID: partID,
		FactoryID:   factoryID,
		Type:        "in",
		Quantity:    quantity,
		OperatorID:  userID,
		Remark:      remark,
	}
	return tx.Create(txRecord).Error
}

func (s *SparePartService) stockOutTx(tx *gorm.DB, partID, factoryID uint, quantity int, orderID, taskID *uint, remark string, userID uint, recordConsumption bool) error {
	if quantity <= 0 {
		return errors.New("quantity must be greater than 0")
	}

	var part model.SparePart
	if err := tx.First(&part, partID).Error; err != nil {
		return ErrNotFound
	}

	res := tx.Model(&model.SparePartInventory{}).
		Where("spare_part_id = ? AND factory_id = ? AND quantity >= ?", partID, factoryID, quantity).
		Update("quantity", gorm.Expr("quantity - ?", quantity))
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("insufficient stock: requested %d", quantity)
	}

	if recordConsumption {
		consumption := &model.SparePartConsumption{
			SparePartID: partID,
			OrderID:     orderID,
			TaskID:      taskID,
			Quantity:    quantity,
			UserID:      userID,
		}
		if err := tx.Create(consumption).Error; err != nil {
			return err
		}
	}

	txRecord := &model.SparePartTransaction{
		SparePartID: partID,
		FactoryID:   factoryID,
		Type:        "out",
		Quantity:    -quantity,
		OperatorID:  userID,
		RelatedID:   orderID,
		Remark:      remark,
	}
	if txRecord.RelatedID == nil {
		txRecord.RelatedID = taskID
	}

	return tx.Create(txRecord).Error
}

func (s *SparePartService) maybeNotifyLowStock(partID, factoryID uint) {
	db := s.dbConn()
	if db == nil || partID == 0 || factoryID == 0 {
		return
	}
	var part model.SparePart
	var inv model.SparePartInventory
	if err := db.First(&part, partID).Error; err != nil || part.SafetyStock <= 0 {
		return
	}
	if err := db.Where("spare_part_id = ? AND factory_id = ?", partID, factoryID).First(&inv).Error; err != nil {
		return
	}
	if inv.Quantity < part.SafetyStock {
		NewNotificationService().NotifyFactoryRole(
			factoryID,
			[]model.UserRole{model.RoleEngineer, model.RoleSupervisor},
			"备件低库存预警",
			fmt.Sprintf("备件【%s】当前库存 %d 低于安全库存 %d，请及时申购补货。", part.Name, inv.Quantity, part.SafetyStock),
			"low_stock", "spare_part", partID, "/spareparts",
		)
	}
}

func (s *SparePartService) StockIn(partID, factoryID uint, quantity int, remark string, userID uint) error {
	return s.dbConn().Transaction(func(tx *gorm.DB) error {
		return s.stockInTx(tx, partID, factoryID, quantity, remark, userID)
	})
}

func (s *SparePartService) StockOut(partID, factoryID uint, quantity int, orderID, taskID *uint, remark string, userID uint) error {
	if err := s.dbConn().Transaction(func(tx *gorm.DB) error {
		return s.stockOutTx(tx, partID, factoryID, quantity, orderID, taskID, remark, userID, true)
	}); err != nil {
		return err
	}
	s.maybeNotifyLowStock(partID, factoryID)
	return nil
}

func (s *SparePartService) GetInventory(filter repository.InventoryFilter) (*InventoryListResult, error) {
	inventories, total, err := s.inventoryRepo.List(filter)
	if err != nil {
		return nil, err
	}

	return &InventoryListResult{
		Items: inventories,
		Total: total,
	}, nil
}

func (s *SparePartService) GetLowStockAlerts(scope []uint) ([]repository.LowStockAlert, error) {
	return s.inventoryRepo.GetLowStockAlerts(scope)
}

// Consumption operations delegate to StockOut so inventory, transactions, and consumption stay in sync.
func (s *SparePartService) RecordConsumption(partID, factoryID uint, quantity int, orderID, taskID *uint, userID uint, remark string) error {
	return s.StockOut(partID, factoryID, quantity, orderID, taskID, remark, userID)
}

func (s *SparePartService) GetConsumption(filter repository.ConsumptionFilter) (*ConsumptionListResult, error) {
	consumptions, total, err := s.consumptionRepo.List(filter)
	if err != nil {
		return nil, err
	}

	return &ConsumptionListResult{
		Items: consumptions,
		Total: total,
	}, nil
}

func (s *SparePartService) GetStatistics(scope []uint) (*SparePartStatistics, error) {
	stats, err := s.consumptionRepo.GetStatistics(scope)
	if err != nil {
		return nil, err
	}

	return &SparePartStatistics{
		TotalParts:        stats["total_parts"],
		LowStockCount:     stats["low_stock_count"],
		TotalStockValue:   0, // Calculate if needed
		MonthlyConsumption: stats["monthly_consumption"],
	}, nil
}

// Types
type SparePartListResult struct {
	Items []model.SparePart
	Total int64
}

type InventoryListResult struct {
	Items []model.SparePartInventory
	Total int64
}

type ConsumptionListResult struct {
	Items []model.SparePartConsumption
	Total int64
}

type SparePartStatistics struct {
	TotalParts        int64
	LowStockCount     int64
	TotalStockValue   float64
	MonthlyConsumption int64
}
