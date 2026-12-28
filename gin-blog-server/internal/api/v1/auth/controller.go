package auth

import (
	global "gin-blog/internal/global"
	"gin-blog/internal/model/dto/request"
	"gin-blog/internal/service"
	"gin-blog/internal/utils"
	"gin-blog/pkg/errors"
	"gin-blog/pkg/response"
	"strings"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

type AuthController struct {
	svc service.AuthService
}

func NewAuthController(svc service.AuthService) *AuthController {
	return &AuthController{svc: svc}
}

func (ctrl *AuthController) Login(c *gin.Context) {
	var req request.LoginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, errors.CodeRequestError, errors.GetMessage(errors.CodeRequestError))
		return
	}

	ipAddress := utils.IP.GetIpAddress(c)
	ipSource := utils.IP.GetIpSourceSimpleIdle(ipAddress)
	vo, err := ctrl.svc.Login(c.Request.Context(), req, ipAddress, ipSource)
	if err != nil {
		response.BizError(c, err)
		return
	}

	session := sessions.Default(c)
	session.Set(global.CTX_USER_AUTH, vo.ID)
	session.Set(global.CTX_IS_SUPER, vo.IsSuper)
	session.Save()

	response.Success(c, vo)
}

func (ctrl *AuthController) AdminLogin(c *gin.Context) {
	var req request.LoginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, errors.CodeRequestError, errors.GetMessage(errors.CodeRequestError))
		return
	}

	ipAddress := utils.IP.GetIpAddress(c)
	ipSource := utils.IP.GetIpSourceSimpleIdle(ipAddress)
	vo, err := ctrl.svc.AdminLogin(c.Request.Context(), req, ipAddress, ipSource)
	if err != nil {
		response.BizError(c, err)
		return
	}

	session := sessions.Default(c)
	session.Set(global.CTX_USER_AUTH, vo.ID)
	session.Set(global.CTX_IS_SUPER, vo.IsSuper)
	session.Save()

	response.Success(c, vo)
}

func (ctrl *AuthController) Logout(c *gin.Context) {
	session := sessions.Default(c)
	authId := 0
	if val := session.Get(global.CTX_USER_AUTH); val != nil {
		if id, ok := val.(int); ok {
			authId = id
		}
	}
	session.Delete(global.CTX_USER_AUTH)
	session.Save()

	tokenStr := ""
	auth := c.Request.Header.Get("Authorization")
	if strings.HasPrefix(auth, "Bearer ") {
		tokenStr = strings.TrimSpace(auth[7:])
	}

	refreshToken := c.Query("refresh_token")
	if refreshToken == "" {
		refreshToken = c.GetHeader("X-Refresh-Token")
	}
	if refreshToken == "" && c.Request.Body != nil {
		var body struct {
			RefreshToken string `json:"refresh_token"`
		}
		_ = c.ShouldBindJSON(&body)
		refreshToken = body.RefreshToken
	}

	// 无论 session 是否存在都清理 Redis 中的 access / refresh token
	_ = ctrl.svc.Logout(c.Request.Context(), authId, tokenStr, refreshToken)

	response.Success(c, nil)
}

// Refresh 使用 refresh token 换取新的双 token
func (ctrl *AuthController) Refresh(c *gin.Context) {
	refreshToken := c.Query("refresh_token")
	if refreshToken == "" {
		var req request.RefreshTokenReq
		if err := c.ShouldBindJSON(&req); err == nil {
			refreshToken = req.RefreshToken
		}
	}
	if refreshToken == "" {
		auth := c.Request.Header.Get("Authorization")
		if strings.HasPrefix(auth, "Bearer ") {
			refreshToken = strings.TrimSpace(auth[7:])
		}
	}
	if refreshToken == "" {
		response.Error(c, errors.CodeInvalidToken, errors.GetMessage(errors.CodeInvalidToken))
		return
	}

	vo, err := ctrl.svc.Refresh(c.Request.Context(), refreshToken)
	if err != nil {
		response.BizError(c, err)
		return
	}

	response.Success(c, vo)
}

func (ctrl *AuthController) Register(c *gin.Context) {
	var req request.RegisterReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, errors.CodeRequestError, errors.GetMessage(errors.CodeRequestError))
		return
	}

	if err := ctrl.svc.Register(c.Request.Context(), req); err != nil {
		response.BizError(c, err)
		return
	}

	response.Success(c, nil)
}

func (ctrl *AuthController) SendCode(c *gin.Context) {
	var req request.SendCodeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, errors.CodeRequestError, errors.GetMessage(errors.CodeRequestError))
		return
	}

	if err := ctrl.svc.SendCode(c.Request.Context(), req.Email); err != nil {
		response.BizError(c, err)
		return
	}

	response.Success(c, nil)
}

// ResetPassword 忘记密码：邮箱验证码重置密码
func (ctrl *AuthController) ResetPassword(c *gin.Context) {
	var req request.ResetPasswordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, errors.CodeRequestError, errors.GetMessage(errors.CodeRequestError))
		return
	}

	if err := ctrl.svc.ResetPassword(c.Request.Context(), req); err != nil {
		response.BizError(c, err)
		return
	}

	response.Success(c, nil)
}
