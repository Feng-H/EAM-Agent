package v1

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/ems/backend/internal/authz"
	"github.com/ems/backend/internal/dto"
	"github.com/ems/backend/internal/middleware"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/repository"
	"github.com/ems/backend/internal/service"
	"github.com/ems/backend/pkg/qrcode"
	"github.com/ems/backend/pkg/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var (
	baseService       *service.BaseService
	factoryService    *service.FactoryService
	workshopService   *service.WorkshopService
	equipmentTypeService *service.EquipmentTypeService
	equipmentService  *service.EquipmentService
)

func InitEquipment(database *gorm.DB) {
	repository.Init(database)

	baseService = service.NewBaseService()
	factoryService = service.NewFactoryService()
	workshopService = service.NewWorkshopService()
	equipmentTypeService = service.NewEquipmentTypeService()
	equipmentService = service.NewEquipmentService()
}

// =====================================================
// Organization APIs
// =====================================================

// ListBases returns all bases
// @Summary Get all bases
// @Description Get list of all bases
// @Tags organization
// @Produce json
// @Security Bearer
// @Success 200 {array} dto.BaseResponse
// @Router /organization/bases [get]
func ListBases(c *gin.Context) {
	bases, err := baseService.List()
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err)
		return
	}

	resp := make([]dto.BaseResponse, len(bases))
	for i, b := range bases {
		resp[i] = dto.BaseResponse{
			ID:        b.ID,
			Code:      b.Code,
			Name:      b.Name,
			CreatedAt: b.CreatedAt,
			UpdatedAt: b.UpdatedAt,
		}
	}

	c.JSON(http.StatusOK, resp)
}

// CreateBase creates a new base
// @Summary Create base
// @Description Create a new base
// @Tags organization
// @Accept json
// @Produce json
// @Security Bearer
// @Param request body dto.BaseRequest true "Base data"
// @Success 201 {object} dto.BaseResponse
// @Router /organization/bases [post]
func CreateBase(c *gin.Context) {
	var req dto.BaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err)
		return
	}

	// Check admin permission
	if role, _ := middleware.GetUserRole(c); role != "admin" {
		response.Error(c, http.StatusForbidden, errors.New("Only admin can create bases"))
		return
	}

	base, err := baseService.Create(req.Code, req.Name)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusCreated, dto.BaseResponse{
		ID:        base.ID,
		Code:      base.Code,
		Name:      base.Name,
		CreatedAt: base.CreatedAt,
		UpdatedAt: base.UpdatedAt,
	})
}

// UpdateBase updates a base
// @Summary Update base
// @Description Update an existing base
// @Tags organization
// @Accept json
// @Produce json
// @Security Bearer
// @Param id path int true "Base ID"
// @Param request body dto.BaseRequest true "Base data"
// @Success 200 {object} dto.BaseResponse
// @Router /organization/bases/{id} [put]
func UpdateBase(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, errors.New("Invalid ID"))
		return
	}

	var req dto.BaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err)
		return
	}

	if role, _ := middleware.GetUserRole(c); role != "admin" {
		response.Error(c, http.StatusForbidden, errors.New("Only admin can update bases"))
		return
	}

	base, err := baseService.Update(uint(id), req.Code, req.Name)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.BaseResponse{
		ID:        base.ID,
		Code:      base.Code,
		Name:      base.Name,
		CreatedAt: base.CreatedAt,
		UpdatedAt: base.UpdatedAt,
	})
}

// DeleteBase deletes a base
// @Summary Delete base
// @Description Delete a base
// @Tags organization
// @Produce json
// @Security Bearer
// @Param id path int true "Base ID"
// @Success 204
// @Router /organization/bases/{id} [delete]
func DeleteBase(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, errors.New("Invalid ID"))
		return
	}

	if role, _ := middleware.GetUserRole(c); role != "admin" {
		response.Error(c, http.StatusForbidden, errors.New("Only admin can delete bases"))
		return
	}

	if err := baseService.Delete(uint(id)); err != nil {
		handleServiceError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// ListFactories returns all factories
// @Summary Get all factories
// @Description Get list of all factories
// @Tags organization
// @Produce json
// @Security Bearer
// @Param base_id query int false "Filter by base ID"
// @Success 200 {array} dto.FactoryResponse
// @Router /organization/factories [get]
func ListFactories(c *gin.Context) {
	var factories []model.Factory
	var err error

	baseIDStr := c.Query("base_id")
	if baseIDStr != "" {
		baseID, _ := strconv.ParseUint(baseIDStr, 10, 32)
		factories, err = factoryService.ListByBaseID(uint(baseID))
	} else {
		factories, err = factoryService.List()
	}

	if err != nil {
		response.Error(c, http.StatusInternalServerError, err)
		return
	}

	resp := make([]dto.FactoryResponse, len(factories))
	for i, f := range factories {
		resp[i] = dto.FactoryResponse{
			ID:                f.ID,
			BaseID:            f.BaseID,
			BaseName:          f.Base.Name,
			Code:              f.Code,
			Name:              f.Name,
			AutoAssignEnabled: f.AutoAssignEnabled,
			CreatedAt:         f.CreatedAt,
			UpdatedAt:         f.UpdatedAt,
		}
	}

	c.JSON(http.StatusOK, resp)
}

// CreateFactory creates a new factory
// @Summary Create factory
// @Description Create a new factory
// @Tags organization
// @Accept json
// @Produce json
// @Security Bearer
// @Param request body dto.FactoryRequest true "Factory data"
// @Success 201 {object} dto.FactoryResponse
// @Router /organization/factories [post]
func CreateFactory(c *gin.Context) {
	var req dto.FactoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err)
		return
	}

	if role, _ := middleware.GetUserRole(c); role != "admin" {
		response.Error(c, http.StatusForbidden, errors.New("Only admin can create factories"))
		return
	}

	factory, err := factoryService.Create(req.BaseID, req.Code, req.Name, req.AutoAssignEnabled)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusCreated, dto.FactoryResponse{
		ID:                factory.ID,
		BaseID:            factory.BaseID,
		Code:              factory.Code,
		Name:              factory.Name,
		AutoAssignEnabled: factory.AutoAssignEnabled,
		CreatedAt:         factory.CreatedAt,
		UpdatedAt:         factory.UpdatedAt,
	})
}

// UpdateFactory updates a factory
// @Summary Update factory
// @Tags organization
// @Router /organization/factories/{id} [put]
func UpdateFactory(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, errors.New("Invalid ID"))
		return
	}

	var req dto.FactoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err)
		return
	}

	if role, _ := middleware.GetUserRole(c); role != "admin" {
		response.Error(c, http.StatusForbidden, errors.New("Only admin can update factories"))
		return
	}

	factory, err := factoryService.Update(uint(id), req.BaseID, req.Code, req.Name, req.AutoAssignEnabled)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.FactoryResponse{
		ID:                factory.ID,
		BaseID:            factory.BaseID,
		Code:              factory.Code,
		Name:              factory.Name,
		AutoAssignEnabled: factory.AutoAssignEnabled,
		CreatedAt:         factory.CreatedAt,
		UpdatedAt:         factory.UpdatedAt,
	})
}

// DeleteFactory deletes a factory
// @Summary Delete factory
// @Router /organization/factories/{id} [delete]
func DeleteFactory(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, errors.New("Invalid ID"))
		return
	}

	if role, _ := middleware.GetUserRole(c); role != "admin" {
		response.Error(c, http.StatusForbidden, errors.New("Only admin can delete factories"))
		return
	}

	if err := factoryService.Delete(uint(id)); err != nil {
		handleServiceError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// ListWorkshops returns all workshops
// @Summary Get all workshops
// @Tags organization
// @Router /organization/workshops [get]
func ListWorkshops(c *gin.Context) {
	var workshops []model.Workshop
	var err error

	factoryIDStr := c.Query("factory_id")
	if factoryIDStr != "" {
		factoryID, _ := strconv.ParseUint(factoryIDStr, 10, 32)
		workshops, err = workshopService.ListByFactoryID(uint(factoryID))
	} else {
		workshops, err = workshopService.List()
	}

	if err != nil {
		response.Error(c, http.StatusInternalServerError, err)
		return
	}

	resp := make([]dto.WorkshopResponse, len(workshops))
	for i, w := range workshops {
		// ListByFactoryID does not preload Factory; never dereference it blindly.
		factoryName := ""
		if w.Factory != nil {
			factoryName = w.Factory.Name
		}
		resp[i] = dto.WorkshopResponse{
			ID:          w.ID,
			FactoryID:   w.FactoryID,
			FactoryName: factoryName,
			Code:        w.Code,
			Name:        w.Name,
			CreatedAt:   w.CreatedAt,
			UpdatedAt:   w.UpdatedAt,
		}
	}

	c.JSON(http.StatusOK, resp)
}

// CreateWorkshop creates a new workshop
// @Summary Create workshop
// @Tags organization
// @Router /organization/workshops [post]
func CreateWorkshop(c *gin.Context) {
	var req dto.WorkshopRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err)
		return
	}

	if role, _ := middleware.GetUserRole(c); role != "admin" {
		response.Error(c, http.StatusForbidden, errors.New("Only admin can create workshops"))
		return
	}

	workshop, err := workshopService.Create(req.FactoryID, req.Code, req.Name)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusCreated, dto.WorkshopResponse{
		ID:        workshop.ID,
		FactoryID: workshop.FactoryID,
		Code:      workshop.Code,
		Name:      workshop.Name,
		CreatedAt: workshop.CreatedAt,
		UpdatedAt: workshop.UpdatedAt,
	})
}

// UpdateWorkshop updates a workshop
// @Summary Update workshop
// @Router /organization/workshops/{id} [put]
func UpdateWorkshop(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, errors.New("Invalid ID"))
		return
	}

	var req dto.WorkshopRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err)
		return
	}

	if role, _ := middleware.GetUserRole(c); role != "admin" {
		response.Error(c, http.StatusForbidden, errors.New("Only admin can update workshops"))
		return
	}

	workshop, err := workshopService.Update(uint(id), req.FactoryID, req.Code, req.Name)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, dto.WorkshopResponse{
		ID:        workshop.ID,
		FactoryID: workshop.FactoryID,
		Code:      workshop.Code,
		Name:      workshop.Name,
		CreatedAt: workshop.CreatedAt,
		UpdatedAt: workshop.UpdatedAt,
	})
}

// DeleteWorkshop deletes a workshop
// @Summary Delete workshop
// @Router /organization/workshops/{id} [delete]
func DeleteWorkshop(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, errors.New("Invalid ID"))
		return
	}

	if role, _ := middleware.GetUserRole(c); role != "admin" {
		response.Error(c, http.StatusForbidden, errors.New("Only admin can delete workshops"))
		return
	}

	if err := workshopService.Delete(uint(id)); err != nil {
		handleServiceError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// =====================================================
// Equipment Type APIs
// =====================================================

// ListEquipmentTypes returns all equipment types
// @Summary Get all equipment types
// @Tags equipment
// @Router /equipment/types [get]
func ListEquipmentTypes(c *gin.Context) {
	types, err := equipmentTypeService.List()
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err)
		return
	}

	resp := make([]dto.EquipmentTypeResponse, len(types))
	for i, t := range types {
		resp[i] = dto.EquipmentTypeResponse{
			ID:         t.ID,
			Name:       t.Name,
			Category:   t.Category,
			TemplateID: t.InspectionTemplateID,
			CreatedAt:  t.CreatedAt,
		}
	}

	c.JSON(http.StatusOK, resp)
}

// CreateEquipmentType creates a new equipment type
// @Summary Create equipment type
// @Tags equipment
// @Router /equipment/types [post]
func CreateEquipmentType(c *gin.Context) {
	var req dto.EquipmentTypeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err)
		return
	}

	if role, _ := middleware.GetUserRole(c); role != "admin" && role != "engineer" {
		response.Error(c, http.StatusForbidden, errors.New("Insufficient permissions"))
		return
	}

	equipmentType, err := equipmentTypeService.Create(req.Name, req.Category)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusCreated, dto.EquipmentTypeResponse{
		ID:        equipmentType.ID,
		Name:      equipmentType.Name,
		Category:  equipmentType.Category,
		CreatedAt: equipmentType.CreatedAt,
	})
}

// equipmentTypeWriteAllowed mirrors the admin/engineer rule CreateEquipmentType
// enforces; the route group also admits supervisor.
func equipmentTypeWriteAllowed(c *gin.Context) bool {
	role, _ := middleware.GetUserRole(c)
	return role == "admin" || role == "engineer"
}

// UpdateEquipmentType renames an equipment type
// @Summary Update equipment type
// @Tags equipment
// @Router /equipment/types/{id} [put]
func UpdateEquipmentType(c *gin.Context) {
	if !equipmentTypeWriteAllowed(c) {
		response.Error(c, http.StatusForbidden, errors.New("Insufficient permissions"))
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, http.StatusBadRequest, errors.New("invalid equipment type id"))
		return
	}

	var req dto.EquipmentTypeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err)
		return
	}

	equipmentType, err := equipmentTypeService.Update(uint(id), req.Name, req.Category)
	if err != nil {
		if errors.Is(err, service.ErrNotFound) {
			response.Error(c, http.StatusNotFound, err)
			return
		}
		response.Error(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, dto.EquipmentTypeResponse{
		ID:        equipmentType.ID,
		Name:      equipmentType.Name,
		Category:  equipmentType.Category,
		CreatedAt: equipmentType.CreatedAt,
	})
}

// DeleteEquipmentType removes an unused equipment type
// @Summary Delete equipment type
// @Tags equipment
// @Router /equipment/types/{id} [delete]
func DeleteEquipmentType(c *gin.Context) {
	if !equipmentTypeWriteAllowed(c) {
		response.Error(c, http.StatusForbidden, errors.New("Insufficient permissions"))
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, http.StatusBadRequest, errors.New("invalid equipment type id"))
		return
	}

	if err := equipmentTypeService.Delete(uint(id)); err != nil {
		// The service refuses to delete a type that still owns equipment.
		if strings.Contains(err.Error(), "existing equipment") {
			response.Error(c, http.StatusConflict, err)
			return
		}
		response.Error(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "deleted"})
}

// =====================================================
// Equipment APIs
// =====================================================

// ListEquipment returns paginated equipment list
// @Summary Get equipment list
// @Tags equipment
// @Router /equipment [get]
func ListEquipment(c *gin.Context) {
	var query dto.EquipmentQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		response.Error(c, http.StatusBadRequest, err)
		return
	}

	// Set default pagination
	if query.Page == 0 {
		query.Page = 1
	}
	if query.PageSize == 0 {
		query.PageSize = 20
	}

	filter := &service.EquipmentFilter{
		Code:           query.Code,
		Name:           query.Name,
		TypeID:         query.TypeID,
		FactoryID:      query.FactoryID,
		WorkshopID:     query.WorkshopID,
		Status:         query.Status,
		LifecyclePhase: query.LifecyclePhase,
		Page:           query.Page,
		PageSize:       query.PageSize,
	}

	u, _ := currentUser(c)
	scope := authz.Resolve(u)
	if !scope.Unrestricted {
		if query.FactoryID != nil && !scope.Allows(*query.FactoryID) {
			c.JSON(http.StatusForbidden, gin.H{"error": "无权跨工厂查看其他工厂的设备资产"})
			return
		}
		if query.FactoryID == nil {
			if scope.FactoryIDs == nil {
				filter.FactoryScope = repository.FactoryScope{}
			} else {
				filter.FactoryScope = repository.FactoryScope(scope.FactoryIDs)
			}
		}
	}

	result, err := equipmentService.List(filter)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err)
		return
	}

	resp := make([]dto.EquipmentResponse, len(result.Items))
	for i, e := range result.Items {
		resp[i] = equipmentToResponse(&e)
	}

	c.JSON(http.StatusOK, dto.EquipmentListResponse{
		Total: result.Total,
		Items: resp,
	})
}

// GetEquipment returns a single equipment by ID
// @Summary Get equipment by ID
// @Tags equipment
// @Router /equipment/{id} [get]
func GetEquipment(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, errors.New("Invalid ID"))
		return
	}

	equipment, err := equipmentService.GetByID(uint(id))
	if err != nil {
		handleServiceError(c, err)
		return
	}

	if equipment.Workshop != nil {
		u, _ := currentUser(c)
		if !authz.Resolve(u).Allows(equipment.Workshop.FactoryID) {
			c.JSON(http.StatusForbidden, gin.H{"error": "无权查看其他工厂的设备资产"})
			return
		}
	}

	c.JSON(http.StatusOK, equipmentToResponse(equipment))
}

// GetEquipmentByQRCode returns equipment by QR code
// @Summary Get equipment by QR code
// @Tags equipment
// @Router /equipment/qr/{code} [get]
func GetEquipmentByQRCode(c *gin.Context) {
	qrCode := c.Param("code")

	equipment, err := equipmentService.GetByQRCode(qrCode)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Error(c, http.StatusNotFound, service.ErrNotFound)
			return
		}
		handleServiceError(c, err)
		return
	}

	if equipment.Workshop != nil {
		u, _ := currentUser(c)
		if !authz.Resolve(u).Allows(equipment.Workshop.FactoryID) {
			c.JSON(http.StatusForbidden, gin.H{"error": "无权查看其他工厂的设备资产"})
			return
		}
	}

	c.JSON(http.StatusOK, equipmentToResponse(equipment))
}

// GetEquipmentQRCode returns equipment QR code as base64
// @Summary Get equipment QR code
// @Tags equipment
// @Router /equipment/{id}/qrcode [get]
func GetEquipmentQRCode(c *gin.Context) {
	idStr := c.Param("id")
	id, err := strconv.ParseUint(idStr, 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, errors.New("Invalid ID"))
		return
	}

	equipment, err := equipmentService.GetByID(uint(id))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Error(c, http.StatusNotFound, service.ErrNotFound)
			return
		}
		handleServiceError(c, err)
		return
	}

	if equipment.Workshop != nil {
		u, _ := currentUser(c)
		if !authz.Resolve(u).Allows(equipment.Workshop.FactoryID) {
			c.JSON(http.StatusForbidden, gin.H{"error": "无权查看其他工厂的设备资产"})
			return
		}
	}

	// Generate QR code (using the unique qr_code field)
	png, err := qrcode.GenerateForQRCode(equipment.QRCode)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, errors.New("Failed to generate QR code"))
		return
	}

	// Encode to base64
	base64Data := base64.StdEncoding.EncodeToString(png)

	c.JSON(http.StatusOK, dto.QRCodeResponse{
		EquipmentID: equipment.ID,
		Code:        equipment.Code,
		Name:        equipment.Name,
		QRCodeData:  "data:image/png;base64," + base64Data,
	})
}

func canManageEquipmentRole(c *gin.Context) bool {
	if role, _ := middleware.GetUserRole(c); role != "admin" && role != "supervisor" && role != "engineer" {
		response.Error(c, http.StatusForbidden, errors.New("Insufficient permissions"))
		return false
	}
	return true
}

func checkWorkshopFactoryAccess(c *gin.Context, workshopID uint) bool {
	u, ok := currentUser(c)
	if !ok {
		return false
	}
	scope := authz.Resolve(u)
	if scope.Unrestricted {
		return true
	}
	ws, err := workshopService.GetByID(workshopID)
	if err != nil {
		handleServiceError(c, err)
		return false
	}
	if !scope.Allows(ws.FactoryID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作其他工厂的设备"})
		return false
	}
	return true
}

func checkEquipmentFactoryAccess(c *gin.Context, equipID uint) bool {
	u, ok := currentUser(c)
	if !ok {
		return false
	}
	scope := authz.Resolve(u)
	if scope.Unrestricted {
		return true
	}
	existing, err := equipmentService.GetByID(equipID)
	if err != nil {
		handleServiceError(c, err)
		return false
	}
	if existing.Workshop != nil && !scope.Allows(existing.Workshop.FactoryID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作其他工厂的设备"})
		return false
	}
	return true
}

// CreateEquipment creates new equipment
// @Summary Create equipment
// @Tags equipment
// @Router /equipment [post]
func CreateEquipment(c *gin.Context) {
	var req dto.EquipmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err)
		return
	}

	if !canManageEquipmentRole(c) || !checkWorkshopFactoryAccess(c, req.WorkshopID) {
		return
	}

	createReq := &service.CreateEquipmentRequest{
		Code:                   req.Code,
		Name:                   req.Name,
		TypeID:                 req.TypeID,
		WorkshopID:             req.WorkshopID,
		Spec:                   req.Spec,
		PurchaseDate:           req.PurchaseDate,
		Status:                 req.Status,
		LifecyclePhase:         req.LifecyclePhase,
		DedicatedMaintenanceID: req.DedicatedMaintenanceID,
		PositionX:              req.PositionX,
		PositionY:              req.PositionY,
	}

	equipment, err := equipmentService.Create(createReq)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusCreated, equipmentToResponse(equipment))
}

// UpdateEquipment updates equipment
// @Summary Update equipment
// @Tags equipment
// @Router /equipment/{id} [put]
func UpdateEquipment(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, errors.New("Invalid ID"))
		return
	}

	var req dto.EquipmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, err)
		return
	}

	if !canManageEquipmentRole(c) || !checkEquipmentFactoryAccess(c, uint(id)) {
		return
	}
	if req.WorkshopID > 0 && !checkWorkshopFactoryAccess(c, req.WorkshopID) {
		return
	}

	updateReq := &service.UpdateEquipmentRequest{
		Code:                   req.Code,
		Name:                   req.Name,
		TypeID:                 req.TypeID,
		WorkshopID:             req.WorkshopID,
		Spec:                   req.Spec,
		PurchaseDate:           req.PurchaseDate,
		Status:                 req.Status,
		LifecyclePhase:         req.LifecyclePhase,
		DedicatedMaintenanceID: req.DedicatedMaintenanceID,
		PositionX:              req.PositionX,
		PositionY:              req.PositionY,
	}

	equipment, err := equipmentService.Update(uint(id), updateReq)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, equipmentToResponse(equipment))
}

// DeleteEquipment deletes equipment
// @Summary Delete equipment
// @Tags equipment
// @Router /equipment/{id} [delete]
func DeleteEquipment(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, errors.New("Invalid ID"))
		return
	}

	if role, _ := middleware.GetUserRole(c); role != "admin" {
		response.Error(c, http.StatusForbidden, errors.New("Only admin can delete equipment"))
		return
	}

	if err := equipmentService.Delete(uint(id)); err != nil {
		handleServiceError(c, err)
		return
	}

	c.Status(http.StatusNoContent)
}

// ScrapEquipment marks equipment as scrapped
// @Summary Scrap equipment
// @Tags equipment
// @Router /equipment/{id}/scrap [post]
func ScrapEquipment(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, errors.New("Invalid ID"))
		return
	}

	if !canManageEquipmentRole(c) || !checkEquipmentFactoryAccess(c, uint(id)) {
		return
	}

	if err := equipmentService.Scrap(uint(id)); err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Equipment scrapped successfully"})
}

// SealEquipment marks equipment as stopped/sealed
// @Summary Seal equipment
// @Tags equipment
// @Router /equipment/{id}/seal [post]
func SealEquipment(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, errors.New("Invalid ID"))
		return
	}

	if !canManageEquipmentRole(c) || !checkEquipmentFactoryAccess(c, uint(id)) {
		return
	}

	if err := equipmentService.Seal(uint(id)); err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Equipment sealed successfully"})
}

// EnableEquipment marks equipment as running
// @Summary Enable equipment
// @Tags equipment
// @Router /equipment/{id}/enable [post]
func EnableEquipment(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.Error(c, http.StatusBadRequest, errors.New("Invalid ID"))
		return
	}

	if !canManageEquipmentRole(c) || !checkEquipmentFactoryAccess(c, uint(id)) {
		return
	}

	if err := equipmentService.Enable(uint(id)); err != nil {
		handleServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Equipment enabled successfully"})
}

// GetEquipmentStatistics returns equipment statistics
// @Summary Get equipment statistics
// @Tags equipment
// @Router /equipment/statistics [get]
func GetEquipmentStatistics(c *gin.Context) {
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

	stats, err := equipmentService.GetStatistics(repoScope)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, err)
		return
	}

	c.JSON(http.StatusOK, dto.EquipmentStatistics{
		Total:      stats.Total,
		Running:    stats.Running,
		Stopped:    stats.Stopped,
		Maintenance: stats.Maintenance,
		Scrapped:   stats.Scrapped,
	})
}

// =====================================================
// Helper Functions
// =====================================================

func equipmentToResponse(e *model.Equipment) dto.EquipmentResponse {
	r := dto.EquipmentResponse{
		ID:                      e.ID,
		Code:                    e.Code,
		Name:                    e.Name,
		TypeID:                  e.TypeID,
		WorkshopID:              e.WorkshopID,
		QRCode:                  e.QRCode,
		Spec:                    e.Spec,
		PurchaseDate:            e.PurchaseDate,
		Status:                  e.Status,
		LifecyclePhase:          e.LifecyclePhase,
		DedicatedMaintenanceID:  e.DedicatedMaintenanceID,
		PositionX:               e.PositionX,
		PositionY:               e.PositionY,
		CreatedAt:               e.CreatedAt,
		UpdatedAt:               e.UpdatedAt,
	}

	if e.Type != nil {
		r.TypeName = e.Type.Name
	}
	if e.Workshop != nil {
		r.WorkshopName = e.Workshop.Name
		r.FactoryID = e.Workshop.FactoryID
		if e.Workshop.Factory != nil {
			r.FactoryName = e.Workshop.Factory.Name
		}
	}
	if e.DedicatedMaintenance != nil {
		r.DedicatedMaintenanceName = e.DedicatedMaintenance.Name
	}

	return r
}

func handleServiceError(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	if err == service.ErrNotFound {
		status = http.StatusNotFound
	} else if err == service.ErrDuplicateCode {
		status = http.StatusConflict
	}
	response.Error(c, status, err)
}

// currentUser rebuilds the authenticated user from the request context. Handlers
// that need authorization need the user's identity (not just the decoded token
// claims) because factory access is resolved from the database.
func currentUser(c *gin.Context) (model.User, bool) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		return model.User{}, false
	}
	if repository.DB != nil {
		if dbUser, err := repository.NewUserRepository().GetByID(userID); err == nil && dbUser != nil {
			return *dbUser, true
		}
	}
	role, _ := middleware.GetUserRole(c)
	factoryID, _ := middleware.GetFactoryID(c)
	return model.User{
		BaseModel: model.BaseModel{ID: userID},
		Role:      model.UserRole(role),
		FactoryID: factoryID,
	}, true
}
