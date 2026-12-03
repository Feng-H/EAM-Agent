package v1

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ems/backend/internal/authz"
	"github.com/ems/backend/internal/dto"
	"github.com/ems/backend/internal/model"
	"github.com/ems/backend/internal/middleware"
	"github.com/ems/backend/internal/repository"
	"github.com/ems/backend/pkg/jwt"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var db *gorm.DB

func InitAuth(database *gorm.DB) {
	db = database
}

// Login handles user login
func Login(c *gin.Context) {
	var req dto.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var user model.User
	if err := db.Where("username = ?", req.Username).First(&user).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "用户名或密码错误"})
		return
	}

	if !user.IsActive {
		c.JSON(http.StatusForbidden, gin.H{"error": "Account is disabled"})
		return
	}

	if user.ApprovalStatus != model.ApprovalStatusApproved {
		c.JSON(http.StatusForbidden, gin.H{"error": "Account is not approved yet", "status": string(user.ApprovalStatus)})
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "用户名或密码错误"})
		return
	}

	token, err := jwt.GenerateToken(user.ID, string(user.Role), user.FactoryID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token"})
		return
	}

	c.JSON(http.StatusOK, dto.LoginResponse{
		Token:             token,
		ExpireAt:          time.Now().Add(24 * time.Hour).Unix(),
		UserInfo:          dto.UserInfo{
			ID:                user.ID,
			Username:          user.Username,
			Name:              user.Name,
			Role:              string(user.Role),
			FactoryID:         user.FactoryID,
			FactoryIDs:        authz.FactoryIDs(user),
			ApprovalStatus:    string(user.ApprovalStatus),
			MustChangePassword: user.MustChangePassword,
			LarkOpenID:        user.LarkOpenID,
		},
		MustChangePassword: user.MustChangePassword,
	})
}

// GetCurrentUser returns current user info
func GetCurrentUser(c *gin.Context) {
	userID, _ := middleware.GetUserID(c)
	var user model.User
	if err := db.First(&user, userID).Error; err != nil {
		c.JSON(404, gin.H{"error": "用户不存在"})
		return
	}
	c.JSON(200, dto.UserInfo{
		ID: user.ID, Username: user.Username, Name: user.Name, Role: string(user.Role),
		FactoryID: user.FactoryID, FactoryIDs: authz.FactoryIDs(user),
		ApprovalStatus: string(user.ApprovalStatus), MustChangePassword: user.MustChangePassword,
		LarkOpenID: user.LarkOpenID,
	})
}

// RefreshToken refreshes an expired token
func RefreshToken(c *gin.Context) {
	var req dto.RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	token, err := jwt.RefreshToken(req.Token)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, dto.RefreshTokenResponse{
		Token: token, ExpireAt: time.Now().Add(24 * time.Hour).Unix(),
	})
}

// ChangePassword allows user to change password
func ChangePassword(c *gin.Context) {
	userID, _ := middleware.GetUserID(c)
	var req dto.ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	var user model.User
	if err := db.First(&user, userID).Error; err != nil { c.JSON(404, gin.H{"error": "用户不存在"}); return }

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.OldPassword)); err != nil {
		c.JSON(400, gin.H{"error": "原密码错误"})
		return
	}

	h, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(500, gin.H{"error": "Failed to hash password"})
		return
	}
	user.PasswordHash = string(h)
	user.MustChangePassword = false
	user.FirstLogin = false
	db.Save(&user)
	c.JSON(200, gin.H{"message": "密码修改成功"})
}

// ApplyForAccount handles account application
func ApplyForAccount(c *gin.Context) {
	var req dto.UserApplicationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	// Role validation — only allow operator and maintenance for self-registration
	allowedRoles := map[string]bool{"operator": true, "maintenance": true}
	if !allowedRoles[req.Role] {
		c.JSON(400, gin.H{"error": "Only operator and maintenance roles are allowed for self-registration"})
		return
	}

	// Check duplicate username
	var existing model.User
	if err := db.Where("username = ?", req.Username).First(&existing).Error; err == nil {
		c.JSON(409, gin.H{"error": "用户名已存在"})
		return
	}

	h, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(500, gin.H{"error": "Failed to hash password"})
		return
	}
	user := model.User{
		Username: req.Username, PasswordHash: string(h), Name: req.Name,
		Role: model.UserRole(req.Role), FactoryID: req.FactoryID, Phone: req.Phone,
		IsActive: true, ApprovalStatus: model.ApprovalStatusPending, MustChangePassword: true, FirstLogin: true,
	}
	db.Create(&user)
	c.JSON(201, gin.H{"message": "申请提交成功"})
}

// GetPendingApplications (Memory proxy in main.go)
func GetPendingApplications(c *gin.Context) {
	var users []model.User
	db.Where("approval_status = ?", model.ApprovalStatusPending).Find(&users)
	res := make([]dto.UserListResponse, len(users))
	for i, u := range users {
		res[i] = dto.UserListResponse{
			ID: u.ID, Username: u.Username, Name: u.Name, Role: string(u.Role),
			Phone: u.Phone, IsActive: u.IsActive, ApprovalStatus: string(u.ApprovalStatus),
			FactoryID: u.FactoryID, CreatedAt: u.CreatedAt.Format("2006-01-02 15:04:05"),
		}
	}
	c.JSON(200, res)
}

// ApproveApplication (Memory proxy in main.go)
func ApproveApplication(c *gin.Context) {
	targetID := c.Param("id")
	var req dto.ApproveUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	var u model.User
	if db.First(&u, targetID).Error != nil { c.JSON(404, gin.H{"error": "用户不存在"}); return }
	if req.Approve { u.ApprovalStatus = model.ApprovalStatusApproved } else { u.ApprovalStatus = model.ApprovalStatusRejected }
	db.Save(&u)
	c.JSON(200, gin.H{"message": "审核完成"})
}

// GetUsers lists users within the caller's factory scope.
func GetUsers(c *gin.Context) {
	u, ok := currentUser(c)
	if !ok {
		return
	}
	scope := authz.Resolve(u)
	query := db.Model(&model.User{})
	if !scope.Unrestricted {
		if len(scope.FactoryIDs) == 0 {
			c.JSON(200, []dto.UserListResponse{})
			return
		}
		query = query.Where(
			"factory_id IN ? OR id IN (SELECT user_id FROM user_factories WHERE factory_id IN ?)",
			scope.FactoryIDs, scope.FactoryIDs,
		)
	}

	var users []model.User
	query.Find(&users)

	res := make([]dto.UserListResponse, len(users))
	for i, usr := range users {
		res[i] = dto.UserListResponse{
			ID: usr.ID, Username: usr.Username, Name: usr.Name, Role: string(usr.Role),
			Phone: usr.Phone, IsActive: usr.IsActive, ApprovalStatus: string(usr.ApprovalStatus),
			FactoryID: usr.FactoryID, CreatedAt: usr.CreatedAt.Format("2006-01-02 15:04:05"),
		}
	}
	c.JSON(200, res)
}

// CreateUser creates a new user account.
func CreateUser(c *gin.Context) {
	var req dto.CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	h, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(500, gin.H{"error": "Failed to hash password"})
		return
	}
	u := model.User{
		Username: req.Username, PasswordHash: string(h), Name: req.Name,
		Role: model.UserRole(req.Role), FactoryID: req.FactoryID, Phone: req.Phone,
		IsActive: true, ApprovalStatus: model.ApprovalStatusApproved, MustChangePassword: true, FirstLogin: true,
	}
	db.Create(&u)
	if u.FactoryID != nil && *u.FactoryID > 0 {
		_ = repository.NewUserFactoryRepository().ReplaceForUser(u.ID, []uint{*u.FactoryID})
	}
	c.JSON(201, gin.H{"message": "用户创建成功"})
}

// UpdateUser updates an existing user's profile and primary factory.
func UpdateUser(c *gin.Context) {
	targetID := c.Param("id")
	var req dto.UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	var u model.User
	if db.First(&u, targetID).Error != nil { c.JSON(404, gin.H{"error": "用户不存在"}); return }
	if req.Name != "" { u.Name = req.Name }
	if req.Role != "" { u.Role = model.UserRole(req.Role) }
	u.FactoryID = req.FactoryID
	u.BaseID = req.BaseID
	db.Save(&u)
	if req.FactoryID != nil && *req.FactoryID > 0 {
		_ = repository.NewUserFactoryRepository().ReplaceForUser(u.ID, []uint{*req.FactoryID})
	} else {
		_ = repository.NewUserFactoryRepository().ReplaceForUser(u.ID, nil)
	}
	c.JSON(200, gin.H{"message": "用户更新成功"})
}

// =====================================================
// API Key Management
// =====================================================

// CreateAPIKey creates a new API key for the current user
func CreateAPIKey(c *gin.Context) {
	userID, _ := middleware.GetUserID(c)
	var req dto.CreateAPIKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Generate key: ems_ + 32 random chars
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate key"})
		return
	}
	plainKey := "ems_" + hex.EncodeToString(bytes)

	// Hash for storage
	hash := sha256.Sum256([]byte(plainKey))
	hashedKey := hex.EncodeToString(hash[:])

	var expiresAt *time.Time
	if req.ExpiresIn > 0 {
		t := time.Now().AddDate(0, 0, req.ExpiresIn)
		expiresAt = &t
	}

	apiKey := model.UserAPIKey{
		UserID:      userID,
		Key:         hashedKey,
		Name:        req.Name,
		Description: req.Description,
		Scopes:      strings.Join(req.Scopes, ","),
		RateLimit:   req.RateLimit,
		ExpiresAt:   expiresAt,
		IsActive:    true,
	}

	if err := db.Create(&apiKey).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save API key"})
		return
	}

	c.JSON(http.StatusCreated, dto.APIKeyResponse{
		ID:          apiKey.ID,
		Key:         plainKey, // Only shown once
		Name:        apiKey.Name,
		Description: apiKey.Description,
		Scopes:      apiKey.Scopes,
		RateLimit:   apiKey.RateLimit,
		ExpiresAt:   formatTimePtr(apiKey.ExpiresAt),
		IsActive:    apiKey.IsActive,
		CreatedAt:   apiKey.CreatedAt.Format("2006-01-02 15:04:05"),
	})
}

// ListAPIKeys lists API keys for the current user
func ListAPIKeys(c *gin.Context) {
	userID, _ := middleware.GetUserID(c)
	var keys []model.UserAPIKey
	if err := db.Where("user_id = ?", userID).Find(&keys).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch API keys"})
		return
	}

	response := make([]dto.APIKeyResponse, len(keys))
	for i, k := range keys {
		response[i] = dto.APIKeyResponse{
			ID:          k.ID,
			Name:        k.Name,
			Description: k.Description,
			Scopes:      k.Scopes,
			RateLimit:   k.RateLimit,
			LastUsedAt:  formatTimePtr(k.LastUsedAt),
			ExpiresAt:   formatTimePtr(k.ExpiresAt),
			IsActive:    k.IsActive,
			CreatedAt:   k.CreatedAt.Format("2006-01-02 15:04:05"),
		}
	}

	c.JSON(http.StatusOK, response)
}

// DeleteAPIKey deletes an API key
func DeleteAPIKey(c *gin.Context) {
	userID, _ := middleware.GetUserID(c)
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ID"})
		return
	}

	if err := db.Where("id = ? AND user_id = ?", uint(id), userID).Delete(&model.UserAPIKey{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete API key"})
		return
	}

	c.Status(http.StatusNoContent)
}

func formatTimePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format("2006-01-02 15:04:05")
	return &s
}

// SetUserFactories replaces a user's factory grants. Admin only (enforced by the
// route group). The first id also becomes the primary factory so existing
// single-factory code paths and reports keep a sensible default.
//
// PUT /api/v1/users/:id/factories  {"factory_ids": [1,2]}
func SetUserFactories(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user id"})
		return
	}

	var req dto.SetUserFactoriesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var user model.User
	if err := db.First(&user, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "用户不存在"})
		return
	}

	// Every granted factory must exist; a typo must not silently widen a scope.
	for _, factoryID := range req.FactoryIDs {
		var count int64
		if err := db.Model(&model.Factory{}).Where("id = ?", factoryID).Count(&count).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "factory lookup failed"})
			return
		}
		if count == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("工厂 %d 不存在", factoryID)})
			return
		}
	}

	repo := repository.NewUserFactoryRepository()
	if err := repo.ReplaceForUser(user.ID, req.FactoryIDs); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if len(req.FactoryIDs) > 0 {
		user.FactoryID = &req.FactoryIDs[0]
	} else {
		user.FactoryID = nil
	}
	if err := db.Save(&user).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "工厂权限已更新", "factory_ids": authz.FactoryIDs(user)})
}
