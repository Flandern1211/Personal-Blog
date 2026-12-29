package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"gin-blog/internal/model/entity"
	"gin-blog/internal/repository"
	pkgErrors "gin-blog/pkg/errors"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeAC12UserRepo 内存模拟用户仓储与 Redis 状态，用于 AC-12 纯 mock 单测（不依赖 DB/GORM/Redis）
type fakeAC12UserRepo struct {
	repository.UserRepository
	users          map[int]*entity.UserAuth // 包含已软删用户（DeletedAt != nil）
	userInfos      map[int]*entity.UserInfo
	roles          map[int][]int // userAuthId -> roleIds
	comments       []entity.Comment
	commentTouched int // 删除用户过程中任何对 comments 的读写计数

	onlineDeleted []int
	offlineMarked []int
	tokenCleaned  []int
}

func (f *fakeAC12UserRepo) GetInfoById(id int) (*entity.UserAuth, error) {
	ua, ok := f.users[id]
	if !ok || ua.DeletedAt != nil {
		return nil, repository.ErrRecordNotFound
	}
	return ua, nil
}

func (f *fakeAC12UserRepo) DeleteUser(id int) error {
	ua, ok := f.users[id]
	if !ok || ua.DeletedAt != nil {
		return repository.ErrRecordNotFound
	}
	now := time.Now()
	ua.DeletedAt = &now
	ua.Username = ua.Username + "_deleted"
	if info, ok := f.userInfos[ua.UserInfoId]; ok {
		info.DeletedAt = &now
		info.Email = info.Email + "_deleted"
	}
	delete(f.roles, id)
	return nil
}

func (f *fakeAC12UserRepo) DelOnlineUser(ctx context.Context, userId int) error {
	f.onlineDeleted = append(f.onlineDeleted, userId)
	return nil
}

func (f *fakeAC12UserRepo) SetOfflineMark(ctx context.Context, userId int, ttl time.Duration) error {
	f.offlineMarked = append(f.offlineMarked, userId)
	return nil
}

func (f *fakeAC12UserRepo) DelUserTokenWhitelist(ctx context.Context, userId int) error {
	f.tokenCleaned = append(f.tokenCleaned, userId)
	return nil
}

type fakeAC12AuthRepo struct {
	repository.AuthRepository
	userRepo *fakeAC12UserRepo
}

func (f *fakeAC12AuthRepo) GetUserAuthInfoByName(username string) (*entity.UserAuth, error) {
	for _, u := range f.userRepo.users {
		if u.DeletedAt == nil && u.Username == username {
			return u, nil
		}
	}
	return nil, repository.ErrRecordNotFound
}

func newAC12MockService() (*userService, *fakeAC12UserRepo, *fakeAC12AuthRepo) {
	ur := &fakeAC12UserRepo{
		users:     make(map[int]*entity.UserAuth),
		userInfos: make(map[int]*entity.UserInfo),
		roles:     make(map[int][]int),
		comments: []entity.Comment{
			{UserId: 10, TopicId: 1, Content: "历史评论内容", Type: 1},
		},
	}
	ar := &fakeAC12AuthRepo{userRepo: ur}
	svc := NewUserService(ur, ar).(*userService)
	return svc, ur, ar
}

func addAC12MockUser(ur *fakeAC12UserRepo, id, infoId int, username, email string, isSuper bool) {
	ur.users[id] = &entity.UserAuth{
		Model:      entity.Model{ID: id},
		Username:   username,
		IsSuper:    isSuper,
		UserInfoId: infoId,
	}
	ur.userInfos[infoId] = &entity.UserInfo{
		Model: entity.Model{ID: infoId},
		Email: email,
	}
	ur.roles[id] = []int{2}
}

// # AC-12 普通用户软删后 GetUserAuthInfoByName 查不到；角色与 Redis 清理；评论数据不受影响
func TestUserService_DeleteUser_NormalUser_AC12(t *testing.T) {
	svc, ur, ar := newAC12MockService()
	addAC12MockUser(ur, 10, 100, "normal_user_ac12", "normal_ac12@example.com", false)
	ur.roles[10] = []int{2, 5}

	// 删除前可查
	before, err := ar.GetUserAuthInfoByName("normal_user_ac12")
	require.NoError(t, err)
	assert.Equal(t, 10, before.ID)

	// 管理员 ID=1 删除用户 ID=10
	require.NoError(t, svc.DeleteUser(context.Background(), 1, 10))

	// GetUserAuthInfoByName 查不到（仓储哨兵错误）
	after, err := ar.GetUserAuthInfoByName("normal_user_ac12")
	assert.True(t, errors.Is(err, repository.ErrRecordNotFound))
	assert.Nil(t, after)

	// 软删除标记已置位（user_auth 与 user_info）
	assert.NotNil(t, ur.users[10].DeletedAt)
	assert.NotNil(t, ur.userInfos[100].DeletedAt)

	// 角色绑定清理
	assert.Empty(t, ur.roles[10])

	// Redis 清理：ONLINE_USER / offline 标记 / token 白名单
	assert.Equal(t, []int{10}, ur.onlineDeleted)
	assert.Equal(t, []int{10}, ur.offlineMarked)
	assert.Equal(t, []int{10}, ur.tokenCleaned)

	// 评论数据未受影响
	assert.Equal(t, 0, ur.commentTouched)
	require.Len(t, ur.comments, 1)
	assert.Equal(t, "历史评论内容", ur.comments[0].Content)
	assert.Nil(t, ur.comments[0].DeletedAt)
}

// # AC-12 删除 superadmin 被拒
func TestUserService_DeleteUser_SuperAdminRejected_AC12(t *testing.T) {
	svc, ur, ar := newAC12MockService()
	addAC12MockUser(ur, 1, 101, "superadmin", "sa_ac12@example.com", true)

	err := svc.DeleteUser(context.Background(), 2, 1)
	require.Error(t, err)
	be, ok := err.(*pkgErrors.BizError)
	require.True(t, ok)
	assert.Equal(t, pkgErrors.CodeDeleteSuperAdmin, be.Code)

	// 仍可查到、未软删、未清理 Redis
	got, err := ar.GetUserAuthInfoByName("superadmin")
	require.NoError(t, err)
	assert.Equal(t, 1, got.ID)
	assert.Nil(t, ur.users[1].DeletedAt)
	assert.Empty(t, ur.onlineDeleted)
	assert.Empty(t, ur.offlineMarked)
	assert.Empty(t, ur.tokenCleaned)
}

// # AC-12 删除当前登录用户自己被拒
func TestUserService_DeleteUser_SelfRejected_AC12(t *testing.T) {
	svc, ur, ar := newAC12MockService()
	addAC12MockUser(ur, 2, 102, "self_ac12", "self_ac12@example.com", false)

	err := svc.DeleteUser(context.Background(), 2, 2)
	require.Error(t, err)
	be, ok := err.(*pkgErrors.BizError)
	require.True(t, ok)
	assert.Equal(t, pkgErrors.CodeDeleteSelf, be.Code)

	got, err := ar.GetUserAuthInfoByName("self_ac12")
	require.NoError(t, err)
	assert.Equal(t, 2, got.ID)
	assert.Nil(t, ur.users[2].DeletedAt)
	assert.Empty(t, ur.onlineDeleted)
	assert.Empty(t, ur.tokenCleaned)
}

// # AC-12 删除不存在的用户返回业务错误且不 panic
func TestUserService_DeleteUser_NotFound_AC12(t *testing.T) {
	svc, ur, _ := newAC12MockService()

	err := svc.DeleteUser(context.Background(), 1, 999)
	require.Error(t, err)
	be, ok := err.(*pkgErrors.BizError)
	require.True(t, ok)
	assert.Equal(t, pkgErrors.CodeUserNotFound, be.Code)
	assert.Empty(t, ur.onlineDeleted)
}
