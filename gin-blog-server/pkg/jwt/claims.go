package jwt

import "github.com/golang-jwt/jwt/v5"

const (
	// TokenTypeAccess access token 类型
	TokenTypeAccess = "access"
	// TokenTypeRefresh refresh token 类型
	TokenTypeRefresh = "refresh"
)

// CustomClaims 自定义 JWT Claims
type CustomClaims struct {
	UserID    int    `json:"user_id"`
	RoleIds   []int  `json:"role_ids"`
	TokenType string `json:"token_type,omitempty"`
	jwt.RegisteredClaims
}

// GetUserID 获取用户 ID
func (c *CustomClaims) GetUserID() int {
	return c.UserID
}

// GetRoleIds 获取角色 ID 列表
func (c *CustomClaims) GetRoleIds() []int {
	return c.RoleIds
}
