package dto

// Auth DTOs
type LoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type LoginResponse struct {
	Token             string  `json:"token"`
	ExpireAt          int64   `json:"expire_at"`
	UserInfo          UserInfo `json:"user_info"`
	MustChangePassword bool   `json:"must_change_password"`
}

type UserInfo struct {
	ID                uint    `json:"id"`
	Username          string  `json:"username"`
	Name              string  `json:"name"`
	Role              string  `json:"role"`
	FactoryID         *uint   `json:"factory_id"`
	FactoryIDs        []uint  `json:"factory_ids"`
	ApprovalStatus    string  `json:"approval_status"`
	MustChangePassword bool   `json:"must_change_password"`
	LarkOpenID        *string `json:"lark_openid"`
}

type RefreshTokenRequest struct {
	Token string `json:"token" binding:"required"`
}

type RefreshTokenResponse struct {
	Token    string `json:"token"`
	ExpireAt int64  `json:"expire_at"`
}

// Change Password DTOs
type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required,min=6"`
}

// User Application DTOs
type UserApplicationRequest struct {
	Username  string `json:"username" binding:"required,min=3,max=50"`
	Password  string `json:"password" binding:"required,min=6"`
	Name      string `json:"name" binding:"required,max=100"`
	Role      string `json:"role" binding:"required,oneof=admin supervisor engineer maintenance operator"`
	FactoryID *uint  `json:"factory_id"`
	Phone     string `json:"phone" binding:"omitempty,max=20"`
}

type UserApplicationResponse struct {
	ID        uint   `json:"id"`
	Username  string `json:"username"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Phone     string `json:"phone"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

// User Management DTOs
type CreateUserRequest struct {
	Username  string `json:"username" binding:"required,min=3,max=50"`
	Password  string `json:"password" binding:"required,min=6"`
	Name      string `json:"name" binding:"required,max=100"`
	Role      string `json:"role" binding:"required,oneof=admin supervisor engineer maintenance operator"`
	FactoryID *uint  `json:"factory_id"`
	Phone     string `json:"phone" binding:"omitempty,max=20"`
}

type UpdateUserRequest struct {
	Name      string `json:"name" binding:"omitempty,max=100"`
	Role      string `json:"role" binding:"omitempty,oneof=admin supervisor engineer maintenance operator"`
	FactoryID *uint  `json:"factory_id"`
	BaseID    *uint  `json:"base_id"`
	Phone     string `json:"phone" binding:"omitempty,max=20"`
	IsActive  *bool  `json:"is_active"`
}

type ApproveUserRequest struct {
	Approve bool   `json:"approve"`
	Reason  string `json:"reason,omitempty"`
}

type UserListResponse struct {
	ID                uint   `json:"id"`
	Username          string `json:"username"`
	Name              string `json:"name"`
	Role              string `json:"role"`
	Phone             string `json:"phone"`
	IsActive          bool   `json:"is_active"`
	ApprovalStatus    string `json:"approval_status"`
	MustChangePassword bool   `json:"must_change_password"`
	FactoryID         *uint  `json:"factory_id"`
	FactoryIDs        []uint `json:"factory_ids"`
	CreatedAt         string `json:"created_at"`
}

type LarkConfigReq struct {
	AppID             string `json:"app_id"`
	AppSecret         string `json:"app_secret"`
	VerificationToken string `json:"verification_token"`
	EncryptKey        string `json:"encrypt_key"`
}

type LarkConfigResp struct {
	AppID             string `json:"app_id"`
	HasAppSecret      bool   `json:"has_app_secret"`
	VerificationToken string `json:"verification_token"`
	HasEncryptKey     bool   `json:"has_encrypt_key"`
	WebhookURL        string `json:"webhook_url"`
}

// API Key DTOs
type CreateAPIKeyRequest struct {
	Name        string   `json:"name" binding:"required"`
	Description string   `json:"description"`
	Scopes      []string `json:"scopes"`       // List of allowed scopes
	RateLimit   int      `json:"rate_limit"`   // Requests per minute
	ExpiresIn   int      `json:"expires_in"`   // Days, 0 for never
}

type APIKeyResponse struct {
	ID          uint    `json:"id"`
	Key         string  `json:"key,omitempty"` // Only shown on creation
	Name        string  `json:"name"`
	Description string  `json:"description"`
	Scopes      string  `json:"scopes"`
	RateLimit   int     `json:"rate_limit"`
	LastUsedAt  *string `json:"last_used_at"`
	ExpiresAt   *string `json:"expires_at"`
	IsActive    bool    `json:"is_active"`
	CreatedAt   string  `json:"created_at"`
}

// SetUserFactoriesRequest replaces a user's factory grants.
type SetUserFactoriesRequest struct {
	FactoryIDs []uint `json:"factory_ids" binding:"required"`
}
