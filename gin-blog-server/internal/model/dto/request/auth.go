package request

type RefreshTokenReq struct {
	RefreshToken string `json:"refresh_token" binding:"required" validate:"required"`
}

type LoginReq struct {
	Username string `json:"username" binding:"required" validate:"required"`
	Password string `json:"password" binding:"required" validate:"required"`
}

type RegisterReq struct {
	Username string `json:"username" binding:"required,min=2,max=20" validate:"required,min=2,max=20"`
	Email    string `json:"email" binding:"required" validate:"required,email"`
	Password string `json:"password" binding:"required,min=4,max=20" validate:"required,min=4,max=20"`
	Code     string `json:"code" binding:"required" validate:"required"`
}

type SendCodeReq struct {
	Email string `json:"email" binding:"required,email" validate:"required,email"`
}

type ResetPasswordReq struct {
	Email    string `json:"email" binding:"required,email" validate:"required,email"`
	Code     string `json:"code" binding:"required" validate:"required"`
	Password string `json:"password" binding:"required,min=4,max=20" validate:"required,min=4,max=20"`
}
