package response

import "gin-blog/internal/model/entity"

type LoginVO struct {
	entity.UserInfo

	ArticleLikeSet []string `json:"article_like_set"`
	CommentLikeSet []string `json:"comment_like_set"`
	Token          string   `json:"token"`
	RefreshToken   string   `json:"refresh_token"`
	IsSuper        bool     `json:"is_super"`
}

// TokenVO 刷新令牌返回的双 token
type TokenVO struct {
	Token        string `json:"token"`
	RefreshToken string `json:"refresh_token"`
}
