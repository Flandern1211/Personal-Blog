package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	g "gin-blog/internal/global"
	"gin-blog/internal/service"
	"gin-blog/internal/utils"
	pkgErrors "gin-blog/pkg/errors"
	"gin-blog/pkg/jwt"

	"github.com/gin-gonic/gin"
)

type fakeJWtAuthSvc struct {
	service.AuthService
	existing map[string]bool
}

func (f *fakeJWtAuthSvc) CheckTokenExists(_ context.Context, tokenStr string) bool {
	return f.existing[tokenStr]
}

// # AC-08 鉴权中间件只接受 access token，拒绝把 refresh token 当 access token 使用
func TestJWTAuthRejectsRefreshToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	if g.Conf == nil {
		g.Conf = &g.Config{}
	}
	oldConf := g.Conf.JWT
	g.Conf.JWT.Secret = "mw-secret"
	g.Conf.JWT.Issuer = "test"
	defer func() { g.Conf.JWT = oldConf }()

	access, refresh, err := jwt.GenerateTokenPair(g.Conf.JWT.Secret, "test", 11, []int{1})
	if err != nil {
		t.Fatal(err)
	}
	svc := &fakeJWtAuthSvc{existing: map[string]bool{
		utils.MD5(access):  true,
		utils.MD5(refresh): true,
	}}

	r := gin.New()
	r.Use(JWTAuth(svc))
	r.GET("/protected", func(c *gin.Context) {
		c.JSON(200, gin.H{"uid": c.GetInt(g.CTX_USER_AUTH)})
	})

	// refresh token 被拒绝
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+refresh)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var resp struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Code == 0 {
		t.Fatalf("refresh token 不应通过 JWTAuth")
	}
	if resp.Code != pkgErrors.CodeInvalidToken {
		t.Fatalf("refresh token 应返回 CodeInvalidToken(%d), got %d", pkgErrors.CodeInvalidToken, resp.Code)
	}

	// access token 放行
	req2 := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req2.Header.Set("Authorization", "Bearer "+access)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	// 响应由 handler 直接 c.JSON 输出
	if w2.Body.String() != `{"uid":11}` {
		t.Fatalf("access token 应放行并注入 userID, got %s", w2.Body.String())
	}
}
