package jwt

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var (
	ErrTokenInvalid = errors.New("token 无效")
	ErrTokenExpired = errors.New("token 已过期")
	ErrTokenTypeErr = errors.New("token 类型不匹配")
)

const (
	// AccessTokenTTL access token 有效期（2 小时）
	AccessTokenTTL = 2 * time.Hour
	// RefreshTokenTTL refresh token 有效期（30 天）
	RefreshTokenTTL = 30 * 24 * time.Hour
)

// GenerateToken 生成 JWT access Token
func GenerateToken(secret, issuer string, expireHour, userID int, roleIds []int) (string, error) {
	return GenerateTokenWithType(secret, issuer, time.Duration(expireHour)*time.Hour, TokenTypeAccess, userID, roleIds)
}

// GenerateTokenWithType 生成指定类型与有效期的 JWT Token
func GenerateTokenWithType(secret, issuer string, expire time.Duration, tokenType string, userID int, roleIds []int) (string, error) {
	now := time.Now()
	claims := CustomClaims{
		UserID:    userID,
		RoleIds:   roleIds,
		TokenType: tokenType,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(expire)),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			Issuer:    issuer,
			ID:        newJTI(),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

// GenerateTokenPair 生成 access token + refresh token 双 token
func GenerateTokenPair(secret, issuer string, userID int, roleIds []int) (string, string, error) {
	accessToken, err := GenerateTokenWithType(secret, issuer, AccessTokenTTL, TokenTypeAccess, userID, roleIds)
	if err != nil {
		return "", "", err
	}
	refreshToken, err := GenerateTokenWithType(secret, issuer, RefreshTokenTTL, TokenTypeRefresh, userID, roleIds)
	if err != nil {
		return "", "", err
	}
	return accessToken, refreshToken, nil
}

func newJTI() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return hex.EncodeToString([]byte(time.Now().Format(time.RFC3339Nano)))
	}
	return hex.EncodeToString(b)
}

// ParseToken 解析 JWT Token（拒绝 refresh token 作为 access token 使用）
func ParseToken(secret, tokenString string) (*CustomClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &CustomClaims{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))

	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrTokenExpired
		}
		return nil, ErrTokenInvalid
	}

	claims, ok := token.Claims.(*CustomClaims)
	if !ok || !token.Valid {
		return nil, ErrTokenInvalid
	}
	// 带 refresh 类型标记的 token 不允许通过普通 access 解析
	if claims.TokenType == TokenTypeRefresh {
		return nil, ErrTokenTypeErr
	}
	return claims, nil
}

// ParseAccessToken 解析并校验 access token（仅允许 access 类型或历史无类型标记 token）
func ParseAccessToken(secret, tokenString string) (*CustomClaims, error) {
	claims, err := ParseToken(secret, tokenString)
	if err != nil {
		return nil, err
	}
	if claims.TokenType != "" && claims.TokenType != TokenTypeAccess {
		return nil, ErrTokenTypeErr
	}
	return claims, nil
}

// ParseRefreshToken 解析并校验 refresh token（必须是 refresh 类型）
func ParseRefreshToken(secret, tokenString string) (*CustomClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &CustomClaims{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))

	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrTokenExpired
		}
		return nil, ErrTokenInvalid
	}

	claims, ok := token.Claims.(*CustomClaims)
	if !ok || !token.Valid {
		return nil, ErrTokenInvalid
	}
	if claims.TokenType != TokenTypeRefresh {
		return nil, ErrTokenTypeErr
	}
	return claims, nil
}

// RefreshToken 刷新 Token
func RefreshToken(secret, issuer string, expireHour int, tokenString string) (string, error) {
	claims, err := ParseAccessToken(secret, tokenString)
	if err != nil {
		return "", err
	}

	return GenerateToken(secret, issuer, expireHour, claims.UserID, claims.RoleIds)
}
