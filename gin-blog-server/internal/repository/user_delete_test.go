package repository

import (
	"errors"
	"testing"

	"gin-blog/internal/app"
	"gin-blog/internal/model/entity"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
)

// # AC-12 软删除后 user_auth/user_info 的 deleted_at 置位、角色绑定清理、用户名邮箱释放可重注册，评论数据不受影响
func TestDeleteUserRepository_AC12(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:ac12_delete?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
		NamingStrategy: schema.NamingStrategy{
			SingularTable: true,
		},
	})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })

	require.NoError(t, app.MakeMigrate(db))

	userRepo := NewUserRepository(db, nil)
	authRepo := NewAuthRepository(db, nil)
	interRepo := NewInteractionRepository(db, nil)

	pwdHash := "hashed-password-value"
	ua, ui, _, err := authRepo.CreateNewUser("ac12user", "ac12@example.com", pwdHash)
	require.NoError(t, err)

	// 绑定一个额外角色
	extraRole := &entity.Role{Name: "ac12_role", Label: "AC12 测试角色"}
	require.NoError(t, db.Create(extraRole).Error)
	require.NoError(t, db.Create(&entity.UserAuthRole{UserAuthId: ua.ID, RoleId: extraRole.ID}).Error)

	// 该用户发表评论
	comment := &entity.Comment{
		UserId:   ua.ID,
		TopicId:  1,
		Content:  "这是一条 AC-12 测试评论",
		Type:     1,
		IsReview: true,
	}
	require.NoError(t, interRepo.AddComment(comment))

	// 删除前能查到
	got, err := authRepo.GetUserAuthInfoByName("ac12user")
	require.NoError(t, err)
	assert.Equal(t, ua.ID, got.ID)

	// 执行软删除
	require.NoError(t, userRepo.DeleteUser(ua.ID))

	// GetUserAuthInfoByName 查不到（返回 ErrRecordNotFound）
	gotAfter, err := authRepo.GetUserAuthInfoByName("ac12user")
	assert.True(t, errors.Is(err, ErrRecordNotFound), "expected ErrRecordNotFound, got %v", err)
	assert.Nil(t, gotAfter)

	// 邮箱同样查不到
	byEmail, err := authRepo.GetUserAuthByEmail("ac12@example.com")
	assert.True(t, errors.Is(err, ErrRecordNotFound), "expected ErrRecordNotFound for email, got %v", err)
	assert.Nil(t, byEmail)

	// user_auth 与 user_info 的 deleted_at 均已置位
	var rawAuth entity.UserAuth
	require.NoError(t, db.Unscoped().First(&rawAuth, ua.ID).Error)
	assert.NotNil(t, rawAuth.DeletedAt)
	assert.NotEmpty(t, rawAuth.Username) // 原行保留

	var rawInfo entity.UserInfo
	require.NoError(t, db.Unscoped().First(&rawInfo, ua.UserInfoId).Error)
	assert.NotNil(t, rawInfo.DeletedAt)

	// 角色绑定已清理
	var roleCount int64
	require.NoError(t, db.Model(&entity.UserAuthRole{}).Where("user_auth_id = ?", ua.ID).Count(&roleCount).Error)
	assert.Equal(t, int64(0), roleCount)

	// 评论数据未被删除或修改
	commentList, total, err := interRepo.GetCommentList(1, 10, 1, nil, "")
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, commentList, 1)
	assert.Equal(t, comment.ID, commentList[0].ID)
	assert.Equal(t, ua.ID, commentList[0].UserId)
	assert.Equal(t, "这是一条 AC-12 测试评论", commentList[0].Content)
	assert.NotNil(t, commentList[0].User) // 评论关联的用户资料仍可展示
	require.NotNil(t, commentList[0].User.UserInfo)
	assert.Equal(t, ui.Nickname, commentList[0].User.UserInfo.Nickname)

	// 用户列表不再出现被删用户
	_, listTotal, err := userRepo.GetList(1, 10, 0, "", "ac12user")
	require.NoError(t, err)
	assert.Equal(t, int64(0), listTotal)

	// 原用户名 / 邮箱可重新注册
	reUser, reInfo, _, err := authRepo.CreateNewUser("ac12user", "ac12@example.com", pwdHash)
	require.NoError(t, err)
	assert.NotEqual(t, ua.ID, reUser.ID)
	assert.NotEqual(t, ua.UserInfoId, reInfo.ID)
}
