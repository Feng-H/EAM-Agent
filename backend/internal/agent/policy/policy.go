package policy

import (
	"fmt"

	"github.com/ems/backend/internal/authz"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/repository"
)

type AgentContext struct {
	UserID     uint
	Role       string
	FactoryID  *uint  // primary factory (kept for single-factory call sites)
	FactoryIDs []uint // every factory this user may see; empty = unrestricted
	WorkshopID *uint
	Language   string
}

type PolicyService struct {
}

func NewPolicyService() *PolicyService {
	return &PolicyService{}
}

// DeriveAgentContext derives the authorized scope for an agent request
func (s *PolicyService) DeriveAgentContext(userID uint, role string, language string) (*AgentContext, error) {
	ctx := &AgentContext{
		UserID:   userID,
		Role:     role,
		Language: language,
	}
	
	if language == "" {
		ctx.Language = "zh-CN"
	}

	// Fetch user to get factory_id
	userRepo := repository.NewUserRepository()
	user, _ := userRepo.GetByID(userID)

	if user == nil {
		return nil, fmt.Errorf("user not found")
	}

	ctx.FactoryID = user.FactoryID
	ctx.FactoryIDs = authz.FactoryIDs(*user)

	return ctx, nil
}

// ValidateScope checks if requested identifiers are within the authorized context
func (s *PolicyService) ValidateScope(ctx *AgentContext, requestedFactoryID *uint) error {
	// Admin can see everything
	if ctx.Role == string(model.RoleAdmin) {
		return nil
	}

	// Others are restricted to their factory
	if requestedFactoryID != nil && ctx.FactoryID != nil && *requestedFactoryID != *ctx.FactoryID {
		return fmt.Errorf("FORBIDDEN_SCOPE: access to other factory is denied")
	}
	
	// If user has no factory_id but is not admin, they might be restricted
	if ctx.Role != string(model.RoleAdmin) && ctx.FactoryID == nil {
		// This depends on business logic, for now assume they can't see anything
		return fmt.Errorf("FORBIDDEN_SCOPE: user has no authorized factory")
	}

	return nil
}
