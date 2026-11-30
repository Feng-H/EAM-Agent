package service

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/ems/backend/internal/authz"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/pkg/database"
	"github.com/ems/backend/pkg/llm"
)

// =====================================================
// Phase 2: Proactive Notification Logic
// =====================================================

func (s *AgentService) Subscribe(userID uint, pushType string, enabled bool, scope any, webhookURL string) error {
	scopeJSON, _ := json.Marshal(scope)

	// Check if already exists
	db := database.GetDB()
	var sub model.AgentPushSubscription
	err := db.Where("user_id = ? AND push_type = ?", userID, pushType).First(&sub).Error

	if err == nil {
		// Update
		sub.Enabled = enabled
		sub.Scope = string(scopeJSON)
		sub.WebhookURL = webhookURL
		return db.Save(&sub).Error
	}

	// Create
	sub = model.AgentPushSubscription{
		UserID: userID, PushType: pushType, Enabled: enabled, Scope: string(scopeJSON),
		WebhookURL: webhookURL,
	}
	return db.Create(&sub).Error
}

func (s *AgentService) ListSubscriptions(userID uint) ([]model.AgentPushSubscription, error) {
	db := database.GetDB()
	var subs []model.AgentPushSubscription
	err := db.Where("user_id = ?", userID).Find(&subs).Error
	return subs, err
}

func (s *AgentService) NotifyEvent(eventType string, targetID uint, context map[string]interface{}) {
	// 1. 查找所有启用且类型匹配的订阅
	var subs []model.AgentPushSubscription
	database.GetDB().Preload("User").Where("push_type = ? AND enabled = ?", eventType, true).Find(&subs)

	for _, sub := range subs {
		// 2. 为每个订阅用户执行权限与范围校验
		user := model.User{}
		if sub.UserID > 0 {
			database.GetDB().First(&user, sub.UserID)
		} else {
			continue
		}

		// 检查设备是否属于该用户的工厂范围
		var equipment model.Equipment
		if err := database.GetDB().Joins("JOIN workshops ON workshops.id = equipment.workshop_id").First(&equipment, targetID).Error; err != nil {
			continue
		}
		{
			var workshop model.Workshop
			database.GetDB().First(&workshop, equipment.WorkshopID)
			if !authz.CanAccessFactory(user, workshop.FactoryID) {
				continue // 跨工厂，跳过此订阅者
			}
		}

		// 3. 在用户上下文中执行分析 (确保 RUL/TCO 等逻辑应用了正确的工厂参数，且报错能被捕捉)
		prediction, err := s.predictiveAnalyzer.PredictRUL(targetID, user)
		if err != nil || prediction.EstimatedRULDays >= 7 {
			continue
		}

		// 4. 创建 Artifact (如果尚未为此事件创建，或需要个性化)
		// 注意：实际生产中可能需要一个缓存避免重复创建完全一样的 Artifact，这里简化为每人一个或共享
		artifact := &model.AgentArtifact{
			ArtifactType: "proactive_push",
			Title:        "设备停机风险预警",
			Summary:      fmt.Sprintf("Agent 自动巡检发现风险：设备【%s】预计剩余健康寿命仅剩 %d 天，建议立即干预。", equipment.Name, prediction.EstimatedRULDays),
			ResultJSON:   "{\"prediction\": \"high_risk\"}",
			RiskLevel:    "high",
		}
		_ = s.repo.CreateArtifact(artifact)

		// 5. 投递
		go s.deliverPush(sub, artifact)
	}
}

func (s *AgentService) deliverPush(sub model.AgentPushSubscription, artifact *model.AgentArtifact) {
	payload := map[string]interface{}{
		"event":       "agent_alert",
		"artifact_id": artifact.ID,
		"title":       artifact.Title,
		"summary":     artifact.Summary,
		"risk_level":  artifact.RiskLevel,
		"timestamp":   time.Now().Unix(),
	}
	body, _ := json.Marshal(payload)

	logRecord := &model.AgentPushLog{
		SubscriptionID: sub.ID,
		ArtifactID:     artifact.ID,
		Payload:        string(body),
		Status:         "pending",
	}
	database.GetDB().Create(logRecord)

	if sub.WebhookURL != "" {
		req, _ := http.NewRequest("POST", sub.WebhookURL, strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-EMS-Event", "agent_alert")
		// Future: Sign payload with sub.Secret

		client := &http.Client{Timeout: 10 * time.Second}
		resp, err := client.Do(req)

		now := time.Now()
		if err != nil {
			logRecord.Status = "failed"
			logRecord.ErrorMessage = err.Error()
		} else {
			defer resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				logRecord.Status = "success"
				logRecord.DeliveredAt = &now
			} else {
				logRecord.Status = "failed"
				logRecord.ErrorMessage = fmt.Sprintf("HTTP %d", resp.StatusCode)
			}
		}
		database.GetDB().Save(logRecord)
	}
}

func (s *AgentService) ReflectAndLearn(convID uint, userID uint) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[AgentService] PANIC in ReflectAndLearn (conv=%d, user=%d): %v", convID, userID, r)
		}
	}()

	if s.llmClient == nil {
		return
	}
	history, err := s.repo.GetMessagesByConversationID(convID)
	if err != nil || len(history) < 2 {
		return
	}
	s.asyncExtractKnowledge(history, convID)
	s.asyncExtractSkill(history, convID)
	s.asyncCollectExperience(history, userID)
}

func (s *AgentService) asyncCollectExperience(history []model.AgentMessage, userID uint) {}

func (s *AgentService) asyncExtractKnowledge(history []model.AgentMessage, convID uint) {
	p := s.promptTool.BuildKnowledgeExtractionPrompt(history)
	resp, err := s.llmClient.ChatCompletion([]llm.Message{
		{Role: "system", Content: "你是一个专业的工业设备知识专家。"},
		{Role: "user", Content: p},
	})
	if err != nil {
		log.Printf("[AgentService] LLM request failed in asyncExtractKnowledge: %v", err)
		return
	}
	if resp == "" {
		return
	}
	var extracted struct {
		Title      string  `json:"title"`
		Type       string  `json:"type"`
		Summary    string  `json:"summary"`
		Details    any     `json:"details"`
		Confidence float64 `json:"confidence"`
	}
	if err := json.Unmarshal([]byte(resp), &extracted); err == nil && extracted.Title != "" {
		detailsJSON, _ := json.Marshal(extracted.Details)
		knowledge := &model.AgentKnowledge{
			ID: fmt.Sprintf("k_%d_%d", convID, time.Now().Unix()), Title: extracted.Title, Type: extracted.Type, Summary: extracted.Summary,
			Details: string(detailsJSON), Confidence: extracted.Confidence, Status: "draft", CreatedBy: fmt.Sprintf("agent:conv_%d", convID),
		}
		_ = s.repo.CreateKnowledge(knowledge)
	}
}

func (s *AgentService) asyncExtractSkill(history []model.AgentMessage, convID uint) {
	p := s.promptTool.BuildSkillExtractionPrompt(history)
	resp, err := s.llmClient.ChatCompletion([]llm.Message{
		{Role: "system", Content: "你是一个资深的工业诊断专家。"},
		{Role: "user", Content: p},
	})
	if err != nil {
		log.Printf("[AgentService] LLM request failed in asyncExtractSkill: %v", err)
		return
	}
	if resp == "" {
		return
	}
	var extracted struct {
		Name                string   `json:"name"`
		Description         string   `json:"description"`
		ApplicableScenarios []string `json:"applicable_scenarios"`
		Steps               []any    `json:"steps"`
	}
	if err := json.Unmarshal([]byte(resp), &extracted); err == nil && extracted.Name != "" {
		appSce, _ := json.Marshal(extracted.ApplicableScenarios)
		steps, _ := json.Marshal(extracted.Steps)
		skill := &model.AgentSkill{
			Name: extracted.Name, Description: extracted.Description, ApplicableScenarios: string(appSce), Steps: string(steps),
			Status: "draft",
		}
		skill.CreatedBy = fmt.Sprintf("agent:conv_%d", convID)
		_ = s.repo.CreateSkill(skill)
	}
}
