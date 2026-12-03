package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ems/backend/api/v1"
	agentController "github.com/ems/backend/internal/agent/controller"
	agentService "github.com/ems/backend/internal/agent/service"
	"github.com/ems/backend/internal/dto"
	"github.com/ems/backend/internal/middleware"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/repairflow"
	"github.com/ems/backend/internal/repository"
	"github.com/ems/backend/internal/service"
	"github.com/ems/backend/pkg/config"

	"github.com/ems/backend/pkg/database"
	"github.com/ems/backend/pkg/redis"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

// @title EMS Equipment Management System API
// @version 1.0
// @description Equipment Management System API
// @host localhost:8080
// @BasePath /api/v1
// @securityDefinitions.apikey Bearer
// @in header
// @name Authorization
// @description Type "Bearer" followed by a space and JWT token.
func main() {
	// 1. Load .env file (Try current and parent directory)
	_ = godotenv.Load() // Try current directory (e.g. if running from root)
	_ = godotenv.Load("../.env") // Try parent directory (e.g. if running from backend/)

	// 2. Load configuration
	if err := config.Load("config/config.yaml"); err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// 3. Validate configuration
	if err := config.Validate(); err != nil {
		log.Fatalf("Config validation failed: %v", err)
	}

	runDatabaseMode()
}

// runDatabaseMode 数据库模式运行
func runDatabaseMode() {
	log.Println("Running in DATABASE mode")

	// Initialize database
	if err := database.Init(); err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer database.Close()

	// Initialize Redis (optional - log warning if unavailable)
	if err := redis.Init(); err != nil {
		log.Printf("Warning: Failed to initialize Redis: %v (caching disabled)", err)
	} else {
		defer redis.Close()
		log.Println("Redis connected successfully")
	}

	// Auto migrate tables (process each model individually so one failure doesn't block others)
	db := database.GetDB()
	for _, m := range model.AllModels() {
		if err := db.AutoMigrate(m); err != nil {
			log.Printf("Warning: AutoMigrate error for %T: %v", m, err)
		}
	}

	// Indexes the analytics queries rely on. Applied from code because the
	// script that held them (scripts/migrations) was never run by anything.
	database.EnsureIndexes(db)

	// Initialize middleware with DB
	middleware.Init(db)

	// Initialize API handlers
	v1.InitAuth(database.GetDB())
	v1.InitEquipment(database.GetDB())
	v1.InitInspection()
	v1.InitRepair()
	v1.InitMaintenance()
	v1.InitSparePart()
	v1.InitAnalytics()
	v1.InitKnowledge()
	v1.InitManual()
	v1.InitLark(database.GetDB())

	// Backfill multi-factory grants from the legacy single factory_id column, so
	// authorization keeps working for rows created before multi-factory access.
	// Runs after the handler init above, which is what calls repository.Init.
	if created, err := repository.NewUserFactoryRepository().BackfillFromPrimaryFactory(db); err != nil {
		log.Printf("Warning: factory grant backfill failed: %v", err)
	} else if created > 0 {
		log.Printf("Backfilled %d user factory grants", created)
	}

	// 补种演示数据 (Milestone: Data Parity)
	if err := repository.SeedDatabase(database.GetDB()); err != nil {
		log.Printf("Warning: Seeding failed: %v", err)
	}

	// Setup Gin
	gin.SetMode(config.Cfg.Server.Mode)
	router := gin.Default()

	// CORS middleware
	router.Use(CORSMiddleware())

	// Setup routes
	setupDatabaseRoutes(router)

	// Start server
	startServer(router)
}

// CORSMiddleware CORS 中间件
func CORSMiddleware() gin.HandlerFunc {
	allowedOrigins := config.Cfg.Server.CORSOrigins
	originSet := make(map[string]bool)
	for _, o := range allowedOrigins {
		originSet[o] = true
	}

	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")

		if originSet["*"] || len(allowedOrigins) == 0 {
			c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		} else if originSet[origin] {
			c.Writer.Header().Set("Access-Control-Allow-Origin", origin)
			c.Writer.Header().Set("Vary", "Origin")
		}

		c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS, GET, PUT, DELETE, PATCH")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	}
}

// setupDatabaseRoutes 设置数据库模式路由
func setupDatabaseRoutes(router *gin.Engine) {
	api := router.Group("/api/v1")
	{
		// Auth routes (public)
		auth := api.Group("/auth")
		{
			auth.POST("/login", v1.Login)
			auth.POST("/refresh", v1.RefreshToken)
			auth.POST("/apply", v1.ApplyForAccount)
			auth.GET("/me", middleware.AuthMiddleware(), v1.GetCurrentUser)
			auth.POST("/change-password", middleware.AuthMiddleware(), v1.ChangePassword)
			auth.POST("/bind-lark", middleware.AuthMiddleware(), v1.BindLark)
			auth.GET("/lark-config", middleware.AuthMiddleware(), v1.GetLarkConfig)
			auth.PUT("/lark-config", middleware.AuthMiddleware(), v1.UpdateLarkConfig)
			auth.GET("/apikeys", middleware.AuthMiddleware(), v1.ListAPIKeys)
			auth.POST("/apikeys", middleware.AuthMiddleware(), v1.CreateAPIKey)
			auth.DELETE("/apikeys/:id", middleware.AuthMiddleware(), v1.DeleteAPIKey)
		}

		// Protected routes
		protected := api.Group("")
		protected.Use(middleware.AuthMiddleware())
		{
			// User management routes
			users := protected.Group("/users")
			{
				// Read operations (all authenticated users)
				users.GET("", v1.GetUsers)

				// Admin operations
				usersAdmin := users.Group("")
				usersAdmin.Use(middleware.RequireRole("admin"))
				{
					usersAdmin.POST("", v1.CreateUser)
					usersAdmin.GET("/applications", v1.GetPendingApplications)
					usersAdmin.PUT("/:id", v1.UpdateUser)
					usersAdmin.PUT("/:id/approve", v1.ApproveApplication)
					usersAdmin.PUT("/:id/factories", v1.SetUserFactories)
				}
			}

			// Organization routes
			org := protected.Group("/organization")
			{
				// Read operations (all authenticated users)
				org.GET("/bases", v1.ListBases)
				org.GET("/factories", v1.ListFactories)
				org.GET("/workshops", v1.ListWorkshops)

				// Write operations (admin only - BFLA defense)
				orgAdmin := org.Group("")
				orgAdmin.Use(middleware.RequireRole("admin"))
				{
					orgAdmin.POST("/bases", v1.CreateBase)
					orgAdmin.PUT("/bases/:id", v1.UpdateBase)
					orgAdmin.DELETE("/bases/:id", v1.DeleteBase)
					orgAdmin.POST("/factories", v1.CreateFactory)
					orgAdmin.PUT("/factories/:id", v1.UpdateFactory)
					orgAdmin.DELETE("/factories/:id", v1.DeleteFactory)
					orgAdmin.POST("/workshops", v1.CreateWorkshop)
					orgAdmin.PUT("/workshops/:id", v1.UpdateWorkshop)
					orgAdmin.DELETE("/workshops/:id", v1.DeleteWorkshop)
				}
			}

			// Equipment routes
			equipment := protected.Group("/equipment")
			{
				equipment.GET("", v1.ListEquipment)
				equipment.GET("/statistics", v1.GetEquipmentStatistics)
				equipment.GET("/types", v1.ListEquipmentTypes)
				equipment.GET("/lifecycle-orders", v1.ListLifecycleOrders)
				equipment.GET("/:id", v1.GetEquipment)
				equipment.GET("/:id/qrcode", v1.GetEquipmentQRCode)
				equipment.GET("/qr/:code", v1.GetEquipmentByQRCode)

				// Write operations (admin, supervisor, engineer only - BFLA defense)
				equipAdmin := equipment.Group("")
				equipAdmin.Use(middleware.RequireRole("admin", "supervisor", "engineer"))
				{
					equipAdmin.POST("/lifecycle-orders", v1.CreateLifecycleOrder)
					equipAdmin.POST("/types", v1.CreateEquipmentType)
					equipAdmin.PUT("/types/:id", v1.UpdateEquipmentType)
					equipAdmin.DELETE("/types/:id", v1.DeleteEquipmentType)
					equipAdmin.POST("", v1.CreateEquipment)
					equipAdmin.PUT("/:id", v1.UpdateEquipment)
					equipAdmin.DELETE("/:id", v1.DeleteEquipment)
					equipAdmin.POST("/:id/scrap", v1.ScrapEquipment)
					equipAdmin.POST("/:id/seal", v1.SealEquipment)
					equipAdmin.POST("/:id/enable", v1.EnableEquipment)
				}

				lifecycleApprover := equipment.Group("")
				lifecycleApprover.Use(middleware.RequireRole("admin", "supervisor"))
				{
					lifecycleApprover.POST("/lifecycle-orders/:id/approve", v1.ApproveLifecycleOrder)
					lifecycleApprover.POST("/lifecycle-orders/:id/reject", v1.RejectLifecycleOrder)
				}
			}

			// Inspection routes
			inspection := protected.Group("/inspection")
			{
				inspection.GET("/templates", v1.ListInspectionTemplates)
				inspection.GET("/templates/:id", v1.GetInspectionTemplate)
				inspection.GET("/tasks", v1.ListInspectionTasks)
				inspection.GET("/tasks/:id", v1.GetInspectionTask)
				inspection.GET("/my-tasks", v1.GetMyTasks)
				inspection.GET("/my-stats", v1.GetMyTaskStatistics)
				inspection.POST("/start", v1.StartInspection)
				inspection.POST("/complete", v1.CompleteInspection)
				inspection.GET("/statistics", v1.GetInspectionStatistics)

				// Template & Item modifications (admin & engineer only)
				inspAdmin := inspection.Group("")
				inspAdmin.Use(middleware.RequireRole("admin", "engineer"))
				{
					inspAdmin.POST("/tasks/generate", v1.GenerateInspectionTasks)
					inspAdmin.POST("/templates", v1.CreateInspectionTemplate)
					inspAdmin.PUT("/templates/:id", v1.UpdateInspectionTemplate)
					inspAdmin.DELETE("/templates/:id", v1.DeleteInspectionTemplate)
					inspAdmin.POST("/items", v1.CreateInspectionItem)
					inspAdmin.PUT("/items/:id", v1.UpdateInspectionItem)
					inspAdmin.DELETE("/items/:id", v1.DeleteInspectionItem)
				}
			}

			// Repair routes
			repair := protected.Group("/repair")
			{
				repair.GET("/orders", v1.ListRepairOrders)
				repair.POST("/orders", v1.CreateRepairOrder)
				repair.POST("/orders/auto-assign", v1.AutoAssignRepairOrders)
				repair.POST("/orders/check-sla", v1.CheckRepairSLA)
				repair.GET("/orders/:id", v1.GetRepairOrder)
				repair.POST("/orders/:id/assign", v1.AssignRepairOrder)
				repair.POST("/orders/:id/start", v1.StartRepair)
				repair.POST("/orders/:id/update", v1.UpdateRepair)
				repair.POST("/orders/:id/confirm", v1.ConfirmRepair)
				repair.POST("/orders/:id/audit", v1.AuditRepair)
				repair.GET("/my-tasks", v1.GetMyRepairTasks)
				repair.GET("/my-stats", v1.GetMyRepairStatistics)
				repair.GET("/statistics", v1.GetRepairStatistics)
			}

			// Maintenance routes
			maintenance := protected.Group("/maintenance")
			{
				// Plan management
				maintenance.GET("/plans", v1.ListMaintenancePlans)
				maintenance.POST("/plans", v1.CreateMaintenancePlan)
				maintenance.POST("/items", v1.CreateMaintenanceItem)

				// Task management
				maintenance.POST("/tasks/generate", v1.GenerateMaintenanceTasks)
				maintenance.GET("/tasks", v1.ListMaintenanceTasks)
				maintenance.GET("/tasks/:id", v1.GetMaintenanceTask)
				maintenance.GET("/my-tasks", v1.GetMyMaintenanceTasks)

				// Execution
				maintenance.POST("/start", v1.StartMaintenance)
				maintenance.POST("/complete", v1.CompleteMaintenance)

				// Statistics
				maintenance.GET("/statistics", v1.GetMaintenanceStatistics)
			}

			// Spare parts routes
			spareparts := protected.Group("/spareparts")
			{
				// Read endpoints
				spareparts.GET("", v1.ListSpareParts)
				spareparts.GET("/inventory", v1.GetInventory)
				spareparts.GET("/alerts", v1.GetLowStockAlerts)
				spareparts.GET("/consumptions", v1.GetConsumptionRecords)
				spareparts.GET("/statistics", v1.GetSparePartStatistics)
				spareparts.GET("/requisitions", v1.ListRequisitions)
				spareparts.GET("/transfers", v1.ListTransfers)

				// Consumption / Stock-out (admin, supervisor, engineer, maintenance)
				spareConsume := spareparts.Group("")
				spareConsume.Use(middleware.RequireRole("admin", "supervisor", "engineer", "maintenance"))
				{
					spareConsume.POST("/stock-out", v1.StockOut)
					spareConsume.POST("/consumptions", v1.CreateConsumption)
				}

				// Management, stock-in, requisitions, and transfers (admin, supervisor, engineer)
				spareManage := spareparts.Group("")
				spareManage.Use(middleware.RequireRole("admin", "supervisor", "engineer"))
				{
					spareManage.POST("", v1.CreateSparePart)
					spareManage.PUT("/:id", v1.UpdateSparePart)
					spareManage.DELETE("/:id", v1.DeleteSparePart)
					spareManage.POST("/stock-in", v1.StockIn)
					spareManage.POST("/requisitions", v1.CreateRequisition)
					spareManage.POST("/requisitions/:id/receive", v1.ReceiveRequisition)
					spareManage.POST("/transfers", v1.CreateTransfer)
					spareManage.POST("/transfers/:id/receive", v1.ReceiveTransfer)
				}

				// Requisition approvals (admin, supervisor)
				spareApprover := spareparts.Group("")
				spareApprover.Use(middleware.RequireRole("admin", "supervisor"))
				{
					spareApprover.POST("/requisitions/:id/approve", v1.ApproveRequisition)
					spareApprover.POST("/requisitions/:id/reject", v1.RejectRequisition)
				}
			}

			// Analytics routes
			analytics := protected.Group("/analytics")
			{
				analytics.GET("/dashboard", v1.GetDashboardOverview)
				analytics.GET("/mttr-mtbf", v1.GetMTTRMTBF)
				analytics.GET("/trends", v1.GetTrendData)
				analytics.GET("/failures", v1.GetFailureAnalysis)
				analytics.GET("/top-failures", v1.GetTopFailureEquipment)
				analytics.GET("/rankings/mtbf", v1.GetMTBFRanking)
				analytics.GET("/rankings/downtime", v1.GetDowntimeRanking)
				analytics.GET("/rankings/performance", v1.GetPerformanceRanking)
			}

			// Knowledge base routes
			knowledge := protected.Group("/knowledge")
			{
				knowledge.GET("", v1.ListKnowledgeArticles)
				knowledge.GET("/search", v1.SearchKnowledgeArticles)
				knowledge.POST("/convert-repair", v1.ConvertFromRepair)
				knowledge.POST("/manual/upload", v1.UploadManual)
				knowledge.GET("/:id", v1.GetKnowledgeArticle)
				knowledge.POST("", v1.CreateKnowledgeArticle)
				knowledge.PUT("/:id", v1.UpdateKnowledgeArticle)
				knowledge.DELETE("/:id", v1.DeleteKnowledgeArticle)
			}

			// Notifications routes
			notifications := protected.Group("/notifications")
			{
				notifications.GET("", v1.ListNotifications)
				notifications.GET("/unread-count", v1.GetUnreadNotificationCount)
				notifications.PUT("/:id/read", v1.MarkNotificationRead)
				notifications.PUT("/read-all", v1.MarkAllNotificationsRead)
			}

			// Agent routes
			agent := protected.Group("/agent")
			agentCtrl := agentController.NewAgentController()
			wireProposalExecutor(agentCtrl.Service())
			{
				agent.POST("/maintenance/recommend", agentCtrl.RecommendMaintenance)
				agent.POST("/audit/repair", agentCtrl.AuditRepair)
				agent.POST("/audit/maintenance", agentCtrl.AuditMaintenance)
				agent.POST("/analyze", agentCtrl.Analyze)
				agent.POST("/chat", agentCtrl.Chat)
				agent.GET("/knowledges", agentCtrl.ListKnowledges)
				agent.PUT("/knowledge/:id/status", agentCtrl.AuditKnowledge)
				agent.GET("/conversations", agentCtrl.ListConversations)
				agent.GET("/conversations/:id", agentCtrl.GetConversation)
				agent.GET("/skills", agentCtrl.ListSkills)
				agent.POST("/skills", agentCtrl.CreateSkill)
				agent.GET("/skills/:id", agentCtrl.GetSkill)
				agent.PUT("/skills/:id", agentCtrl.UpdateSkill)
				agent.GET("/equipment/:id/prediction", agentCtrl.GetEquipmentPrediction)
				agent.POST("/subscribe", agentCtrl.Subscribe)
				agent.GET("/subscriptions", agentCtrl.ListSubscriptions)
				agent.GET("/sessions", agentCtrl.ListSessions)
				agent.GET("/sessions/:id", agentCtrl.GetSession)
				agent.GET("/artifacts/:id", agentCtrl.GetArtifact)

				// Tool Discovery (P2)
				agent.GET("/tools", agentCtrl.ListTools)
				agent.POST("/tools/call", agentCtrl.CallTool)

				// Human-in-the-loop Proposals
				agent.GET("/proposals", agentCtrl.ListProposals)
				agent.POST("/proposals", agentCtrl.CreateProposal)
				agent.POST("/proposals/:id/confirm", agentCtrl.ConfirmProposal)
				agent.POST("/proposals/:id/reject", agentCtrl.RejectProposal)

				// Native MCP SSE Endpoints
				agent.GET("/mcp/sse", agentCtrl.MCPSSEHandler)
				agent.POST("/mcp/message", agentCtrl.MCPMessageHandler)
			}

			mcp := protected.Group("/mcp")
			{
				mcp.GET("/sse", agentCtrl.MCPSSEHandler)
				mcp.POST("/message", agentCtrl.MCPMessageHandler)
			}
		}
	}

	// Health check (support GET and HEAD for Docker healthchecks)
	healthHandler := func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "ems-api"})
	}
	router.GET("/health", healthHandler)
	router.HEAD("/health", healthHandler)

	// Lark webhook (public)
	router.POST("/api/v1/lark/webhook", v1.LarkWebhook)
	router.POST("/api/v1/lark/webhook/:user_id", v1.LarkWebhook)
}

// startServer 启动 HTTP 服务器
func startServer(router *gin.Engine) {
	srv := &http.Server{
		Addr:           fmt.Sprintf(":%d", config.Cfg.Server.Port),
		Handler:        router,
		ReadTimeout:    60 * time.Second,
		WriteTimeout:   60 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}

	go func() {
		log.Printf("Server starting on port %d", config.Cfg.Server.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	slaStop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		repairSvc := service.NewRepairOrderService()
		for {
			select {
			case <-ticker.C:
				if _, err := repairSvc.CheckSLABreaches(); err != nil {
					log.Printf("[SLA] check failed: %v", err)
				}
			case <-slaStop:
				return
			}
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	close(slaStop)

	log.Println("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatal("Server forced to shutdown:", err)
	}

	log.Println("Server exited")
}

func wireProposalExecutor(agentSvc *agentService.AgentService) {
	repairSvc := service.NewRepairOrderService()
	notifSvc := service.NewNotificationService()

	if agentSvc != nil {
		service.SetEventWebhookHook(agentSvc.NotifyEvent)
	}
	agentService.SetReportRepairCreator(func(equipmentID uint, faultDesc string, priority int, reporterID uint) (*model.RepairOrder, error) {
		return repairSvc.CreateOrder(&service.CreateOrderRequest{
			EquipmentID:      equipmentID,
			FaultDescription: faultDesc,
			Priority:         priority,
			ReporterID:       reporterID,
		})
	})
	agentService.SetProposalNotificationHook(func(factoryID uint, minRole model.UserRole, title, summary string, proposalID uint) {
		roles := []model.UserRole{model.RoleAdmin, model.RoleSupervisor}
		switch minRole {
		case model.RoleEngineer:
			roles = append(roles, model.RoleEngineer)
		case model.RoleMaintenance:
			roles = append(roles, model.RoleEngineer, model.RoleMaintenance)
		case model.RoleOperator:
			roles = append(roles, model.RoleEngineer, model.RoleMaintenance, model.RoleOperator)
		}
		notifSvc.NotifyFactoryRole(factoryID, roles, title, summary, "agent_proposal", "agent_proposal", proposalID, "/agent/assistant")
	})

	agentService.SetProposalExecutor(func(actionType, payloadJSON string, confirmer model.User, proposerUserID uint, proposalID uint) (string, error) {
		switch actionType {
		case "create_repair":
			var p struct {
				EquipmentID      uint   `json:"equipment_id"`
				FaultDescription string `json:"fault_description"`
				Priority         int    `json:"priority"`
			}
			if err := json.Unmarshal([]byte(payloadJSON), &p); err != nil {
				return "", err
			}
			order, err := repairSvc.CreateOrder(&service.CreateOrderRequest{
				EquipmentID:      p.EquipmentID,
				FaultDescription: p.FaultDescription,
				Priority:         p.Priority,
				ReporterID:       confirmer.ID,
			})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("已创建维修工单 #%d (via AgentProposal #%d)", order.ID, proposalID), nil
		case "assign_repair":
			var p struct {
				OrderID  uint `json:"order_id"`
				AssignTo uint `json:"assign_to"`
			}
			if err := json.Unmarshal([]byte(payloadJSON), &p); err != nil {
				return "", err
			}
			if _, err := repairSvc.AssignOrder(p.OrderID, p.AssignTo, confirmer.ID); err != nil {
				return "", err
			}
			return fmt.Sprintf("已指派维修工单 #%d 给维修工 #%d (via AgentProposal #%d, proposed by user #%d)", p.OrderID, p.AssignTo, proposalID, proposerUserID), nil
		case "update_repair_progress":
			var p struct {
				OrderID      uint   `json:"order_id"`
				ProgressNote string `json:"progress_note"`
			}
			if err := json.Unmarshal([]byte(payloadJSON), &p); err != nil {
				return "", err
			}
			order, err := repairSvc.GetByID(p.OrderID)
			if err != nil {
				return "", err
			}
			if order.Status == model.RepairAssigned {
				if err := repairSvc.StartRepair(p.OrderID, confirmer.ID); err != nil {
					return "", err
				}
			}
			noteContent := fmt.Sprintf("%s (via AgentProposal #%d, proposed by user #%d)", p.ProgressNote, proposalID, proposerUserID)
			if order.Status == model.RepairInProgress || order.Status == model.RepairTesting || order.Status == model.RepairAssigned {
				if err := repository.NewRepairLogRepository().Create(&model.RepairLog{
					OrderID: p.OrderID,
					UserID:  confirmer.ID,
					Action:  "agent_progress_update",
					Content: noteContent,
				}); err != nil {
					return "", err
				}
			} else {
				return "", fmt.Errorf("order #%d in status %s cannot record progress", p.OrderID, order.Status)
			}
			return fmt.Sprintf("已记录维修工单 #%d 进度 (via AgentProposal #%d)", p.OrderID, proposalID), nil
		case "close_repair_order":
			var p struct {
				OrderID     uint   `json:"order_id"`
				Solution    string `json:"solution"`
				FaultReason string `json:"fault_reason"`
			}
			if err := json.Unmarshal([]byte(payloadJSON), &p); err != nil {
				return "", err
			}
			order, err := repairSvc.GetByID(p.OrderID)
			if err != nil {
				return "", err
			}
			comment := fmt.Sprintf("%s (via AgentProposal #%d, proposed by user #%d)", p.Solution, proposalID, proposerUserID)
			if p.FaultReason != "" {
				comment = fmt.Sprintf("[%s] %s", p.FaultReason, comment)
			}
			if order.Status == model.RepairConfirmed {
				if err := repairSvc.AuditRepair(p.OrderID, confirmer.ID, &dto.AuditRepairRequest{
					Approved: true,
					Comment:  comment,
				}); err != nil {
					return "", err
				}
			} else {
				tr, err := repairflow.Next(order.Status, model.RepairClosed)
				if err != nil {
					return "", err
				}
				now := time.Now()
				repairflow.Apply(order, tr, now)
				order.Solution = p.Solution
				if p.FaultReason != "" {
					order.FaultCode = p.FaultReason
				}
				if err := repository.NewRepairOrderRepository().Update(order); err != nil {
					return "", err
				}
				if tr.EquipmentBackToRunning {
					if equip, err := repository.NewEquipmentRepo().GetByID(order.EquipmentID); err == nil {
						equip.Status = "running"
						_ = repository.NewEquipmentRepo().Update(equip)
					}
				}
				_ = repository.NewRepairLogRepository().Create(&model.RepairLog{
					OrderID: p.OrderID,
					UserID:  confirmer.ID,
					Action:  tr.Action,
					Content: fmt.Sprintf("%s: %s", tr.Content, comment),
				})
			}
			return fmt.Sprintf("已关闭维修工单 #%d (via AgentProposal #%d)", p.OrderID, proposalID), nil
		default:
			return "", fmt.Errorf("unsupported proposal action_type: %s", actionType)
		}
	})
}
