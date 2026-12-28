package jwt

import (
	"errors"
	"testing"
	"time"
)

const testSecret = "test-secret-for-ac08"

// # AC-08 登录签发 access(2h)+refresh(30d)，类型互不相同且 refresh 不能当 access 使用
func TestGenerateTokenPairAndTypeSeparation(t *testing.T) {
	access, refresh, err := GenerateTokenPair(testSecret, "test-issuer", 42, []int{1, 2})
	if err != nil {
		t.Fatalf("GenerateTokenPair err: %v", err)
	}
	if access == "" || refresh == "" || access == refresh {
		t.Fatalf("access 与 refresh 必须非空且不同")
	}

	ac, err := ParseAccessToken(testSecret, access)
	if err != nil {
		t.Fatalf("ParseAccessToken err: %v", err)
	}
	if ac.UserID != 42 || len(ac.RoleIds) != 2 || ac.TokenType != TokenTypeAccess {
		t.Fatalf("unexpected access claims: %+v", ac)
	}
	// access token 有效期约 2h
	accessTTL := time.Until(ac.ExpiresAt.Time)
	if accessTTL < 110*time.Minute || accessTTL > 125*time.Minute {
		t.Fatalf("access TTL 不符合 2h: %v", accessTTL)
	}

	rc, err := ParseRefreshToken(testSecret, refresh)
	if err != nil {
		t.Fatalf("ParseRefreshToken err: %v", err)
	}
	if rc.UserID != 42 || rc.TokenType != TokenTypeRefresh {
		t.Fatalf("unexpected refresh claims: %+v", rc)
	}
	// refresh token 有效期约 30 天
	refreshTTL := time.Until(rc.ExpiresAt.Time)
	if refreshTTL < (30*24*time.Hour-time.Minute) || refreshTTL > (30*24*time.Hour+time.Minute) {
		t.Fatalf("refresh TTL 不符合 30d: %v", refreshTTL)
	}

	// refresh 不能当 access 用
	if _, err := ParseAccessToken(testSecret, refresh); !errors.Is(err, ErrTokenTypeErr) {
		t.Fatalf("refresh token 用于 ParseAccessToken 应返回类型错误, got %v", err)
	}
	if _, err := ParseToken(testSecret, refresh); err == nil {
		t.Fatalf("refresh token 不应通过 ParseToken")
	}
	// access 不能当 refresh 用
	if _, err := ParseRefreshToken(testSecret, access); !errors.Is(err, ErrTokenTypeErr) {
		t.Fatalf("access token 用于 ParseRefreshToken 应返回类型错误, got %v", err)
	}
}

// # AC-08 过期 token 返回 ErrTokenExpired
func TestTokenExpired(t *testing.T) {
	expiredAccess, err := GenerateTokenWithType(testSecret, "test-issuer", -time.Minute, TokenTypeAccess, 1, []int{2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseAccessToken(testSecret, expiredAccess); !errors.Is(err, ErrTokenExpired) {
		t.Fatalf("过期 access token 应返回 ErrTokenExpired, got %v", err)
	}

	expiredRefresh, err := GenerateTokenWithType(testSecret, "test-issuer", -time.Minute, TokenTypeRefresh, 1, []int{2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseRefreshToken(testSecret, expiredRefresh); !errors.Is(err, ErrTokenExpired) {
		t.Fatalf("过期 refresh token 应返回 ErrTokenExpired, got %v", err)
	}
}

// # AC-08 密钥错误或伪造 token 校验失败
func TestInvalidTokenSignature(t *testing.T) {
	access, _, err := GenerateTokenPair(testSecret, "test-issuer", 1, []int{2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseAccessToken("wrong-secret", access); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("错误密钥应返回 ErrTokenInvalid, got %v", err)
	}
	if _, err := ParseRefreshToken(testSecret, "garbage.token.value"); err == nil {
		t.Fatalf("畸形 token 应解析失败")
	}
}
