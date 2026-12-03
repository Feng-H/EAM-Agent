package service

import (
	"log"

	"github.com/ems/backend/internal/agent/analyzer"
	"github.com/ems/backend/internal/agent/dto"
	"github.com/ems/backend/internal/agent/policy"
	"github.com/ems/backend/internal/agent/prompt"
	"github.com/ems/backend/internal/agent/repository"
	"github.com/ems/backend/internal/agent/tool"
	"github.com/ems/backend/pkg/config"
	"github.com/ems/backend/pkg/database"
	"github.com/ems/backend/pkg/llm"
)

type AgentService struct {
	repo   repository.IAgentRepository
	policy *policy.PolicyService

	// Tool Registry
	toolRegistry *tool.ToolRegistry

	// Tools (Legacy & Internal)
	retrievalTool   *tool.RetrievalTool
	maintenanceTool *tool.MaintenanceTool
	repairTool      *tool.RepairTool
	promptTool      *prompt.PromptTool

	// LLM
	llmClient llm.LLMClient

	// Analyzers
	maintenanceAnalyzer *analyzer.MaintenanceAnalyzer
	repairAuditAnalyzer *analyzer.RepairAuditAnalyzer
	predictiveAnalyzer  *analyzer.PredictiveAnalyzer
	sqlAnalystTool      *tool.SQLAnalystTool
}

func NewAgentService() *AgentService {
	repo := repository.NewDBAgentRepository(database.GetDB())

	retrievalTool := tool.NewRetrievalTool(repo)
	maintenanceTool := tool.NewMaintenanceTool()
	repairTool := tool.NewRepairTool()

	var llmClient llm.LLMClient
	if config.Cfg.LLM.APIKey != "" {
		llmClient = llm.NewOpenAIClient(config.Cfg.LLM.BaseURL, config.Cfg.LLM.APIKey, config.Cfg.LLM.Model)
		log.Printf("[AgentService] LLM client initialized (Provider: %s, Model: %s)", config.Cfg.LLM.Provider, config.Cfg.LLM.Model)
	} else {
		log.Printf("[AgentService] Warning: LLM API key is empty, AI features will be disabled")
	}

	svc := &AgentService{
		repo:                repo,
		policy:              policy.NewPolicyService(),
		toolRegistry:        tool.NewToolRegistry(),
		retrievalTool:       retrievalTool,
		maintenanceTool:     maintenanceTool,
		repairTool:          repairTool,
		sqlAnalystTool:      tool.NewSQLAnalystTool(),
		promptTool:          prompt.NewPromptTool(),
		llmClient:           llmClient,
		maintenanceAnalyzer: analyzer.NewMaintenanceAnalyzer(retrievalTool, maintenanceTool),
		repairAuditAnalyzer: analyzer.NewRepairAuditAnalyzer(retrievalTool, repairTool),
		predictiveAnalyzer:  analyzer.NewPredictiveAnalyzer(repairTool, maintenanceTool, retrievalTool),
	}

	svc.initToolRegistry()
	return svc
}

func (s *AgentService) initToolRegistry() {
	// Register search_equipment
	s.toolRegistry.Register("search_equipment", dto.ToolDefinition{
		Name: "search_equipment", Description: "Search for equipment by name, code or model",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"keyword": map[string]interface{}{"type": "string", "description": "Search keyword"},
			}, "required": []string{"keyword"},
		},
	}, s.handleSearchEquipment, []string{"read:equipment"}, true)

	// Register get_equipment_health
	s.toolRegistry.Register("get_equipment_health", dto.ToolDefinition{
		Name: "get_equipment_health", Description: "Get real-time health analysis and RUL prediction",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"equipment_id": map[string]interface{}{"type": "integer"},
			}, "required": []string{"equipment_id"},
		},
	}, s.handleGetEquipmentHealth, []string{"read:equipment", "read:prediction"}, true)

	// Register get_spare_part_inventory
	s.toolRegistry.Register("get_spare_part_inventory", dto.ToolDefinition{
		Name: "get_spare_part_inventory", Description: "Check stock levels of spare parts",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"spare_part_id": map[string]interface{}{"type": "integer"},
				"factory_id":    map[string]interface{}{"type": "integer"},
			}, "required": []string{"spare_part_id"},
		},
	}, s.handleGetSparePartInventory, []string{"read:sparepart"}, true)

	// Register report_repair
	s.toolRegistry.Register("report_repair", dto.ToolDefinition{
		Name: "report_repair", Description: "Submit a new repair request",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"equipment_id":      map[string]interface{}{"type": "integer"},
				"fault_description": map[string]interface{}{"type": "string"},
				"priority":          map[string]interface{}{"type": "integer", "description": "1=High, 2=Medium, 3=Low"},
			}, "required": []string{"equipment_id", "fault_description"},
		},
	}, s.handleReportRepair, []string{"write:repair"}, false)

	// Register get_equipment_financials
	s.toolRegistry.Register("get_equipment_financials", dto.ToolDefinition{
		Name: "get_equipment_financials", Description: "Get equipment original value, residual value, and downtime loss",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"equipment_id": map[string]interface{}{"type": "integer"},
			}, "required": []string{"equipment_id"},
		},
	}, s.handleGetEquipmentFinancials, []string{"read:equipment"}, true)

	// Register get_repair_costs
	s.toolRegistry.Register("get_repair_costs", dto.ToolDefinition{
		Name: "get_repair_costs", Description: "Get cumulative repair cost details (labor, spare parts)",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"equipment_id": map[string]interface{}{"type": "integer"},
			}, "required": []string{"equipment_id"},
		},
	}, s.handleGetRepairCosts, []string{"read:repair"}, true)

	// Register get_equipment_profile
	s.toolRegistry.Register("get_equipment_profile", dto.ToolDefinition{
		Name: "get_equipment_profile", Description: "Get equipment basic profile and specifications",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"equipment_id": map[string]interface{}{"type": "integer"},
			}, "required": []string{"equipment_id"},
		},
	}, s.handleGetEquipmentProfile, []string{"read:equipment"}, true)

	// Register get_failure_stats
	s.toolRegistry.Register("get_failure_stats", dto.ToolDefinition{
		Name: "get_failure_stats", Description: "Get historical failure statistics for an equipment",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"equipment_id": map[string]interface{}{"type": "integer"},
			}, "required": []string{"equipment_id"},
		},
	}, s.handleGetFailureStats, []string{"read:repair"}, true)

	// Register get_maintenance_compliance
	s.toolRegistry.Register("get_maintenance_compliance", dto.ToolDefinition{
		Name: "get_maintenance_compliance", Description: "Get maintenance compliance evaluation",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"equipment_id": map[string]interface{}{"type": "integer"},
			}, "required": []string{"equipment_id"},
		},
	}, s.handleGetMaintenanceCompliance, []string{"read:maintenance"}, true)

	// Register get_failure_distribution
	s.toolRegistry.Register("get_failure_distribution", dto.ToolDefinition{
		Name: "get_failure_distribution", Description: "Get failure distribution analysis for an equipment type",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"equipment_type_id": map[string]interface{}{"type": "integer"},
			}, "required": []string{"equipment_type_id"},
		},
	}, s.handleGetFailureDistribution, []string{"read:repair"}, true)

	// Register search_manual_knowledge
	s.toolRegistry.Register("search_manual_knowledge", dto.ToolDefinition{
		Name: "search_manual_knowledge", Description: "Search for technical knowledge and manual excerpts",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"query": map[string]interface{}{"type": "string"},
			}, "required": []string{"query"},
		},
	}, s.handleSearchManualKnowledge, []string{"read:knowledge"}, true)

	// Register predict_remaining_life
	s.toolRegistry.Register("predict_remaining_life", dto.ToolDefinition{
		Name: "predict_remaining_life", Description: "Predict Remaining Useful Life (RUL) for an equipment",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"equipment_id": map[string]interface{}{"type": "integer"},
			}, "required": []string{"equipment_id"},
		},
	}, s.handlePredictRUL, []string{"read:prediction"}, true)

	// Register detect_symptoms
	s.toolRegistry.Register("detect_symptoms", dto.ToolDefinition{
		Name: "detect_symptoms", Description: "Detect sub-health symptoms for an equipment",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"equipment_id": map[string]interface{}{"type": "integer"},
			}, "required": []string{"equipment_id"},
		},
	}, s.handleDetectSymptoms, []string{"read:prediction"}, true)

	// Register get_tco_analysis
	s.toolRegistry.Register("get_tco_analysis", dto.ToolDefinition{
		Name: "get_tco_analysis", Description: "Get Total Cost of Ownership (TCO) analysis",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"equipment_id": map[string]interface{}{"type": "integer"},
			}, "required": []string{"equipment_id"},
		},
	}, s.handleGetTCOAnalysis, []string{"read:equipment", "read:repair"}, true)

	// Register get_retirement_recommendation
	s.toolRegistry.Register("get_retirement_recommendation", dto.ToolDefinition{
		Name: "get_retirement_recommendation", Description: "Get asset retirement and replacement recommendation",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"equipment_id": map[string]interface{}{"type": "integer"},
			}, "required": []string{"equipment_id"},
		},
	}, s.handleEvaluateRetirement, []string{"read:equipment", "read:prediction"}, true)

	// Register get_cost_analysis (alias for get_repair_costs)
	s.toolRegistry.Register("get_cost_analysis", dto.ToolDefinition{
		Name: "get_cost_analysis", Description: "Get cumulative repair cost details",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"equipment_id": map[string]interface{}{"type": "integer"},
			}, "required": []string{"equipment_id"},
		},
	}, s.handleGetRepairCosts, []string{"read:repair"}, true)

	// Register assign_repair (proposal-gated)
	s.toolRegistry.Register("assign_repair", dto.ToolDefinition{
		Name: "assign_repair", Description: "Create a human-confirmed proposal to assign a pending repair order to a maintenance technician",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"order_id":  map[string]interface{}{"type": "integer", "description": "Repair order ID"},
				"assign_to": map[string]interface{}{"type": "integer", "description": "Technician user ID"},
			}, "required": []string{"order_id", "assign_to"},
		},
	}, s.handleAssignRepair, []string{"write:repair"}, false)

	// Register update_repair_progress (proposal-gated)
	s.toolRegistry.Register("update_repair_progress", dto.ToolDefinition{
		Name: "update_repair_progress", Description: "Create a human-confirmed proposal to record troubleshooting notes or repair progress on a repair order",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"order_id":      map[string]interface{}{"type": "integer", "description": "Repair order ID"},
				"progress_note": map[string]interface{}{"type": "string", "description": "Actions taken, inspection findings, or troubleshooting details"},
			}, "required": []string{"order_id", "progress_note"},
		},
	}, s.handleUpdateRepairProgress, []string{"write:repair"}, false)

	// Register close_repair_order (proposal-gated)
	s.toolRegistry.Register("close_repair_order", dto.ToolDefinition{
		Name: "close_repair_order", Description: "Create a human-confirmed proposal to close a repair order after fault resolution",
		InputSchema: map[string]interface{}{
			"type": "object", "properties": map[string]interface{}{
				"order_id":     map[string]interface{}{"type": "integer", "description": "Repair order ID"},
				"solution":     map[string]interface{}{"type": "string", "description": "Final solution description and outcome"},
				"fault_reason": map[string]interface{}{"type": "string", "description": "Identified root cause of the fault"},
			}, "required": []string{"order_id", "solution"},
		},
	}, s.handleCloseRepairOrder, []string{"write:repair"}, false)

	// Register sql_data_analyst
	s.toolRegistry.Register("sql_data_analyst", dto.ToolDefinition{
		Name:        "sql_data_analyst",
		Description: "Execute a read-only SQL query to perform flexible data analysis across multiple tables. Use this for complex questions that pre-defined tools cannot answer.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"sql_query": map[string]interface{}{
					"type":        "string",
					"description": "The standard PostgreSQL SELECT query to execute.",
				},
			},
			"required": []string{"sql_query"},
		},
	}, s.handleSQLDataAnalyst, []string{"read:all"}, true)
}
