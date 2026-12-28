package service

import (
	"context"
	"errors"
	g "gin-blog/internal/global"
	"gin-blog/internal/model/dto/request"
	"gin-blog/internal/model/dto/response"
	"gin-blog/internal/model/entity"
	"gin-blog/internal/repository"
	"gin-blog/internal/utils"
	pkgErrors "gin-blog/pkg/errors"
	"gin-blog/pkg/jwt"
	"time"

	"gorm.io/gorm"
)

type AuthService interface {
	Login(ctx context.Context, req request.LoginReq, ipAddress, ipSource string) (*response.LoginVO, error)
	AdminLogin(ctx context.Context, req request.LoginReq, ipAddress, ipSource string) (*response.LoginVO, error)
	Register(ctx context.Context, req request.RegisterReq) error
	Logout(ctx context.Context, authId int, tokenStr, refreshTokenStr string) error
	Refresh(ctx context.Context, refreshTokenStr string) (*response.TokenVO, error)
	SendCode(ctx context.Context, email string) error
	GetUserAuthById(ctx context.Context, id int) (*entity.UserAuth, error)
	CheckTokenExists(ctx context.Context, tokenStr string) bool
	GetResource(url, method string) (*entity.Resource, error)
	CheckRoleAuth(roleId int, url, method string) (bool, error)
	CheckUserHasResource(userId int, url, method string) (bool, error)
}

type authService struct {
	authRepo repository.AuthRepository
	userRepo repository.UserRepository
}

func NewAuthService(authRepo repository.AuthRepository, userRepo repository.UserRepository) AuthService {
	return &authService{authRepo: authRepo, userRepo: userRepo}
}

func (s *authService) doLogin(ctx context.Context, req request.LoginReq, ipAddress, ipSource string) (*entity.UserAuth, *entity.UserInfo, []int, string, string, error) {
	userAuth, err := s.authRepo.GetUserAuthInfoByName(req.Username)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, nil, "", "", pkgErrors.NewDefault(pkgErrors.CodeUserNotFound)
		}
		return nil, nil, nil, "", "", pkgErrors.NewDefault(pkgErrors.CodeDbOpError)
	}

	if userAuth.IsDisable {
		return nil, nil, nil, "", "", pkgErrors.NewDefault(pkgErrors.CodeUserDisabled)
	}

	if !utils.BcryptCheck(req.Password, userAuth.Password) {
		return nil, nil, nil, "", "", pkgErrors.NewDefault(pkgErrors.CodeInvalidCredentials)
	}

	userInfo, err := s.authRepo.GetUserInfoById(userAuth.UserInfoId)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, nil, "", "", pkgErrors.NewDefault(pkgErrors.CodeUserNotFound)
		}
		return nil, nil, nil, "", "", pkgErrors.NewDefault(pkgErrors.CodeDbOpError)
	}

	roleIds, err := s.authRepo.GetRoleIdsByUserId(userAuth.ID)
	if err != nil {
		return nil, nil, nil, "", "", pkgErrors.NewDefault(pkgErrors.CodeDbOpError)
	}

	return userAuth, userInfo, roleIds, ipAddress, ipSource, nil
}

func (s *authService) buildLoginVO(ctx context.Context, userAuth *entity.UserAuth, userInfo *entity.UserInfo, roleIds []int, ipAddress, ipSource string) (*response.LoginVO, error) {
	articleLikeSet, _ := s.userRepo.GetArticleLikeSet(ctx, userAuth.ID)
	commentLikeSet, _ := s.userRepo.GetCommentLikeSet(ctx, userAuth.ID)

	conf := g.Conf.JWT
	token, refreshToken, err := jwt.GenerateTokenPair(conf.Secret, conf.Issuer, userAuth.ID, roleIds)
	if err != nil {
		return nil, pkgErrors.NewDefault(pkgErrors.CodeTokenCreateErr)
	}

	tokenKey := utils.MD5(token)
	if err := s.authRepo.SetToken(ctx, tokenKey, userAuth.ID, jwt.AccessTokenTTL); err != nil {
		return nil, pkgErrors.NewDefault(pkgErrors.CodeRedisOpError)
	}
	if err := s.authRepo.SetRefreshToken(ctx, utils.MD5(refreshToken), userAuth.ID, jwt.RefreshTokenTTL); err != nil {
		return nil, pkgErrors.NewDefault(pkgErrors.CodeRedisOpError)
	}

	err = s.authRepo.UpdateUserLoginInfo(userAuth.ID, ipAddress, ipSource)
	if err != nil {
		return nil, pkgErrors.NewDefault(pkgErrors.CodeDbOpError)
	}

	s.authRepo.DelOfflineMark(ctx, userAuth.ID)

	return &response.LoginVO{
		UserInfo:       *userInfo,
		ArticleLikeSet: articleLikeSet,
		CommentLikeSet: commentLikeSet,
		Token:          token,
		RefreshToken:   refreshToken,
		IsSuper:        userAuth.IsSuper,
	}, nil
}

func (s *authService) Login(ctx context.Context, req request.LoginReq, ipAddress, ipSource string) (*response.LoginVO, error) {
	userAuth, userInfo, roleIds, ipAddress, ipSource, err := s.doLogin(ctx, req, ipAddress, ipSource)
	if err != nil {
		return nil, err
	}
	return s.buildLoginVO(ctx, userAuth, userInfo, roleIds, ipAddress, ipSource)
}

func (s *authService) AdminLogin(ctx context.Context, req request.LoginReq, ipAddress, ipSource string) (*response.LoginVO, error) {
	userAuth, userInfo, roleIds, ipAddress, ipSource, err := s.doLogin(ctx, req, ipAddress, ipSource)
	if err != nil {
		return nil, err
	}

	if !userAuth.IsSuper {
		hasResource, err := s.authRepo.CheckUserHasResource(userAuth.ID, g.RESOURCE_BACKEND_LOGIN, g.METHOD_BACKEND_LOGIN)
		if err != nil {
			return nil, pkgErrors.NewDefault(pkgErrors.CodeDbOpError)
		}
		if !hasResource {
			return nil, pkgErrors.NewDefault(pkgErrors.CodeNoAdminAccess)
		}
	}

	return s.buildLoginVO(ctx, userAuth, userInfo, roleIds, ipAddress, ipSource)
}

func (s *authService) Logout(ctx context.Context, authId int, tokenStr, refreshTokenStr string) error {
	if authId > 0 {
		s.userRepo.DelOnlineUser(ctx, authId)
	}
	if tokenStr != "" {
		s.authRepo.DelToken(ctx, utils.MD5(tokenStr))
	}
	if refreshTokenStr != "" {
		s.authRepo.DelRefreshToken(ctx, utils.MD5(refreshTokenStr))
	}
	return nil
}

// Refresh 使用有效的 refresh token 换新双 token（旧 refresh token 轮换失效）
func (s *authService) Refresh(ctx context.Context, refreshTokenStr string) (*response.TokenVO, error) {
	conf := g.Conf.JWT
	claims, err := jwt.ParseRefreshToken(conf.Secret, refreshTokenStr)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, pkgErrors.NewDefault(pkgErrors.CodeTokenExpired)
		}
		return nil, pkgErrors.NewDefault(pkgErrors.CodeInvalidToken)
	}

	oldKey := utils.MD5(refreshTokenStr)
	if !s.authRepo.RefreshTokenExists(ctx, oldKey) {
		return nil, pkgErrors.NewDefault(pkgErrors.CodeInvalidToken)
	}

	userAuth, err := s.authRepo.GetUserAuthInfoById(claims.UserID)
	if err != nil || userAuth == nil {
		return nil, pkgErrors.NewDefault(pkgErrors.CodeUserNotFound)
	}
	if userAuth.IsDisable {
		return nil, pkgErrors.NewDefault(pkgErrors.CodeUserDisabled)
	}

	roleIds, err := s.authRepo.GetRoleIdsByUserId(userAuth.ID)
	if err != nil {
		return nil, pkgErrors.NewDefault(pkgErrors.CodeDbOpError)
	}

	accessToken, newRefreshToken, err := jwt.GenerateTokenPair(conf.Secret, conf.Issuer, userAuth.ID, roleIds)
	if err != nil {
		return nil, pkgErrors.NewDefault(pkgErrors.CodeTokenCreateErr)
	}
	if err := s.authRepo.SetToken(ctx, utils.MD5(accessToken), userAuth.ID, jwt.AccessTokenTTL); err != nil {
		return nil, pkgErrors.NewDefault(pkgErrors.CodeRedisOpError)
	}
	if err := s.authRepo.SetRefreshToken(ctx, utils.MD5(newRefreshToken), userAuth.ID, jwt.RefreshTokenTTL); err != nil {
		return nil, pkgErrors.NewDefault(pkgErrors.CodeRedisOpError)
	}

	// 新 refresh token 写入成功后再删除旧的，避免中途失败导致两端同时失效
	s.authRepo.DelRefreshToken(ctx, oldKey)

	return &response.TokenVO{
		Token:        accessToken,
		RefreshToken: newRefreshToken,
	}, nil
}

func (s *authService) GetUserAuthById(ctx context.Context, id int) (*entity.UserAuth, error) {
	return s.authRepo.GetUserAuthInfoById(id)
}

func (s *authService) SendCode(ctx context.Context, email string) error {
	code := utils.RandomCode(6)
	if err := s.authRepo.SetEmailCode(ctx, email, code, 15*time.Minute); err != nil {
		return pkgErrors.NewDefault(pkgErrors.CodeRedisOpError)
	}

	err := utils.SendCodeEmail(email, &utils.EmailData{
		UserName: email,
		Subject:  "注册验证码",
		Code:     code,
	})
	if err != nil {
		return pkgErrors.NewDefault(pkgErrors.CodeSendEmailErr)
	}

	return nil
}

func (s *authService) Register(ctx context.Context, req request.RegisterReq) error {
	req.Email = utils.Format(req.Email)

	auth, err := s.authRepo.GetUserAuthInfoByName(req.Email)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return pkgErrors.NewDefault(pkgErrors.CodeDbOpError)
	}
	if auth != nil {
		return pkgErrors.NewDefault(pkgErrors.CodeEmailExist)
	}

	storedCode, err := s.authRepo.GetEmailCode(ctx, req.Email)
	if err != nil || storedCode == "" {
		return pkgErrors.NewDefault(pkgErrors.CodeCodeWrong)
	}
	if storedCode != req.Code {
		return pkgErrors.NewDefault(pkgErrors.CodeCodeWrong)
	}
	s.authRepo.DelEmailCode(ctx, req.Email)

	_, _, _, err = s.authRepo.CreateNewUser(req.Email, req.Email, req.Password)
	if err != nil {
		return pkgErrors.NewDefault(pkgErrors.CodeDbOpError)
	}

	return nil
}

func (s *authService) CheckTokenExists(ctx context.Context, tokenStr string) bool {
	return s.authRepo.TokenExists(ctx, tokenStr)
}

func (s *authService) GetResource(url, method string) (*entity.Resource, error) {
	return s.authRepo.GetResource(url, method)
}

func (s *authService) CheckRoleAuth(roleId int, url, method string) (bool, error) {
	return s.authRepo.CheckRoleAuth(roleId, url, method)
}

func (s *authService) CheckUserHasResource(userId int, url, method string) (bool, error) {
	return s.authRepo.CheckUserHasResource(userId, url, method)
}
