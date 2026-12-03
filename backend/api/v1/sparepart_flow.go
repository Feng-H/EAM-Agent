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

var sparePartFlowService = service.NewSparePartFlowService()

func spareScope(c *gin.Context) (repository.FactoryScope, bool) {
	u, ok := currentUser(c)
	if !ok {
		return nil, false
	}
	scope := authz.Resolve(u)
	if scope.Unrestricted {
		return nil, true
	}
	if scope.FactoryIDs == nil {
		return repository.FactoryScope{}, true
	}
	return repository.FactoryScope(scope.FactoryIDs), true
}

func ListRequisitions(c *gin.Context) {
	scope, ok := spareScope(c)
	if !ok {
		return
	}
	items, err := sparePartFlowService.ListRequisitions(scope, c.Query("status"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func CreateRequisition(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}
	if role, _ := middleware.GetUserRole(c); role != "admin" && role != "supervisor" && role != "engineer" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Insufficient permissions"})
		return
	}
	var req struct {
		FactoryID   uint   `json:"factory_id" binding:"required"`
		SparePartID uint   `json:"spare_part_id" binding:"required"`
		Quantity    int    `json:"quantity" binding:"required"`
		Reason      string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	u, ok := currentUser(c)
	if !ok {
		return
	}
	if !authz.Resolve(u).Allows(req.FactoryID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权为其他工厂发起备件申购"})
		return
	}
	item, err := sparePartFlowService.CreateRequisition(req.FactoryID, req.SparePartID, req.Quantity, req.Reason, userID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, item)
}

func ApproveRequisition(c *gin.Context) {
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
	existing, err := sparePartFlowService.GetRequisition(uint(id))
	if err != nil {
		handleServiceError(c, err)
		return
	}
	u, _ := currentUser(c)
	if !authz.Resolve(u).Allows(existing.FactoryID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权审批其他工厂申购单"})
		return
	}
	item, err := sparePartFlowService.ApproveRequisition(uint(id), userID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func RejectRequisition(c *gin.Context) {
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
	existing, err := sparePartFlowService.GetRequisition(uint(id))
	if err != nil {
		handleServiceError(c, err)
		return
	}
	u, _ := currentUser(c)
	if !authz.Resolve(u).Allows(existing.FactoryID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权审批其他工厂申购单"})
		return
	}
	item, err := sparePartFlowService.RejectRequisition(uint(id), userID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func ReceiveRequisition(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}
	if role, _ := middleware.GetUserRole(c); role != "admin" && role != "supervisor" && role != "engineer" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Insufficient permissions"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ID"})
		return
	}
	var req struct {
		Quantity int `json:"quantity"`
	}
	_ = c.ShouldBindJSON(&req)
	existing, err := sparePartFlowService.GetRequisition(uint(id))
	if err != nil {
		handleServiceError(c, err)
		return
	}
	u, _ := currentUser(c)
	if !authz.Resolve(u).Allows(existing.FactoryID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作其他工厂入库"})
		return
	}
	item, err := sparePartFlowService.ReceiveRequisition(uint(id), userID, req.Quantity)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, item)
}

func ListTransfers(c *gin.Context) {
	scope, ok := spareScope(c)
	if !ok {
		return
	}
	items, err := sparePartFlowService.ListTransfers(scope)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func CreateTransfer(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}
	if role, _ := middleware.GetUserRole(c); role != "admin" && role != "supervisor" && role != "engineer" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Insufficient permissions"})
		return
	}
	var req struct {
		FromFactoryID uint `json:"from_factory_id" binding:"required"`
		ToFactoryID   uint `json:"to_factory_id" binding:"required"`
		SparePartID   uint `json:"spare_part_id" binding:"required"`
		Quantity      int  `json:"quantity" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	u, _ := currentUser(c)
	if !authz.Resolve(u).Allows(req.FromFactoryID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权从其他工厂调出备件"})
		return
	}
	tr, err := sparePartFlowService.CreateTransfer(req.FromFactoryID, req.ToFactoryID, req.SparePartID, req.Quantity, userID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, tr)
}

func ReceiveTransfer(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "User not authenticated"})
		return
	}
	if role, _ := middleware.GetUserRole(c); role != "admin" && role != "supervisor" && role != "engineer" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Insufficient permissions"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ID"})
		return
	}
	existing, err := sparePartFlowService.GetTransfer(uint(id))
	if err != nil {
		handleServiceError(c, err)
		return
	}
	u, ok := currentUser(c)
	if !ok {
		return
	}
	if !authz.Resolve(u).Allows(existing.ToFactoryID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权确认其他工厂的调拨收货"})
		return
	}
	tr, err := sparePartFlowService.ReceiveTransfer(uint(id), userID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, tr)
}
