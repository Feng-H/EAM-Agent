package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ems/backend/internal/authz"
	"github.com/ems/backend/internal/model"
	internalRepo "github.com/ems/backend/internal/repository"
	"github.com/ems/backend/pkg/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ProposalExecutor executes a confirmed AgentProposal against real domain services.
// Wired in main.go so internal/agent/service avoids importing internal/service.
type ProposalExecutor func(actionType string, payloadJSON string, confirmer model.User, proposerUserID uint, proposalID uint) (string, error)

// ReportRepairCreator delegates direct repair creation to RepairOrderService.CreateOrder.
type ReportRepairCreator func(equipmentID uint, faultDesc string, priority int, reporterID uint) (*model.RepairOrder, error)

// ProposalNotificationHook creates in-app notifications for factory roles without importing internal/service.
type ProposalNotificationHook func(factoryID uint, minRole model.UserRole, title, summary string, proposalID uint)

var (
	defaultProposalExecutor    ProposalExecutor
	defaultReportRepairCreator ReportRepairCreator
	defaultProposalNotifHook   ProposalNotificationHook
)

func SetProposalExecutor(fn ProposalExecutor) {
	defaultProposalExecutor = fn
}

func SetReportRepairCreator(fn ReportRepairCreator) {
	defaultReportRepairCreator = fn
}

func SetProposalNotificationHook(fn ProposalNotificationHook) {
	defaultProposalNotifHook = fn
}

func roleRank(role model.UserRole) int {
	switch role {
	case model.RoleAdmin:
		return 5
	case model.RoleSupervisor:
		return 4
	case model.RoleEngineer:
		return 3
	case model.RoleMaintenance:
		return 2
	case model.RoleOperator:
		return 1
	default:
		return 0
	}
}

// requiredRoleForAction enforces server-side role requirements per action_type,
// ignoring any caller-supplied required_role.
func requiredRoleForAction(actionType string) (model.UserRole, bool) {
	switch actionType {
	case "create_repair":
		return model.RoleOperator, true
	case "update_repair_progress":
		return model.RoleMaintenance, true
	case "assign_repair", "close_repair_order":
		return model.RoleEngineer, true
	default:
		return "", false
	}
}

func agentDB() *gorm.DB {
	if db := database.GetDB(); db != nil {
		return db
	}
	return internalRepo.DB
}

func validateProposalTargetInFactory(db *gorm.DB, actionType string, rawPayload []byte, factoryID uint) error {
	var body struct {
		EquipmentID uint `json:"equipment_id"`
		OrderID     uint `json:"order_id"`
	}
	if err := json.Unmarshal(rawPayload, &body); err != nil {
		return fmt.Errorf("invalid proposal payload: %w", err)
	}

	switch actionType {
	case "create_repair":
		if body.EquipmentID == 0 {
			return fmt.Errorf("equipment_id is required")
		}
		var equip model.Equipment
		if err := db.Preload("Workshop").First(&equip, body.EquipmentID).Error; err != nil {
			return fmt.Errorf("equipment #%d not found", body.EquipmentID)
		}
		if equip.Workshop == nil || equip.Workshop.FactoryID != factoryID {
			return fmt.Errorf("FORBIDDEN_SCOPE: equipment #%d does not belong to factory #%d", body.EquipmentID, factoryID)
		}
		if equip.LifecyclePhase == "mothballed" || equip.LifecyclePhase == "scrapped" || equip.Status == "scrapped" {
			return fmt.Errorf("equipment #%d is mothballed or scrapped", body.EquipmentID)
		}
	case "assign_repair", "update_repair_progress", "close_repair_order":
		if body.OrderID == 0 {
			return fmt.Errorf("order_id is required")
		}
		var order model.RepairOrder
		if err := db.Preload("Equipment.Workshop").First(&order, body.OrderID).Error; err != nil {
			return fmt.Errorf("repair order #%d not found", body.OrderID)
		}
		if order.Equipment == nil || order.Equipment.Workshop == nil || order.Equipment.Workshop.FactoryID != factoryID {
			return fmt.Errorf("FORBIDDEN_SCOPE: repair order #%d does not belong to factory #%d", body.OrderID, factoryID)
		}
	}
	return nil
}

func (s *AgentService) CreateProposal(user model.User, factoryID uint, actionType, title, summary string, payload interface{}, evidenceIDs []string, _ string) (*model.AgentProposal, error) {
	lockedRole, ok := requiredRoleForAction(actionType)
	if !ok {
		return nil, fmt.Errorf("unsupported proposal action_type: %s", actionType)
	}
	if !authz.CanAccessFactory(user, factoryID) {
		return nil, fmt.Errorf("FORBIDDEN_SCOPE: cannot propose action for another factory")
	}

	rawPayload, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	db := agentDB()
	if err := validateProposalTargetInFactory(db, actionType, rawPayload, factoryID); err != nil {
		return nil, err
	}

	rawEvidence, _ := json.Marshal(evidenceIDs)
	exp := time.Now().Add(24 * time.Hour)

	proposal := &model.AgentProposal{
		ProposerUserID: user.ID,
		FactoryID:      factoryID,
		ActionType:     actionType,
		Title:          title,
		Summary:        summary,
		PayloadJSON:    string(rawPayload),
		EvidenceIDs:    string(rawEvidence),
		RequiredRole:   string(lockedRole),
		Status:         "pending",
		ExpiresAt:      &exp,
	}
	if err := db.Create(proposal).Error; err != nil {
		return nil, err
	}

	go s.NotifyEvent("agent_proposal", proposal.ID, map[string]interface{}{
		"factory_id": factoryID,
		"title":      title,
		"summary":    summary,
	})
	if defaultProposalNotifHook != nil {
		go defaultProposalNotifHook(factoryID, lockedRole, title, summary, proposal.ID)
	}
	return proposal, nil
}

func (s *AgentService) ListProposals(user model.User, status string) ([]model.AgentProposal, error) {
	db := agentDB()
	q := authz.ScopeQuery(db.Model(&model.AgentProposal{}), user, "factory_id")
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var items []model.AgentProposal
	err := q.Order("created_at DESC").Limit(100).Find(&items).Error
	return items, err
}

func (s *AgentService) ConfirmProposal(id uint, user model.User) (*model.AgentProposal, error) {
	db := agentDB()
	if defaultProposalExecutor == nil {
		return nil, fmt.Errorf("proposal executor not configured")
	}

	var proposal model.AgentProposal
	var expired bool
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&proposal, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("proposal not found")
			}
			return err
		}
		if proposal.Status != "pending" {
			return fmt.Errorf("proposal already %s", proposal.Status)
		}
		if proposal.ExpiresAt != nil && time.Now().After(*proposal.ExpiresAt) {
			tx.Model(&model.AgentProposal{}).Where("id = ?", proposal.ID).Update("status", "expired")
			expired = true
			return nil
		}
		if !authz.CanAccessFactory(user, proposal.FactoryID) {
			return fmt.Errorf("FORBIDDEN_SCOPE: proposal belongs to another factory")
		}
		lockedRole, ok := requiredRoleForAction(proposal.ActionType)
		if !ok {
			return fmt.Errorf("unsupported proposal action_type: %s", proposal.ActionType)
		}
		if roleRank(user.Role) < roleRank(lockedRole) {
			return fmt.Errorf("FORBIDDEN_ROLE: insufficient role: requires %s", lockedRole)
		}
		if err := validateProposalTargetInFactory(tx, proposal.ActionType, []byte(proposal.PayloadJSON), proposal.FactoryID); err != nil {
			return err
		}
		res := tx.Model(&model.AgentProposal{}).
			Where("id = ? AND status = ?", proposal.ID, "pending").
			Update("status", "confirming")
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return fmt.Errorf("proposal already processed")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if expired {
		return nil, fmt.Errorf("proposal expired")
	}

	msg, execErr := defaultProposalExecutor(proposal.ActionType, proposal.PayloadJSON, user, proposal.ProposerUserID, proposal.ID)
	if execErr != nil {
		// Revert claiming state so a transient failure can be retried before expiry.
		db.Model(&model.AgentProposal{}).
			Where("id = ? AND status = ?", proposal.ID, "confirming").
			Update("status", "pending")
		return nil, execErr
	}

	now := time.Now()
	proposal.Status = "confirmed"
	proposal.ConfirmedBy = &user.ID
	proposal.ConfirmedAt = &now
	proposal.ResultMessage = msg
	if err := db.Model(&model.AgentProposal{}).
		Where("id = ? AND status = ?", proposal.ID, "confirming").
		Updates(map[string]interface{}{
			"status":         "confirmed",
			"confirmed_by":   user.ID,
			"confirmed_at":   &now,
			"result_message": msg,
		}).Error; err != nil {
		return nil, err
	}
	return &proposal, nil
}

func (s *AgentService) RejectProposal(id uint, user model.User) (*model.AgentProposal, error) {
	db := agentDB()
	var proposal model.AgentProposal
	var expired bool
	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&proposal, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("proposal not found")
			}
			return err
		}
		if proposal.Status != "pending" {
			return fmt.Errorf("proposal already %s", proposal.Status)
		}
		if proposal.ExpiresAt != nil && time.Now().After(*proposal.ExpiresAt) {
			tx.Model(&model.AgentProposal{}).Where("id = ?", proposal.ID).Update("status", "expired")
			expired = true
			return nil
		}
		if !authz.CanAccessFactory(user, proposal.FactoryID) {
			return fmt.Errorf("FORBIDDEN_SCOPE: proposal belongs to another factory")
		}
		lockedRole, ok := requiredRoleForAction(proposal.ActionType)
		if !ok {
			return fmt.Errorf("unsupported proposal action_type: %s", proposal.ActionType)
		}
		if roleRank(user.Role) < roleRank(lockedRole) {
			return fmt.Errorf("FORBIDDEN_ROLE: insufficient role: requires %s", lockedRole)
		}
		now := time.Now()
		res := tx.Model(&model.AgentProposal{}).
			Where("id = ? AND status = ?", proposal.ID, "pending").
			Updates(map[string]interface{}{
				"status":       "rejected",
				"confirmed_by": user.ID,
				"confirmed_at": &now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return fmt.Errorf("proposal already processed")
		}
		proposal.Status = "rejected"
		proposal.ConfirmedBy = &user.ID
		proposal.ConfirmedAt = &now
		return nil
	})
	if err != nil {
		return nil, err
	}
	if expired {
		return nil, fmt.Errorf("proposal expired")
	}
	return &proposal, nil
}
