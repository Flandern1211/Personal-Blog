package auth

import (
	"github.com/gin-gonic/gin"
)

func RegisterAuthRouter(r *gin.RouterGroup, ctrl *AuthController) {
	r.POST("/login", ctrl.Login)
	r.POST("/register", ctrl.Register)
	r.POST("/code", ctrl.SendCode)
	r.POST("/password/reset", ctrl.ResetPassword)
	r.GET("/logout", ctrl.Logout)
}

func RegisterAdminAuthRouter(r *gin.RouterGroup, ctrl *AuthController) {
	r.POST("/admin/login", ctrl.AdminLogin)
}
