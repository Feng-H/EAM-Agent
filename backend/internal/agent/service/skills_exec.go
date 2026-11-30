package service

import (
	"encoding/json"
	"fmt"
	"log"

	"github.com/ems/backend/internal/agent/dto"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/pkg/llm"
)

// =====================================================
// Phase 2: Skill Management
// =====================================================

func (s *AgentService) CreateSkill(req *dto.CreateSkillRequest) (*dto.SkillResponse, error) {
	appTo, _ := json.Marshal(req.ApplicableTo)
	appSce, _ := json.Marshal(req.ApplicableScenarios)
	steps, _ := json.Marshal(req.Steps)
	skill := &model.AgentSkill{
		Name: req.Name, Description: req.Description, ApplicableTo: string(appTo),
		ApplicableScenarios: string(appSce), Steps: string(steps), Status: "draft",
	}
	if err := s.repo.CreateSkill(skill); err != nil {
		return nil, err
	}
	return s.mapSkillToResponse(skill), nil
}

func (s *AgentService) ListSkills(status string, query string) ([]dto.SkillResponse, error) {
	skills, err := s.repo.ListSkills(status, query, 100)
	if err != nil {
		return nil, err
	}
	results := make([]dto.SkillResponse, len(skills))
	for i, sk := range skills {
		results[i] = *s.mapSkillToResponse(&sk)
	}
	return results, nil
}

func (s *AgentService) ExecuteSkill(user model.User, skill *model.AgentSkill, req *dto.ChatRequest) (*dto.AgentResponseEnvelope, error) {
	if s.llmClient == nil {
		return nil, fmt.Errorf("LLM service not configured")
	}

	// 1. 获取所有可用工具并映射为 LLM 工具格式
	toolDefs := s.toolRegistry.List(user)
	llmTools := make([]llm.Tool, len(toolDefs))
	for i, def := range toolDefs {
		llmTools[i] = s.mapToolToLLM(def)
	}

	// 2. 提取上下文：设备 ID
	eqID := s.extractEquipmentID(req.Message, user)

	// 3. 准备 SOP 建议
	var suggestedSteps []any
	_ = json.Unmarshal([]byte(skill.Steps), &suggestedSteps)
	stepsJSON, _ := json.Marshal(suggestedSteps)

	// 4. 构建初始 System Prompt
	systemPrompt := fmt.Sprintf(`你是一个专业的工业设备管理助手，正在执行预定义的分析技能：【%s】。
技能描述：%s
建议的操作流程（SOP）：%s

除了 SOP 中提到的工具，你还可以使用 【sql_data_analyst】 工具来执行灵活的数据分析。
可供查询的表结构：
1. equipments: 设备表 (id, code, name, model, status, workshop_id)
2. repair_orders: 报修单 (id, equipment_id, fault_description, status, priority, created_at)
3. maintenance_tasks: 保养任务 (id, equipment_id, status, scheduled_date, actual_hours)
4. workshops/factories: 车间/工厂关系

请根据用户的需求和建议的 SOP，自主决定调用哪些工具。
收集完证据后，请给出一份专业的中文分析摘要。`, skill.Name, skill.Description, string(stepsJSON))

	messages := []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: req.Message},
	}

	evidence := []dto.EvidenceItem{}
	maxIterations := 10

	// 工具元数据映射，用于美化证据标题
	toolMetadata := map[string]struct {
		Type  string
		Title string
	}{
		"get_equipment_profile":         {"equipment_profile", "设备基础信息"},
		"get_failure_stats":             {"failure_stats", "故障统计分析"},
		"get_cost_analysis":             {"cost_analysis", "维修成本分析"},
		"get_maintenance_compliance":    {"maintenance_compliance", "保养合规性评估"},
		"predict_remaining_life":        {"prediction", "RUL 剩余健康寿命预测"},
		"detect_symptoms":               {"symptoms", "设备亚健康征兆识别"},
		"get_tco_analysis":              {"tco", "资产总持有成本(TCO)分析"},
		"get_retirement_recommendation": {"retirement", "资产退役与投资决策建议"},
		"search_equipment":              {"equipment_search", "设备搜索结果"},
		"get_equipment_health":          {"health_analysis", "设备健康分析"},
	}

	for i := 0; i < maxIterations; i++ {
		resp, err := s.llmClient.ChatWithTools(messages, llmTools)
		if err != nil {
			log.Printf("[AgentService] LLM ChatWithTools failed in ExecuteSkill: %v", err)
			return nil, fmt.Errorf("LLM 服务响应失败: %v", err)
		}

		// 将 LLM 的回复添加到对话历史
		messages = append(messages, *resp)

		// 如果没有工具调用，说明 LLM 给出了最终回答
		if len(resp.ToolCalls) == 0 {
			return &dto.AgentResponseEnvelope{
				Success: true, Scenario: "skill_execution", Summary: resp.Content, EvidenceCount: len(evidence),
				Data: map[string]interface{}{
					"skill_id":       skill.ID,
					"skill_name":     skill.Name,
					"evidence":       evidence,
					"final_messages": messages, // 可选，用于前端展示过程
				},
			}, nil
		}

		// 处理工具调用
		for _, tc := range resp.ToolCalls {
			var args map[string]interface{}
			if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
				log.Printf("[AgentService] Failed to unmarshal tool arguments: %v", err)
				messages = append(messages, llm.Message{
					Role: "tool", ToolCallID: tc.ID, Content: fmt.Sprintf("Error: Invalid arguments: %v", err),
				})
				continue
			}

			// 启发式：如果工具需要 equipment_id 但 LLM 没提供，且我们有识别到的 eqID
			if _, ok := args["equipment_id"]; !ok && eqID != 1 {
				// 检查工具定义中是否包含 equipment_id
				if tEntry, ok := s.toolRegistry.GetTool(tc.Function.Name); ok {
					if schema, ok := tEntry.Definition.InputSchema.(map[string]interface{}); ok {
						if props, ok := schema["properties"].(map[string]interface{}); ok {
							if _, ok := props["equipment_id"]; ok {
								args["equipment_id"] = eqID
							}
						}
					}
				}
			}

			// 执行工具
			res, err := s.toolRegistry.Call(tc.Function.Name, user, args, nil)
			if err != nil {
				log.Printf("[AgentService] Tool call failed: %s, err: %v", tc.Function.Name, err)
				messages = append(messages, llm.Message{
					Role: "tool", ToolCallID: tc.ID, Content: fmt.Sprintf("Error: %v", err),
				})
				continue
			}

			// 将工具结果添加到对话历史
			resJSON, _ := json.Marshal(res)
			messages = append(messages, llm.Message{
				Role: "tool", ToolCallID: tc.ID, Content: string(resJSON),
			})

			// 收集证据 (只记录只读工具)
			if tEntry, ok := s.toolRegistry.GetTool(tc.Function.Name); ok && tEntry.IsReadOnly {
				if tc.Function.Name == "search_manual_knowledge" {
					if evs, ok := res.([]dto.EvidenceItem); ok {
						evidence = append(evidence, evs...)
					}
				} else if tc.Function.Name == "get_failure_distribution" {
					if auditData, ok := res.(*dto.RepairAuditData); ok {
						evidence = append(evidence, auditData.Evidence...)
					}
				} else {
					title := fmt.Sprintf("工具调用: %s", tc.Function.Name)
					eType := "tool_result"
					if meta, ok := toolMetadata[tc.Function.Name]; ok {
						title = meta.Title
						eType = meta.Type
					}
					evidence = append(evidence, dto.EvidenceItem{
						EvidenceType: eType,
						Title:        title,
						Excerpt:      string(resJSON),
						Score:        0.9,
					})
				}
			}
		}
	}

	return nil, fmt.Errorf("达到最大迭代次数限制，分析未能完成")
}

func (s *AgentService) GetSkill(id uint) (*dto.SkillResponse, error) {
	skill := s.repo.GetSkillByID(id)
	if skill == nil {
		return nil, fmt.Errorf("skill not found")
	}
	return s.mapSkillToResponse(skill), nil
}

func (s *AgentService) UpdateSkill(id uint, req *dto.UpdateSkillRequest) (*dto.SkillResponse, error) {
	skill := s.repo.GetSkillByID(id)
	if skill == nil {
		return nil, fmt.Errorf("skill not found")
	}
	if req.Name != "" {
		skill.Name = req.Name
	}
	if req.Description != "" {
		skill.Description = req.Description
	}
	if req.Status != "" {
		skill.Status = req.Status
	}
	if req.ApplicableTo != nil {
		appTo, _ := json.Marshal(req.ApplicableTo)
		skill.ApplicableTo = string(appTo)
	}
	if req.ApplicableScenarios != nil {
		appSce, _ := json.Marshal(req.ApplicableScenarios)
		skill.ApplicableScenarios = string(appSce)
	}
	if req.Steps != nil {
		steps, _ := json.Marshal(req.Steps)
		skill.Steps = string(steps)
	}
	if err := s.repo.UpdateSkill(skill); err != nil {
		return nil, err
	}
	return s.mapSkillToResponse(skill), nil
}

// =====================================================
// Phase 2: Proactive Notification Logic
// =====================================================

func (s *AgentService) mapSkillToResponse(sk *model.AgentSkill) *dto.SkillResponse {
	var appTo, appSce []string
	var steps []any
	_ = json.Unmarshal([]byte(sk.ApplicableTo), &appTo)
	_ = json.Unmarshal([]byte(sk.ApplicableScenarios), &appSce)
	_ = json.Unmarshal([]byte(sk.Steps), &steps)
	return &dto.SkillResponse{
		ID: sk.ID, Name: sk.Name, Description: sk.Description, ApplicableTo: appTo, ApplicableScenarios: appSce,
		Steps: steps, Version: sk.Version, Status: sk.Status, UsageCount: sk.UsageCount, SuccessRate: sk.SuccessRate, CreatedAt: sk.CreatedAt,
	}
}

func (s *AgentService) mapToolToLLM(toolDef dto.ToolDefinition) llm.Tool {
	return llm.Tool{
		Type: "function",
		Function: struct {
			Name        string      `json:"name"`
			Description string      `json:"description"`
			Parameters  interface{} `json:"parameters"`
		}{
			Name:        toolDef.Name,
			Description: toolDef.Description,
			Parameters:  toolDef.InputSchema,
		},
	}
}
