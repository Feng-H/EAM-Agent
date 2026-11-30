package service

import (
	"encoding/json"
	"fmt"

	"github.com/ems/backend/internal/agent/dto"
	"github.com/ems/backend/internal/model"
)

func (s *AgentService) ListSessions(userID uint, limit int) ([]dto.AgentSessionResponse, error) {
	sessions, err := s.repo.ListSessionsByUserID(userID, limit)
	if err != nil {
		return nil, err
	}
	results := make([]dto.AgentSessionResponse, len(sessions))
	for i, s := range sessions {
		results[i] = dto.AgentSessionResponse{
			ID: s.ID, UserID: s.UserID, Scenario: s.Scenario, Language: s.Language,
			Status: s.Status, TraceID: s.TraceID, CreatedAt: s.CreatedAt,
		}
		if s.FactoryID != nil {
			results[i].FactoryID = *s.FactoryID
		}
	}
	return results, nil
}

func (s *AgentService) GetSession(id uint, userID uint, role string) (*dto.AgentSessionResponse, error) {
	session, err := s.repo.GetSessionByID(id)
	if err != nil {
		return nil, err
	}

	// Ownership check
	if role != "admin" && session.UserID != userID {
		return nil, fmt.Errorf("permission denied: unauthorized access to session")
	}

	res := &dto.AgentSessionResponse{
		ID: session.ID, UserID: session.UserID, Scenario: session.Scenario, Language: session.Language,
		Status: session.Status, TraceID: session.TraceID, CreatedAt: session.CreatedAt,
	}
	if session.FactoryID != nil {
		res.FactoryID = *session.FactoryID
	}
	for _, a := range session.Artifacts {
		res.Artifacts = append(res.Artifacts, a.ID)
	}
	return res, nil
}

func (s *AgentService) GetArtifact(id uint, userID uint, role string) (*dto.AgentArtifactResponse, error) {
	artifact, err := s.repo.GetArtifactByID(id)
	if err != nil {
		return nil, err
	}

	// Artifact belongs to a session, check session ownership
	session, err := s.repo.GetSessionByID(artifact.SessionID)
	if err != nil {
		return nil, err
	}
	if role != "admin" && session.UserID != userID {
		return nil, fmt.Errorf("permission denied: unauthorized access to artifact")
	}

	res := &dto.AgentArtifactResponse{
		ID: artifact.ID, SessionID: artifact.SessionID, ArtifactType: artifact.ArtifactType,
		Title: artifact.Title, Summary: artifact.Summary, RiskLevel: artifact.RiskLevel, CreatedAt: artifact.CreatedAt,
	}
	_ = json.Unmarshal([]byte(artifact.ResultJSON), &res.ResultJSON)
	for _, ev := range artifact.EvidenceLinks {
		res.Evidence = append(res.Evidence, dto.EvidenceItem{
			EvidenceType: ev.EvidenceType, SourceTable: ev.SourceTable, SourceID: ev.SourceID, Excerpt: ev.Excerpt, Score: ev.Score,
		})
	}
	return res, nil
}

func (s *AgentService) AuditKnowledge(id string, status string, verifierID uint) error {
	return s.repo.UpdateKnowledgeStatus(id, status, &verifierID)
}

func (s *AgentService) ListKnowledges(status string, query string, eqTypeID *uint) ([]model.AgentKnowledge, error) {
	return s.repo.ListKnowledges(status, query, 100)
}

// =====================================================
// Phase 2: Chat & Conversational Logic
// =====================================================
