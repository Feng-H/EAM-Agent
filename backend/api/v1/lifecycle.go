package v1

import (
	"net/http"
	"strconv"

	"github.com/ems/backend/internal/authz"
	"github.com/ems/backend/internal/middleware"
	"github.com/ems/backend/internal/repository"
	"github.com/ems/backend/internal/service"
	"github.com/gin-gonic/gin"
)

var lifecycleService = service.NewLifecycleService()

func ListLifecycleOrders(c *gin.Context) {
	u, ok := currentUser(c)
	if !ok {
		return
	}
	scope := authz.Resolve(u)
	var repoScope repository.FactoryScope
	if !scope.Unrestricted {
		if scope.FactoryIDs == nil {
			repoScope = repository.FactoryScope{}
		} else {
			repoScope = repository.FactoryScope(scope.FactoryIDs)
		}
	}
	items, err := lifecycleService.ListOrders(repoScope, c.Query("status"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func CreateLifecycleOrder(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}
	if !canManageEquipmentRole(c) {
		return
	}
	var req struct {
		EquipmentID  uint   `json:"equipment_id" binding:"required"`
		OrderType    string `json:"order_type" binding:"required"`
		ToWorkshopID *uint  `json:"to_workshop_id"`
		Reason       string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !checkEquipmentFactoryAccess(c, req.EquipmentID) {
		return
	}
	order, err := lifecycleService.CreateOrder(req.EquipmentID, req.OrderType, req.ToWorkshopID, req.Reason, userID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, order)
}

func ApproveLifecycleOrder(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}
	if role, _ := middleware.GetUserRole(c); role != "admin" && role != "supervisor" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Insufficient permissions"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ID"})
		return
	}
	existing, err := lifecycleService.GetOrder(uint(id))
	if err != nil {
		handleServiceError(c, err)
		return
	}
	u, ok := currentUser(c)
	if !ok {
		return
	}
	scope := authz.Resolve(u)
	if !scope.Allows(existing.FactoryID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权审批其他工厂的设备生命周期单据"})
		return
	}
	if existing.OrderType == "transfer" && existing.ToWorkshopID != nil {
		destWS, err := workshopService.GetByID(*existing.ToWorkshopID)
		if err != nil {
			handleServiceError(c, err)
			return
		}
		if !scope.Allows(destWS.FactoryID) {
			c.JSON(http.StatusForbidden, gin.H{"error": "跨厂调拨审批需要同时具备源工厂与目标工厂权限"})
			return
		}
	}
	order, err := lifecycleService.ApproveOrder(uint(id), userID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, order)
}

func RejectLifecycleOrder(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}
	if role, _ := middleware.GetUserRole(c); role != "admin" && role != "supervisor" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Insufficient permissions"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ID"})
		return
	}
	existing, err := lifecycleService.GetOrder(uint(id))
	if err != nil {
		handleServiceError(c, err)
		return
	}
	u, ok := currentUser(c)
	if !ok {
		return
	}
	if !authz.Resolve(u).Allows(existing.FactoryID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权审批其他工厂的设备生命周期单据"})
		return
	}
	order, err := lifecycleService.RejectOrder(uint(id), userID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, order)
}
