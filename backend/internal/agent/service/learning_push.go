package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/ems/backend/internal/authz"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/pkg/llm"
)

// =====================================================
// Phase 2: Proactive Notification Logic
// =====================================================

func (s *AgentService) Subscribe(userID uint, pushType string, enabled bool, scope any, webhookURL string, secret string) error {
	scopeJSON, _ := json.Marshal(scope)

	// Check if already exists
	db := agentDB()
	var sub model.AgentPushSubscription
	err := db.Where("user_id = ? AND push_type = ?", userID, pushType).First(&sub).Error

	if err == nil {
		// Update
		sub.Enabled = enabled
		sub.Scope = string(scopeJSON)
		sub.WebhookURL = webhookURL
		if secret != "" {
			sub.Secret = secret
		}
		return db.Save(&sub).Error
	}

	// Create
	sub = model.AgentPushSubscription{
		UserID: userID, PushType: pushType, Enabled: enabled, Scope: string(scopeJSON),
		WebhookURL: webhookURL, Secret: secret,
	}
	return db.Create(&sub).Error
}

func (s *AgentService) ListSubscriptions(userID uint) ([]model.AgentPushSubscription, error) {
	db := agentDB()
	var subs []model.AgentPushSubscription
	err := db.Where("user_id = ?", userID).Find(&subs).Error
	return subs, err
}

func extractUintValue(v interface{}) uint {
	switch val := v.(type) {
	case uint:
		return val
	case int:
		if val > 0 {
			return uint(val)
		}
	case int64:
		if val > 0 {
			return uint(val)
		}
	case float64:
		if val > 0 {
			return uint(val)
		}
	}
	return 0
}

type outboundEventMessage struct {
	Title     string
	Summary   string
	RiskLevel string
}

func (s *AgentService) NotifyEvent(eventType string, targetID uint, context map[string]interface{}) {
	db := agentDB()
	var subs []model.AgentPushSubscription
	db.Where("push_type = ? AND enabled = ?", eventType, true).Find(&subs)
	if len(subs) == 0 {
		return
	}

	for _, sub := range subs {
		if sub.UserID == 0 {
			continue
		}
		var user model.User
		if err := db.First(&user, sub.UserID).Error; err != nil {
			continue
		}

		// Factory scope check: either from context["factory_id"] or from equipment targetID
		factoryID := extractUintValue(context["factory_id"])
		if factoryID == 0 && targetID > 0 {
			var equip model.Equipment
			if err := db.First(&equip, targetID).Error; err == nil {
				var ws model.Workshop
				if err := db.First(&ws, equip.WorkshopID).Error; err == nil {
					factoryID = ws.FactoryID
				}
			}
		}
		if factoryID > 0 && !authz.CanAccessFactory(user, factoryID) {
			continue
		}

		msg := s.buildOutboundEventMessage(eventType, targetID, user, context)
		if msg == nil {
			continue
		}
		go s.deliverPush(sub, eventType, targetID, msg)
	}
}

func (s *AgentService) buildOutboundEventMessage(eventType string, targetID uint, user model.User, ctx map[string]interface{}) *outboundEventMessage {
	title, _ := ctx["title"].(string)
	summary, _ := ctx["summary"].(string)
	riskLevel, _ := ctx["risk_level"].(string)
	if riskLevel == "" {
		riskLevel = "medium"
	}

	switch eventType {
	case "predictive_maintenance":
		var equipment model.Equipment
		if err := agentDB().First(&equipment, targetID).Error; err != nil {
			return nil
		}
		prediction, err := s.predictiveAnalyzer.PredictRUL(targetID, user)
		if err != nil || prediction.EstimatedRULDays >= 7 {
			return nil
		}
		return &outboundEventMessage{
			Title:     "设备停机风险预警",
			Summary:   fmt.Sprintf("Agent 自动巡检发现风险：设备【%s】预计剩余健康寿命仅剩 %d 天，建议立即干预。", equipment.Name, prediction.EstimatedRULDays),
			RiskLevel: "high",
		}
	case "ng_inspection":
		if title == "" {
			title = "点检异常 (NG) 告警"
		}
		if summary == "" {
			summary = fmt.Sprintf("设备 #%d 点检发现异常项，已触发维修流程。", targetID)
		}
		riskLevel = "high"
	case "repair_request":
		if title == "" {
			title = "新维修工单通知"
		}
		if summary == "" {
			summary = fmt.Sprintf("设备 #%d 新增维修工单，请及时响应处理。", targetID)
		}
	case "low_stock":
		if title == "" {
			title = "备件低库存预警"
		}
		if summary == "" {
			summary = fmt.Sprintf("备件 #%d 库存低于安全阈值，请及时申购补货。", targetID)
		}
	case "sla_timeout":
		if title == "" {
			title = "工单 SLA 超时升级"
		}
		if summary == "" {
			summary = fmt.Sprintf("工单 #%d 已超出 SLA 处理时限，请主管/工程师介入。", targetID)
		}
		riskLevel = "high"
	case "agent_proposal":
		if title == "" {
			title = "Agent 操作提案待确认"
		}
		if summary == "" {
			summary = fmt.Sprintf("Agent 发起了一项操作提案 (#%d)，请审核确认。", targetID)
		}
	default:
		if title == "" || summary == "" {
			return nil
		}
	}

	return &outboundEventMessage{
		Title:     title,
		Summary:   summary,
		RiskLevel: riskLevel,
	}
}

func (s *AgentService) deliverPush(sub model.AgentPushSubscription, eventType string, targetID uint, msg *outboundEventMessage) {
	if eventType == "" {
		eventType = "agent_alert"
	}
	payload := map[string]interface{}{
		"event":      eventType,
		"target_id":  targetID,
		"title":      msg.Title,
		"summary":    msg.Summary,
		"risk_level": msg.RiskLevel,
		"timestamp":  time.Now().Unix(),
	}
	body, _ := json.Marshal(payload)

	logRecord := &model.AgentPushLog{
		SubscriptionID: sub.ID,
		ArtifactID:     0,
		Payload:        string(body),
		Status:         "pending",
	}
	db := agentDB()
	if err := db.Create(logRecord).Error; err != nil {
		log.Printf("[AgentService] failed to create AgentPushLog: %v", err)
		return
	}

	if sub.WebhookURL != "" {
		req, err := http.NewRequest("POST", sub.WebhookURL, strings.NewReader(string(body)))
		if err != nil {
			logRecord.Status = "failed"
			logRecord.ErrorMessage = err.Error()
			db.Save(logRecord)
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-EMS-Event", eventType)
		if sub.Secret != "" {
			mac := hmac.New(sha256.New, []byte(sub.Secret))
			mac.Write(body)
			req.Header.Set("X-EMS-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		}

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
		db.Save(logRecord)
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
}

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
