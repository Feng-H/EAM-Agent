package service

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/ems/backend/internal/agent/dto"
	"github.com/ems/backend/internal/authz"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/pkg/config"
	"github.com/ems/backend/pkg/database"
	"github.com/ems/backend/pkg/llm"

	"github.com/ems/backend/pkg/trace"
)

// =====================================================
// Phase 2: Chat & Conversational Logic
// =====================================================

func (s *AgentService) Chat(user model.User, req *dto.ChatRequest) (*dto.ChatResponse, error) {
	startTime := time.Now()
	traceID := trace.GenerateTraceID()

	// 1. 获取或创建对话
	var convID = req.ConversationID
	if convID == 0 {
		title := req.Message
		runes := []rune(title)
		if len(runes) > 30 {
			title = string(runes[:27]) + "..."
		}
		newConv := &model.AgentConversation{
			UserID: user.ID,
			Title:  title,
		}
		if err := s.repo.CreateConversation(newConv); err != nil {
			log.Printf("[AgentService] Failed to create conversation: %v", err)
			return nil, err
		}
		convID = newConv.ID
	}

	// 2. 持久化用户消息
	_ = s.repo.CreateMessage(&model.AgentMessage{ConversationID: convID, Role: "user", Content: req.Message})

	// 3. 注入用户个性化经验 (Milestone P)
	activeExps, _ := s.repo.ListActiveExperiences(user.ID)
	expContext := ""
	if len(activeExps) > 0 {
		expContext = "\n### 用户偏好与历史经验反馈\n"
		for _, e := range activeExps {
			expContext += fmt.Sprintf("- [%s]: %s\n", e.Category, e.Content)
		}
	}

	// 4. 意图识别与技能匹配 (Milestone N)
	matchedSkills, _ := s.repo.MatchSkills(req.Message, 1)
	var reply string
	var skillID string

	if len(matchedSkills) > 0 {
		skill := matchedSkills[0]
		skillID = fmt.Sprintf("%d", skill.ID)
		res, err := s.ExecuteSkill(user, &skill, req)
		if err == nil {
			reply = res.Summary + expContext
		}
	}

	// 5. 退回到标准对话
	if reply == "" {
		history, _ := s.repo.GetMessagesByConversationID(convID)

		// Context retrieval: Find relevant equipment or knowledge
		eqID := s.extractEquipmentID(req.Message, user)
		businessContext := ""
		if eqID != 1 { // If a specific equipment was found
			profile, _ := s.retrievalTool.GetEquipmentProfile(eqID, user)
			health, _ := s.GetEquipmentPrediction(eqID, user)
			profileJSON, _ := json.Marshal(profile)
			healthJSON, _ := json.Marshal(health)
			businessContext += fmt.Sprintf("\n### 当前讨论的设备上下文\n基础信息: %s\n健康分析: %s\n", profileJSON, healthJSON)
		}

		// Retrieve relevant knowledge
		knowledge, _ := s.retrievalTool.SearchManualKnowledge(req.Message, nil, user)
		if len(knowledge) > 0 {
			businessContext += "\n### 相关知识参考\n"
			for i, k := range knowledge {
				if i >= 2 {
					break
				}
				businessContext += fmt.Sprintf("- [%s]: %s\n", k.Title, k.Excerpt)
			}
		}

		llmMsgs := []llm.Message{
			{Role: "system", Content: "你是一个顶级的工业资产战略专家。你拥有‘L4 级主动洞察’权限，可以基于全生命周期成本 (TCO)、资产退役 ROI 评价、剩余健康寿命 (RUL) 和亚健康故障征兆进行跨维度的深度分析。请使用中文回答，结论必须引用系统中的财务与技术证据。" + expContext + businessContext},
		}

		// Prevent system prompt override for non-admin users
		if req.SystemPrompt != "" {
			if user.Role == "admin" {
				llmMsgs[0].Content = req.SystemPrompt
			} else {
				log.Printf("[AgentService] Security warning: Non-admin user %d tried to override chat system prompt", user.ID)
			}
		}

		startIdx := 0
		if len(history) > 10 {
			startIdx = len(history) - 10
		}
		for _, m := range history[startIdx:] {
			llmMsgs = append(llmMsgs, llm.Message{Role: m.Role, Content: m.Content})
		}

		if s.llmClient != nil {
			var err error
			reply, err = s.llmClient.ChatCompletion(llmMsgs)
			if err != nil {
				reply = "抱歉，分析过程中出现了点问题：" + err.Error()
			}
		} else {
			reply = "（预览模式）收到了您的消息：\"" + req.Message + "\"。目前 LLM 服务未配置。"
		}
	}

	// 6. 持久化助手消息
	_ = s.repo.CreateMessage(&model.AgentMessage{ConversationID: convID, Role: "assistant", Content: reply, SkillID: skillID})

	// 7. 异步触发反思与学习 (Milestone L, O & P)
	go s.ReflectAndLearn(convID, user.ID)

	// 8. 记录使用情况
	s.logUsage(convID, user.ID, "chat", startTime)

	return &dto.ChatResponse{
		ConversationID: convID, Reply: reply, TraceID: traceID,
		SuggestedActions: []string{"查看维修历史", "运行故障诊断", "查询备件库存"},
	}, nil
}

func (s *AgentService) ListConversations(userID uint, limit int) ([]dto.ConversationResponse, error) {
	convs, err := s.repo.ListConversationsByUserID(userID, limit)
	if err != nil {
		return nil, err
	}
	results := make([]dto.ConversationResponse, len(convs))
	for i, c := range convs {
		results[i] = dto.ConversationResponse{
			ID: c.ID, Title: c.Title, Status: c.Status, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
		}
	}
	return results, nil
}

func (s *AgentService) extractEquipmentID(message string, user model.User) uint {
	var equipments []model.Equipment
	// Load all equipment for context matching. In a real system, use semantic search or NER.
	// Filter by factory at query level for efficiency
	query := database.GetDB().Joins("JOIN workshops ON workshops.id = equipment.workshop_id")
	if ids := authz.FactoryIDs(user); ids != nil {
		query = query.Where("workshops.factory_id IN ?", ids)
	}

	if err := query.Find(&equipments).Error; err != nil {
		return 1
	}

	for _, eq := range equipments {
		if strings.Contains(message, eq.Code) || (eq.Name != "" && strings.Contains(message, eq.Name)) {
			return eq.ID
		}
	}

	return 1 // Default fallback
}

func (s *AgentService) GetConversation(id uint, userID uint, role string) (*dto.ConversationResponse, error) {
	conv, err := s.repo.GetConversationByID(id)
	if err != nil {
		return nil, err
	}

	// Ownership check
	if role != "admin" && conv.UserID != userID {
		return nil, fmt.Errorf("permission denied: unauthorized access to conversation")
	}

	res := &dto.ConversationResponse{
		ID: conv.ID, Title: conv.Title, Status: conv.Status, CreatedAt: conv.CreatedAt, UpdatedAt: conv.UpdatedAt,
	}
	for _, m := range conv.Messages {
		res.Messages = append(res.Messages, dto.MessageItem{
			ID: m.ID, Role: m.Role, Content: m.Content, CreatedAt: m.CreatedAt,
		})
	}
	return res, nil
}

// =====================================================
// Phase 2: Skill Management
// =====================================================

func (s *AgentService) logUsage(sessionID, userID uint, scenario string, startTime time.Time) {
	duration := time.Since(startTime).Milliseconds()
	modelName := config.Cfg.LLM.Model
	if modelName == "" {
		modelName = "rule-based"
	}
	usage := &model.AgentUsage{
		SessionID: sessionID, UserID: userID, Scenario: scenario, Model: modelName, ResponseTimeMs: duration,
	}
	if err := s.repo.CreateUsage(usage); err != nil {
		log.Printf("[AgentService] Failed to create usage record: %v", err)
	}
}
