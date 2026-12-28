package repository

import (
	"gin-blog/internal/model/entity"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAuthRepository(t *testing.T) {
	db, _ := initTestDB()
	repo := NewAuthRepository(db, nil)

	// Test CreateNewUser
	userAuth, userInfo, _, err := repo.CreateNewUser("admin", "admin@example.com", "123456")
	assert.Nil(t, err)
	assert.Equal(t, "admin", userAuth.Username)
	assert.Equal(t, "admin@example.com", userInfo.Email)

	// Test GetUserAuthInfoById
	val, err := repo.GetUserAuthInfoById(userAuth.ID)
	assert.Nil(t, err)
	assert.Equal(t, userAuth.Username, val.Username)
	assert.Equal(t, userAuth.UserInfoId, val.UserInfoId)
	assert.Equal(t, userInfo.Nickname, val.UserInfo.Nickname)
}

// AC-07：按邮箱查询账号（同时匹配 user_info.email 与 user_auth.username）
func TestAuthRepository_GetUserAuthByEmail(t *testing.T) {
	db, err := initTestDB()
	assert.Nil(t, err)
	repo := NewAuthRepository(db, nil)

	userAuth, _, _, err := repo.CreateNewUser("custom_username", "bound@example.com", "123456")
	assert.Nil(t, err)

	byEmail, err := repo.GetUserAuthByEmail("bound@example.com")
	assert.Nil(t, err)
	assert.Equal(t, userAuth.ID, byEmail.ID)

	byUsername, err := repo.GetUserAuthByEmail("custom_username")
	assert.Nil(t, err)
	assert.Equal(t, userAuth.ID, byUsername.ID)

	_, err = repo.GetUserAuthByEmail("missing@example.com")
	assert.NotNil(t, err)
}

func TestAuthRepository_GetMenuListByUserId(t *testing.T) {
	db, _ := initTestDB()
	repo := NewPermissionRepository(db)

	user := entity.UserAuth{
		Username: "user",
		Password: "password",
		UserInfo: &entity.UserInfo{
			Nickname: "nickname",
		},
		Roles: []*entity.Role{
			{
				Name:  "role_1",
				Label: "label_1",
				Menus: []entity.Menu{
					{Name: "menu1", Path: "/menu1"},
					{Name: "menu2", Path: "/menu2"},
				},
			},
			{
				Name:  "role_2",
				Label: "label_2",
				Menus: []entity.Menu{
					{Name: "menu3", Path: "/menu3"},
					{Name: "menu4", Path: "/menu4"},
				},
			},
		},
	}

	db.Create(&user)

	menus, err := repo.GetMenuListByUserId(user.ID)
	assert.Nil(t, err)
	assert.Len(t, menus, 4)
}
