package service

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/ems/backend/internal/authz"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/pkg/database"
)

// ProposalExecutor executes a confirmed AgentProposal against real domain services.
// Wired in main.go so internal/agent/service avoids importing internal/service.
type ProposalExecutor func(actionType string, payloadJSON string, confirmer model.User) (string, error)

var defaultProposalExecutor ProposalExecutor

func SetProposalExecutor(fn ProposalExecutor) {
	defaultProposalExecutor = fn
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

func (s *AgentService) CreateProposal(user model.User, factoryID uint, actionType, title, summary string, payload interface{}, evidenceIDs []string, requiredRole string) (*model.AgentProposal, error) {
	if !authz.CanAccessFactory(user, factoryID) {
		return nil, fmt.Errorf("FORBIDDEN_SCOPE: cannot propose action for another factory")
	}
	if requiredRole == "" {
		requiredRole = string(model.RoleEngineer)
	}
	rawPayload, err := json.Marshal(payload)
	if err != nil {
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
		RequiredRole:   requiredRole,
		Status:         "pending",
		ExpiresAt:      &exp,
	}
	if err := database.GetDB().Create(proposal).Error; err != nil {
		return nil, err
	}

	go s.NotifyEvent("agent_proposal", proposal.ID, map[string]interface{}{
		"factory_id": factoryID,
		"title":      title,
		"summary":    summary,
	})
	return proposal, nil
}

func (s *AgentService) ListProposals(user model.User, status string) ([]model.AgentProposal, error) {
	db := database.GetDB()
	q := authz.ScopeQuery(db.Model(&model.AgentProposal{}), user, "factory_id")
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var items []model.AgentProposal
	err := q.Order("created_at DESC").Limit(100).Find(&items).Error
	return items, err
}

func (s *AgentService) ConfirmProposal(id uint, user model.User) (*model.AgentProposal, error) {
	db := database.GetDB()
	var proposal model.AgentProposal
	if err := db.First(&proposal, id).Error; err != nil {
		return nil, fmt.Errorf("proposal not found")
	}
	if proposal.Status != "pending" {
		return nil, fmt.Errorf("proposal already %s", proposal.Status)
	}
	if proposal.ExpiresAt != nil && time.Now().After(*proposal.ExpiresAt) {
		db.Model(&proposal).Update("status", "expired")
		return nil, fmt.Errorf("proposal expired")
	}
	if !authz.CanAccessFactory(user, proposal.FactoryID) {
		return nil, fmt.Errorf("FORBIDDEN_SCOPE: proposal belongs to another factory")
	}
	if roleRank(user.Role) < roleRank(model.UserRole(proposal.RequiredRole)) {
		return nil, fmt.Errorf("insufficient role: requires %s", proposal.RequiredRole)
	}
	if defaultProposalExecutor == nil {
		return nil, fmt.Errorf("proposal executor not configured")
	}

	msg, err := defaultProposalExecutor(proposal.ActionType, proposal.PayloadJSON, user)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	proposal.Status = "confirmed"
	proposal.ConfirmedBy = &user.ID
	proposal.ConfirmedAt = &now
	proposal.ResultMessage = msg
	if err := db.Save(&proposal).Error; err != nil {
		return nil, err
	}
	return &proposal, nil
}

func (s *AgentService) RejectProposal(id uint, user model.User) (*model.AgentProposal, error) {
	db := database.GetDB()
	var proposal model.AgentProposal
	if err := db.First(&proposal, id).Error; err != nil {
		return nil, fmt.Errorf("proposal not found")
	}
	if proposal.Status != "pending" {
		return nil, fmt.Errorf("proposal already %s", proposal.Status)
	}
	if !authz.CanAccessFactory(user, proposal.FactoryID) {
		return nil, fmt.Errorf("FORBIDDEN_SCOPE: proposal belongs to another factory")
	}
	now := time.Now()
	proposal.Status = "rejected"
	proposal.ConfirmedBy = &user.ID
	proposal.ConfirmedAt = &now
	if err := db.Save(&proposal).Error; err != nil {
		return nil, err
	}
	return &proposal, nil
}
