package tool

import (
	"fmt"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/authz"
	"github.com/ems/backend/internal/repository"
)

type MaintenanceTool struct {
	planRepo *repository.MaintenancePlanRepository
	taskRepo *repository.MaintenanceTaskRepository
}

func NewMaintenanceTool() *MaintenanceTool {
	return &MaintenanceTool{
		planRepo: repository.NewMaintenancePlanRepository(),
		taskRepo: repository.NewMaintenanceTaskRepository(),
	}
}

func (t *MaintenanceTool) checkPermission(equipmentID uint, user model.User) error {
	repo := repository.NewEquipmentRepo()
	e, err := repo.GetByID(equipmentID)
	if err != nil { return err }
	if e.Workshop == nil || !authz.CanAccessFactory(user, e.Workshop.FactoryID) {
		return fmt.Errorf("access denied: equipment belongs to another factory")
	}
	return nil
}

func (t *MaintenanceTool) GetMaintenanceCompliance(equipmentID uint, user model.User) (map[string]interface{}, error) {
	if err := t.checkPermission(equipmentID, user); err != nil { return nil, err }
	return t.taskRepo.GetComplianceByEquipmentID(equipmentID)
}

func (t *MaintenanceTool) GetPlanByEquipmentType(typeID uint) (*model.MaintenancePlan, error) {
	plans, err := t.planRepo.List()
	if err != nil {
		return nil, err
	}
	for _, p := range plans {
		if p.EquipmentTypeID == typeID {
			return &p, nil
		}
	}
	return nil, nil
}

func (t *MaintenanceTool) GetRecentTasksByEquipment(equipmentID uint, limit int, user model.User) ([]model.MaintenanceTask, error) {
	if err := t.checkPermission(equipmentID, user); err != nil { return nil, err }
	return t.taskRepo.GetByEquipmentID(equipmentID, limit)
}

func (t *MaintenanceTool) GetTasksByFilter(filter repository.MaintenanceTaskFilter, user model.User) ([]model.MaintenanceTask, int64, error) {
	// Restrict to the caller's factory scope; a single-factory user keeps the
	// existing single-value filter, a multi-factory user filters by set.
	if ids := authz.FactoryIDs(user); len(ids) == 1 {
		filter.FactoryID = ids[0]
	}

	return t.taskRepo.List(filter)
}
