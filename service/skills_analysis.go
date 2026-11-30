package service

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/ems/backend/internal/agent/dto"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/pkg/llm"

	"github.com/ems/backend/pkg/trace"
)

func (s *AgentService) RecommendMaintenance(user model.User, req *dto.MaintenanceRecommendRequest) (*dto.AgentResponseEnvelope, error) {
	startTime := time.Now()
	traceID := trace.GenerateTraceID()

	agentCtx, err := s.policy.DeriveAgentContext(user.ID, string(user.Role), req.Language)
	if err != nil {
		return nil, err
	}

	// Prevent system prompt override for non-admin users
	if req.SystemPrompt != "" && user.Role != "admin" {
		log.Printf("[AgentService] Security warning: Non-admin user %d tried to override system prompt", user.ID)
		req.SystemPrompt = ""
	}

	targetFactoryID := req.FactoryID
	if targetFactoryID == 0 && agentCtx.FactoryID != nil {
		targetFactoryID = *agentCtx.FactoryID
	}

	if err := s.policy.ValidateScope(agentCtx, &targetFactoryID); err != nil {
		return nil, err
	}

	analysisResult, err := s.maintenanceAnalyzer.Analyze(req, user)
	if err != nil {
		return nil, err
	}

	summary := "建议缩短保养周期，以提高设备可用性。"
	if s.llmClient != nil {
		p := req.SystemPrompt
		if p == "" {
			p = s.promptTool.BuildMaintenanceRecommendPrompt(analysisResult.CurrentPlan, analysisResult.Evidence)
		} else {
			p = fmt.Sprintf("%s\n\n### 原始数据参考\n当前计划: %v\n参考证据: %v", p, analysisResult.CurrentPlan, analysisResult.Evidence)
		}
		resp, err := s.llmClient.ChatCompletion([]llm.Message{
			{Role: "system", Content: "你是一个专业的工业设备管理助手。"},
			{Role: "user", Content: p},
		})
		if err != nil {
			log.Printf("[AgentService] LLM request failed in RecommendMaintenance: %v", err)
		} else if resp != "" {
			summary = resp
		}
	} else if len(analysisResult.Recommendations) > 0 {
		summary = analysisResult.Recommendations[0].Description + "。" + analysisResult.Recommendations[0].Reason
	}

	inputSnap, _ := json.Marshal(req)
	resultJSON, _ := json.Marshal(analysisResult)
	session := &model.AgentSession{
		UserID: user.ID, Scenario: "maintenance_recommendation", FactoryID: &targetFactoryID,
		Language: agentCtx.Language, InputSnapshot: string(inputSnap), TraceID: traceID, Status: "completed",
	}
	if err := s.repo.CreateSession(session); err != nil {
		log.Printf("[AgentService] Failed to create session: %v", err)
		return nil, err
	}

	artifact := &model.AgentArtifact{
		SessionID: session.ID, ArtifactType: "recommendation", Title: "设备保养优化建议",
		Summary: summary, ResultJSON: string(resultJSON), RiskLevel: "medium",
	}
	if err := s.repo.CreateArtifact(artifact); err != nil {
		log.Printf("[AgentService] Failed to create artifact: %v", err)
	}

	for _, ev := range analysisResult.Evidence {
		link := model.AgentEvidenceLink{
			ArtifactID: artifact.ID, EvidenceType: ev.EvidenceType,
			SourceTable: ev.SourceTable, SourceID: ev.SourceID, Excerpt: ev.Excerpt, Score: ev.Score,
		}
		if err := s.repo.CreateEvidenceLinks([]model.AgentEvidenceLink{link}); err != nil {
			log.Printf("[AgentService] Failed to create evidence link: %v", err)
		}
	}

	res := &dto.AgentResponseEnvelope{
		Success: true, TraceID: traceID, Language: agentCtx.Language, Scenario: "maintenance_recommendation",
		ScopeSummary: map[string]interface{}{"factory_id": targetFactoryID},
		Summary:      summary, RiskLevel: "medium", ArtifactID: artifact.ID,
		EvidenceCount: len(analysisResult.Evidence), Data: analysisResult,
	}
	s.logUsage(session.ID, user.ID, "maintenance_recommendation", startTime)
	return res, nil
}

func (s *AgentService) AuditRepair(user model.User, req *dto.RepairAuditRequest) (*dto.AgentResponseEnvelope, error) {
	startTime := time.Now()
	traceID := trace.GenerateTraceID()

	agentCtx, err := s.policy.DeriveAgentContext(user.ID, string(user.Role), req.Language)
	if err != nil {
		return nil, err
	}

	// Prevent system prompt override for non-admin users
	if req.SystemPrompt != "" && user.Role != "admin" {
		log.Printf("[AgentService] Security warning: Non-admin user %d tried to override system prompt", user.ID)
		req.SystemPrompt = ""
	}

	targetFactoryID := req.FactoryID
	if targetFactoryID == 0 && agentCtx.FactoryID != nil {
		targetFactoryID = *agentCtx.FactoryID
	}

	if err := s.policy.ValidateScope(agentCtx, &targetFactoryID); err != nil {
		return nil, err
	}

	analysisResult, err := s.repairAuditAnalyzer.Analyze(req, user)
	if err != nil {
		return nil, err
	}

	summary := "发现维修异常，建议复核维修质量。"
	if s.llmClient != nil {
		p := req.SystemPrompt
		if p == "" {
			p = s.promptTool.BuildRepairAuditPrompt(analysisResult.Anomalies, analysisResult.Evidence)
		} else {
			p = fmt.Sprintf("%s\n\n### 原始数据参考\n异常项: %v\n参考证据: %v", p, analysisResult.Anomalies, analysisResult.Evidence)
		}
		resp, err := s.llmClient.ChatCompletion([]llm.Message{
			{Role: "system", Content: "你是一个设备维修审计助手。"},
			{Role: "user", Content: p},
		})
		if err != nil {
			log.Printf("[AgentService] LLM request failed in AuditRepair: %v", err)
		} else if resp != "" {
			summary = resp
		}
	} else if stats, ok := analysisResult.Stats.(map[string]interface{}); ok {
		if val, exists := stats["anomaly_summary"]; exists {
			summary = val.(string)
		}
	}

	inputSnap, _ := json.Marshal(req)
	resultJSON, _ := json.Marshal(analysisResult)
	session := &model.AgentSession{
		UserID: user.ID, Scenario: "repair_audit", FactoryID: &targetFactoryID,
		Language: agentCtx.Language, InputSnapshot: string(inputSnap), TraceID: traceID, Status: "completed",
	}
	if err := s.repo.CreateSession(session); err != nil {
		log.Printf("[AgentService] Failed to create session: %v", err)
		return nil, err
	}

	artifact := &model.AgentArtifact{
		SessionID: session.ID, ArtifactType: "audit_report", Title: "设备维修审计报告",
		Summary: summary, ResultJSON: string(resultJSON), RiskLevel: "high",
	}
	if err := s.repo.CreateArtifact(artifact); err != nil {
		log.Printf("[AgentService] Failed to create artifact: %v", err)
	}

	for _, ev := range analysisResult.Evidence {
		link := model.AgentEvidenceLink{
			ArtifactID: artifact.ID, EvidenceType: ev.EvidenceType,
			SourceTable: ev.SourceTable, SourceID: ev.SourceID, Excerpt: ev.Excerpt, Score: ev.Score,
		}
		if err := s.repo.CreateEvidenceLinks([]model.AgentEvidenceLink{link}); err != nil {
			log.Printf("[AgentService] Failed to create evidence link: %v", err)
		}
	}

	res := &dto.AgentResponseEnvelope{
		Success: true, TraceID: traceID, Language: agentCtx.Language, Scenario: "repair_audit",
		ScopeSummary: map[string]interface{}{"factory_id": targetFactoryID},
		Summary:      summary, RiskLevel: "high", ArtifactID: artifact.ID,
		EvidenceCount: len(analysisResult.Evidence), Data: analysisResult,
	}
	s.logUsage(session.ID, user.ID, "repair_audit", startTime)
	return res, nil
}

func (s *AgentService) AuditMaintenance(user model.User, req *dto.MaintenanceAuditRequest) (*dto.AgentResponseEnvelope, error) {
	startTime := time.Now()
	traceID := trace.GenerateTraceID()

	agentCtx, err := s.policy.DeriveAgentContext(user.ID, string(user.Role), req.Language)
	if err != nil {
		return nil, err
	}

	// Prevent system prompt override for non-admin users
	if req.SystemPrompt != "" && user.Role != "admin" {
		log.Printf("[AgentService] Security warning: Non-admin user %d tried to override system prompt", user.ID)
		req.SystemPrompt = ""
	}

	targetFactoryID := req.FactoryID
	if targetFactoryID == 0 && agentCtx.FactoryID != nil {
		targetFactoryID = *agentCtx.FactoryID
	}

	if err := s.policy.ValidateScope(agentCtx, &targetFactoryID); err != nil {
		return nil, err
	}

	analysisResult, err := s.maintenanceAnalyzer.Audit(req, user)
	if err != nil {
		return nil, err
	}

	summary := analysisResult.AuditSummary
	if s.llmClient != nil {
		p := req.SystemPrompt
		if p == "" {
			p = s.promptTool.BuildMaintenanceAuditPrompt(analysisResult.Anomalies, analysisResult.Evidence)
		} else {
			p = fmt.Sprintf("%s\n\n### 审计发现\n异常: %v\n证据: %v", p, analysisResult.Anomalies, analysisResult.Evidence)
		}
		resp, err := s.llmClient.ChatCompletion([]llm.Message{
			{Role: "system", Content: "你是一个专业的设备保养审计专家。"},
			{Role: "user", Content: p},
		})
		if err == nil && resp != "" {
			summary = resp
		}
	}

	inputSnap, _ := json.Marshal(req)
	resultJSON, _ := json.Marshal(analysisResult)
	session := &model.AgentSession{
		UserID: user.ID, Scenario: "maintenance_audit", FactoryID: &targetFactoryID,
		Language: agentCtx.Language, InputSnapshot: string(inputSnap), TraceID: traceID, Status: "completed",
	}
	_ = s.repo.CreateSession(session)

	artifact := &model.AgentArtifact{
		SessionID: session.ID, ArtifactType: "audit_report", Title: "设备保养合规审计报告",
		Summary: summary, ResultJSON: string(resultJSON), RiskLevel: "medium",
	}
	_ = s.repo.CreateArtifact(artifact)

	res := &dto.AgentResponseEnvelope{
		Success: true, TraceID: traceID, Language: agentCtx.Language, Scenario: "maintenance_audit",
		ScopeSummary: map[string]interface{}{"factory_id": targetFactoryID},
		Summary:      summary, RiskLevel: "medium", ArtifactID: artifact.ID,
		EvidenceCount: len(analysisResult.Evidence), Data: analysisResult,
	}
	s.logUsage(session.ID, user.ID, "maintenance_audit", startTime)
	return res, nil
}

func (s *AgentService) Analyze(user model.User, req *dto.AnalyzeRequest) (*dto.AgentResponseEnvelope, error) {
	startTime := time.Now()
	traceID := trace.GenerateTraceID()

	agentCtx, err := s.policy.DeriveAgentContext(user.ID, string(user.Role), req.Language)
	if err != nil {
		return nil, err
	}

	// Prevent system prompt override for non-admin users
	if req.SystemPrompt != "" && user.Role != "admin" {
		log.Printf("[AgentService] Security warning: Non-admin user %d tried to override system prompt", user.ID)
		req.SystemPrompt = ""
	}

	targetFactoryID := req.FactoryID
	if targetFactoryID == 0 && agentCtx.FactoryID != nil {
		targetFactoryID = *agentCtx.FactoryID
	}

	if err := s.policy.ValidateScope(agentCtx, &targetFactoryID); err != nil {
		return nil, err
	}

	// 1. Gather context based on the question (Entity extraction simplified for MVP)
	eqID := s.extractEquipmentID(req.Question, user)
	contextMap := make(map[string]interface{})

	if eqID != 1 {
		profile, _ := s.retrievalTool.GetEquipmentProfile(eqID, user)
		health, _ := s.GetEquipmentPrediction(eqID, user)
		failureStats, _ := s.repairTool.GetFailureStats(eqID, user)
		contextMap["equipment_profile"] = profile
		contextMap["equipment_health"] = health
		contextMap["failure_stats"] = failureStats
	}

	// 2. Generate summary via LLM
	summary := "已为您完成多维度分析。建议关注设备的 RUL 变化及维护成本趋势。"
	if s.llmClient != nil {
		p := req.SystemPrompt
		if p == "" {
			p = s.promptTool.BuildGenericAnalysisPrompt(req.Question, contextMap)
		} else {
			p = fmt.Sprintf("%s\n\n### 补充背景\n%v", p, contextMap)
		}

		resp, err := s.llmClient.ChatCompletion([]llm.Message{
			{Role: "system", Content: "你是一个顶级的工业资产战略分析师。"},
			{Role: "user", Content: p},
		})
		if err == nil && resp != "" {
			summary = resp
		}
	}

	analysisData := dto.AnalyzeData{
		KeyFindings: []string{},
		Evidence:    []dto.EvidenceItem{},
	}

	if health, ok := contextMap["equipment_health"].(map[string]interface{}); ok {
		if rul, ok := health["rul"].(*dto.RULPrediction); ok && rul.EstimatedRULDays < 10 {
			analysisData.KeyFindings = append(analysisData.KeyFindings, fmt.Sprintf("设备剩余寿命仅剩 %d 天，存在停机风险", rul.EstimatedRULDays))
			analysisData.Evidence = append(analysisData.Evidence, dto.EvidenceItem{
				EvidenceType: "prediction", Title: "RUL 预测", Excerpt: fmt.Sprintf("预计剩余寿命: %d天", rul.EstimatedRULDays), Score: 0.95,
			})
		}
	}

	if stats, ok := contextMap["failure_stats"].(map[string]interface{}); ok {
		if count, ok := stats["repair_count"].(int); ok && count > 5 {
			analysisData.KeyFindings = append(analysisData.KeyFindings, "近期维修频率较高，建议核查根本原因")
		}
	}

	if len(analysisData.KeyFindings) == 0 {
		analysisData.KeyFindings = append(analysisData.KeyFindings, "设备运行状况平稳", "未发现近期异常趋势")
	}

	inputSnap, _ := json.Marshal(req)
	resultJSON, _ := json.Marshal(analysisData)
	session := &model.AgentSession{
		UserID: user.ID, Scenario: "analysis", FactoryID: &targetFactoryID,
		Language: agentCtx.Language, InputSnapshot: string(inputSnap), TraceID: traceID, Status: "completed",
	}
	_ = s.repo.CreateSession(session)

	artifact := &model.AgentArtifact{
		SessionID: session.ID, ArtifactType: "analysis_result", Title: "深度业务分析报告",
		Summary: summary, ResultJSON: string(resultJSON), RiskLevel: "medium",
	}
	_ = s.repo.CreateArtifact(artifact)

	res := &dto.AgentResponseEnvelope{
		Success: true, TraceID: traceID, Language: agentCtx.Language, Scenario: "analysis",
		ScopeSummary: map[string]interface{}{"factory_id": targetFactoryID, "equipment_id": eqID},
		Summary:      summary, RiskLevel: "medium", ArtifactID: artifact.ID,
		EvidenceCount: len(analysisData.Evidence), Data: analysisData,
	}
	s.logUsage(session.ID, user.ID, "analysis", startTime)
	return res, nil
}

func (s *AgentService) GetEquipmentPrediction(equipmentID uint, user model.User) (map[string]interface{}, error) {
	// Web端调用，使用真实用户权限进行隔离校验
	rul, _ := s.predictiveAnalyzer.PredictRUL(equipmentID, user)
	tco, _ := s.predictiveAnalyzer.CalculateTCO(equipmentID, user)
	symptoms, _ := s.predictiveAnalyzer.DetectSymptoms(equipmentID, user)

	return map[string]interface{}{
		"rul":      rul,
		"tco":      tco,
		"symptoms": symptoms,
	}, nil
}
