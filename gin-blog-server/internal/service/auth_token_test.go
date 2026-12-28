package service

import (
	"context"
	"testing"
	"time"

	g "gin-blog/internal/global"
	"gin-blog/internal/model/entity"
	"gin-blog/internal/repository"
	"gin-blog/internal/utils"
	pkgErrors "gin-blog/pkg/errors"
	"gin-blog/pkg/jwt"
)

type fakeTokenRepo struct {
	repository.AuthRepository
	accessTokens  map[string]int
	refreshTokens map[string]int
	userAuth      *entity.UserAuth
	roleIds       []int
}

func (f *fakeTokenRepo) SetToken(_ context.Context, tokenStr string, userId int, _ time.Duration) error {
	if f.accessTokens == nil {
		f.accessTokens = map[string]int{}
	}
	f.accessTokens[tokenStr] = userId
	return nil
}

func (f *fakeTokenRepo) TokenExists(_ context.Context, tokenStr string) bool {
	_, ok := f.accessTokens[tokenStr]
	return ok
}

func (f *fakeTokenRepo) DelToken(_ context.Context, tokenStr string) error {
	delete(f.accessTokens, tokenStr)
	return nil
}

func (f *fakeTokenRepo) SetRefreshToken(_ context.Context, tokenStr string, userId int, _ time.Duration) error {
	if f.refreshTokens == nil {
		f.refreshTokens = map[string]int{}
	}
	f.refreshTokens[tokenStr] = userId
	return nil
}

func (f *fakeTokenRepo) RefreshTokenExists(_ context.Context, tokenStr string) bool {
	_, ok := f.refreshTokens[tokenStr]
	return ok
}

func (f *fakeTokenRepo) DelRefreshToken(_ context.Context, tokenStr string) error {
	delete(f.refreshTokens, tokenStr)
	return nil
}

func (f *fakeTokenRepo) UpdateUserLoginInfo(_ int, _, _ string) error {
	return nil
}

func (f *fakeTokenRepo) DelOfflineMark(_ context.Context, _ int) error {
	return nil
}

func (f *fakeTokenRepo) GetUserAuthInfoById(_ int) (*entity.UserAuth, error) {
	return f.userAuth, nil
}

func (f *fakeTokenRepo) GetRoleIdsByUserId(_ int) ([]int, error) {
	return f.roleIds, nil
}

type fakeOnlineUserRepo struct {
	repository.UserRepository
	removed []int
}

func (f *fakeOnlineUserRepo) GetArticleLikeSet(_ context.Context, _ int) ([]string, error) {
	return []string{}, nil
}

func (f *fakeOnlineUserRepo) GetCommentLikeSet(_ context.Context, _ int) ([]string, error) {
	return []string{}, nil
}

func (f *fakeOnlineUserRepo) DelOnlineUser(_ context.Context, id int) error {
	f.removed = append(f.removed, id)
	return nil
}

func tokenBizCode(err error) int {
	if be, ok := err.(*pkgErrors.BizError); ok {
		return be.Code
	}
	return -1
}

// # AC-08 Refresh 换发新双 token 并轮换旧 refresh token；旧 refresh token 不能再次使用
func TestAuthServiceRefreshRotation(t *testing.T) {
	if g.Conf == nil {
		g.Conf = &g.Config{}
	}
	oldSecret := g.Conf.JWT.Secret
	g.Conf.JWT.Secret = "svc-test-secret"
	defer func() { g.Conf.JWT.Secret = oldSecret }()

	repo := &fakeTokenRepo{
		userAuth: &entity.UserAuth{
			Model:      entity.Model{ID: 7},
			UserInfoId: 70,
		},
		roleIds: []int{1},
	}
	svc := NewAuthService(repo, &fakeOnlineUserRepo{}).(*authService)

	// 直接复用登录内部方法验证登录下发双 token
	vo, err := svc.buildLoginVO(context.Background(), repo.userAuth, &entity.UserInfo{}, repo.roleIds, "127.0.0.1", "")
	if err != nil {
		t.Fatalf("buildLoginVO err: %v", err)
	}
	if vo.Token == "" || vo.RefreshToken == "" {
		t.Fatalf("登录应返回 access token 与 refresh token")
	}

	// 用 refresh token 刷新
	res, err := svc.Refresh(context.Background(), vo.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh err: %v", err)
	}
	if res.Token == "" || res.RefreshToken == "" || res.RefreshToken == vo.RefreshToken {
		t.Fatalf("Refresh 应返回新双 token")
	}

	// 新 access token 可用于鉴权，且不能当 refresh token 用
	if _, err := jwt.ParseAccessToken(g.Conf.JWT.Secret, res.Token); err != nil {
		t.Fatalf("新 access token 校验失败: %v", err)
	}
	if _, err := svc.Refresh(context.Background(), res.Token); tokenBizCode(err) != pkgErrors.CodeInvalidToken {
		t.Fatalf("用 access token 刷新应失败(CodeInvalidToken), got %v", err)
	}

	// 旧 refresh token 已被轮换失效，第二次刷新失败
	if _, err := svc.Refresh(context.Background(), vo.RefreshToken); tokenBizCode(err) != pkgErrors.CodeInvalidToken {
		t.Fatalf("已轮换的旧 refresh token 刷新应失败, got %v", err)
	}

	// 新 refresh token 仍可用（未被误删）
	if _, err := svc.Refresh(context.Background(), res.RefreshToken); err != nil {
		t.Fatalf("新 refresh token 应可用, got %v", err)
	}
}

// # AC-08 过期 refresh token 刷新失败
func TestAuthServiceRefreshExpired(t *testing.T) {
	if g.Conf == nil {
		g.Conf = &g.Config{}
	}
	oldSecret := g.Conf.JWT.Secret
	g.Conf.JWT.Secret = "svc-test-secret"
	defer func() { g.Conf.JWT.Secret = oldSecret }()

	expired, err := jwt.GenerateTokenWithType(g.Conf.JWT.Secret, "issuer", -time.Hour, jwt.TokenTypeRefresh, 7, []int{1})
	if err != nil {
		t.Fatal(err)
	}
	repo := &fakeTokenRepo{}
	svc := NewAuthService(repo, &fakeOnlineUserRepo{}).(*authService)

	if _, err := svc.Refresh(context.Background(), expired); tokenBizCode(err) != pkgErrors.CodeTokenExpired {
		t.Fatalf("过期 refresh token 应返回 CodeTokenExpired, got %v", err)
	}
}

// # AC-08 退出登录使 access 与 refresh token 同时失效
func TestAuthServiceLogoutInvalidatesBothTokens(t *testing.T) {
	if g.Conf == nil {
		g.Conf = &g.Config{}
	}
	oldSecret := g.Conf.JWT.Secret
	g.Conf.JWT.Secret = "svc-test-secret"
	defer func() { g.Conf.JWT.Secret = oldSecret }()

	repo := &fakeTokenRepo{
		accessTokens:  map[string]int{},
		refreshTokens: map[string]int{},
		userAuth:      &entity.UserAuth{Model: entity.Model{ID: 7}},
		roleIds:       []int{1},
	}
	svc := NewAuthService(repo, &fakeOnlineUserRepo{}).(*authService)

	vo, err := svc.buildLoginVO(context.Background(), repo.userAuth, &entity.UserInfo{}, repo.roleIds, "127.0.0.1", "")
	if err != nil {
		t.Fatal(err)
	}

	if err := svc.Logout(context.Background(), 7, vo.Token, vo.RefreshToken); err != nil {
		t.Fatalf("Logout err: %v", err)
	}

	if repo.TokenExists(context.Background(), utils.MD5(vo.Token)) {
		t.Fatalf("退出后 access token 白名单应已删除")
	}
	if _, err := svc.Refresh(context.Background(), vo.RefreshToken); tokenBizCode(err) != pkgErrors.CodeInvalidToken {
		t.Fatalf("退出后 refresh token 应失效, got %v", err)
	}
}
