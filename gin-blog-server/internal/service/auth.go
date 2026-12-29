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

)

type AuthService interface {
	Login(ctx context.Context, req request.LoginReq, ipAddress, ipSource string) (*response.LoginVO, error)
	AdminLogin(ctx context.Context, req request.LoginReq, ipAddress, ipSource string) (*response.LoginVO, error)
	Register(ctx context.Context, req request.RegisterReq) error
	Logout(ctx context.Context, authId int, tokenStr, refreshTokenStr string) error
	Refresh(ctx context.Context, refreshTokenStr string) (*response.TokenVO, error)
	SendCode(ctx context.Context, email string) error
	ResetPassword(ctx context.Context, req request.ResetPasswordReq) error
	GetUserAuthById(ctx context.Context, id int) (*entity.UserAuth, error)
	CheckTokenExists(ctx context.Context, tokenStr string) bool
	GetResource(url, method string) (*entity.Resource, error)
	CheckRoleAuth(roleId int, url, method string) (bool, error)
	CheckUserHasResource(userId int, url, method string) (bool, error)
}

type authService struct {
	authRepo  repository.AuthRepository
	userRepo  repository.UserRepository
	sendEmail func(email string, data *utils.EmailData) error
}

func NewAuthService(authRepo repository.AuthRepository, userRepo repository.UserRepository) AuthService {
	return &authService{authRepo: authRepo, userRepo: userRepo, sendEmail: utils.SendCodeEmail}
}

func (s *authService) doLogin(ctx context.Context, req request.LoginReq, ipAddress, ipSource string) (*entity.UserAuth, *entity.UserInfo, []int, string, string, error) {
	userAuth, err := s.authRepo.GetUserAuthInfoByName(req.Username)
	if err != nil {
		if errors.Is(err, repository.ErrRecordNotFound) {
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
		if errors.Is(err, repository.ErrRecordNotFound) {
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

const (
	emailCodeTTL         = 5 * time.Minute
	emailCodeSendLimiter = 60 * time.Second
)

func (s *authService) SendCode(ctx context.Context, email string) error {
	email = utils.Format(email)

	// AC-07 ③：同邮箱 60s 内只发 1 封；限频判断在邮箱查询之前，不泄露邮箱是否注册
	ok, err := s.authRepo.SetEmailCodeLimit(ctx, email, emailCodeSendLimiter)
	if err != nil {
		return pkgErrors.NewDefault(pkgErrors.CodeRedisOpError)
	}
	if !ok {
		return pkgErrors.NewDefault(pkgErrors.CodeSendCodeTooOften)
	}

	code := utils.RandomCode(6)
	if err := s.authRepo.SetEmailCode(ctx, email, code, emailCodeTTL); err != nil {
		return pkgErrors.NewDefault(pkgErrors.CodeRedisOpError)
	}

	sendEmail := s.sendEmail
	if sendEmail == nil {
		sendEmail = utils.SendCodeEmail
	}
	if err := sendEmail(email, &utils.EmailData{
		UserName: email,
		Subject:  "邮箱验证码",
		Code:     code,
	}); err != nil {
		return pkgErrors.NewDefault(pkgErrors.CodeSendEmailErr)
	}

	return nil
}

// ResetPassword 通过邮箱验证码重置密码。
// 邮箱不存在与验证码错误/过期统一返回 CodeCodeWrong，不泄露邮箱是否已注册。
func (s *authService) ResetPassword(ctx context.Context, req request.ResetPasswordReq) error {
	email := utils.Format(req.Email)

	userAuth, userErr := s.authRepo.GetUserAuthByEmail(email)
	if userErr != nil && !errors.Is(userErr, repository.ErrRecordNotFound) {
		return pkgErrors.NewDefault(pkgErrors.CodeDbOpError)
	}

	storedCode, codeErr := s.authRepo.GetEmailCode(ctx, email)
	if errors.Is(userErr, repository.ErrRecordNotFound) || userAuth == nil || codeErr != nil || storedCode == "" || storedCode != req.Code {
		return pkgErrors.NewDefault(pkgErrors.CodeCodeWrong)
	}

	// 一次性：校验通过后立即作废验证码
	if err := s.authRepo.DelEmailCode(ctx, email); err != nil {
		return pkgErrors.NewDefault(pkgErrors.CodeRedisOpError)
	}

	hashedPassword, err := utils.BcryptHash(req.Password)
	if err != nil {
		return pkgErrors.NewDefault(pkgErrors.CodeInternalError)
	}
	if err := s.userRepo.UpdateUserPassword(userAuth.ID, hashedPassword); err != nil {
		return pkgErrors.NewDefault(pkgErrors.CodeDbOpError)
	}

	return nil
}

func (s *authService) Register(ctx context.Context, req request.RegisterReq) error {
	req.Email = utils.Format(req.Email)

	// 用户名查重：用户名（登录名）与邮箱都必须未被占用
	_, err := s.authRepo.GetUserAuthInfoByName(req.Username)
	if err != nil {
		if !errors.Is(err, repository.ErrRecordNotFound) {
			return pkgErrors.NewDefault(pkgErrors.CodeDbOpError)
		}
	} else {
		return pkgErrors.NewDefault(pkgErrors.CodeUserAlreadyExists)
	}

	_, err = s.authRepo.GetUserAuthByEmail(req.Email)
	if err != nil {
		if !errors.Is(err, repository.ErrRecordNotFound) {
			return pkgErrors.NewDefault(pkgErrors.CodeDbOpError)
		}
	} else {
		// 仅当查询成功（err == nil）才算已注册；GORM 未命中时返回非 nil 空结构体 + ErrRecordNotFound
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

	// 密码入库前必须 bcrypt 加密（明文入库会导致登录 BcryptCheck 失败）
	hashedPassword, err := utils.BcryptHash(req.Password)
	if err != nil {
		return pkgErrors.NewDefault(pkgErrors.CodeInternalError)
	}
	// 用户名作为登录名与默认昵称，邮箱存入 user_info
	_, _, _, err = s.authRepo.CreateNewUser(req.Username, req.Email, hashedPassword)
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
