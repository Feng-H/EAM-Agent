package tool

import (
	"fmt"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/authz"
	"github.com/ems/backend/internal/repository"
)

type RepairTool struct {
	orderRepo *repository.RepairOrderRepository
}

func NewRepairTool() *RepairTool {
	return &RepairTool{
		orderRepo: repository.NewRepairOrderRepository(),
	}
}

func (t *RepairTool) checkPermission(equipmentID uint, user model.User) error {
	repo := repository.NewEquipmentRepo()
	e, err := repo.GetByID(equipmentID)
	if err != nil { return err }
	if e.Workshop == nil || !authz.CanAccessFactory(user, e.Workshop.FactoryID) {
		return fmt.Errorf("access denied: equipment belongs to another factory")
	}
	return nil
}

func (t *RepairTool) GetFailureStats(equipmentID uint, user model.User) (map[string]interface{}, error) {
	if err := t.checkPermission(equipmentID, user); err != nil { return nil, err }
	stats, err := t.orderRepo.GetStatisticsByEquipmentID(equipmentID)
	if err != nil { return nil, err }
	return stats, nil
}

func (t *RepairTool) GetCostByEquipmentID(equipmentID uint, user model.User) (map[string]interface{}, error) {
	if err := t.checkPermission(equipmentID, user); err != nil { return nil, err }
	return t.orderRepo.GetCostByEquipmentID(equipmentID)
}

func (t *RepairTool) GetRecentOrdersByEquipment(equipmentID uint, limit int, user model.User) ([]model.RepairOrder, error) {
	if err := t.checkPermission(equipmentID, user); err != nil { return nil, err }
	return t.orderRepo.GetByEquipmentID(equipmentID, limit)
}

func (t *RepairTool) GetOrdersByFilter(filter repository.RepairOrderFilter, user model.User) ([]model.RepairOrder, int64, error) {
	scope := authz.Resolve(user)
	if !scope.Unrestricted {
		if scope.FactoryIDs == nil {
			filter.FactoryScope = repository.FactoryScope{}
		} else {
			filter.FactoryScope = repository.FactoryScope(scope.FactoryIDs)
		}
	}

	return t.orderRepo.List(filter)
}

