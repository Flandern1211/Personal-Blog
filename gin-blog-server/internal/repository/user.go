package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gin-blog/internal/model/entity"
	"strconv"
	"time"

	global "gin-blog/internal/global"
	"github.com/go-redis/redis/v9"
	"gorm.io/gorm"
)

type UserRepository interface {
	GetInfoById(id int) (*entity.UserAuth, error)
	UpdateUserInfo(id int, nickname, avatar, intro, website string) error
	UpdateUserPassword(id int, password string) error
	UpdateUserNicknameAndRole(authId int, nickname string, roleIds []int) error
	UpdateUserDisable(id int, isDisable bool) error
	DeleteUser(id int) error
	GetList(page, size int, loginType int8, nickname, username string) ([]entity.UserAuth, int64, error)

	// Redis operations
	GetArticleLikeSet(ctx context.Context, authId int) ([]string, error)
	GetCommentLikeSet(ctx context.Context, authId int) ([]string, error)
	GetOnlineUsers(ctx context.Context, keyword string) ([]*entity.UserAuth, error)
	SetOnlineUser(ctx context.Context, auth *entity.UserAuth, ttl time.Duration) error
	DelOnlineUser(ctx context.Context, userId int) error
	SetOfflineMark(ctx context.Context, userId int, ttl time.Duration) error
	CheckOffline(ctx context.Context, userId int) (bool, error)
	DelUserTokenWhitelist(ctx context.Context, userId int) error
}

type userRepository struct {
	db  *gorm.DB
	rdb *redis.Client
}

func NewUserRepository(db *gorm.DB, rdb *redis.Client) UserRepository {
	return &userRepository{db: db, rdb: rdb}
}

func (r *userRepository) GetInfoById(id int) (*entity.UserAuth, error) {
	var userAuth entity.UserAuth
	err := r.db.Model(&userAuth).
		Where("user_auth.deleted_at IS NULL").
		Preload("Roles").Preload("UserInfo").
		First(&userAuth, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRecordNotFound
		}
		return nil, err
	}
	return &userAuth, nil
}

func (r *userRepository) UpdateUserInfo(id int, nickname, avatar, intro, website string) error {
	return r.db.Model(&entity.UserInfo{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Select("nickname", "avatar", "intro", "website").
		Updates(entity.UserInfo{
			Nickname: nickname,
			Avatar:   avatar,
			Intro:    intro,
			Website:  website,
		}).Error
}

func (r *userRepository) UpdateUserPassword(id int, password string) error {
	return r.db.Model(&entity.UserAuth{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Update("password", password).Error
}

func (r *userRepository) UpdateUserNicknameAndRole(authId int, nickname string, roleIds []int) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var userAuth entity.UserAuth
		if err := tx.Where("deleted_at IS NULL").First(&userAuth, authId).Error; err != nil {
			return err
		}

		if err := tx.Model(&entity.UserInfo{Model: entity.Model{ID: userAuth.UserInfoId}}).
			Update("nickname", nickname).Error; err != nil {
			return err
		}

		if len(roleIds) > 0 {
			if err := tx.Delete(&entity.UserAuthRole{}, "user_auth_id = ?", authId).Error; err != nil {
				return err
			}
			var userRoles []entity.UserAuthRole
			for _, rid := range roleIds {
				userRoles = append(userRoles, entity.UserAuthRole{
					UserAuthId: authId,
					RoleId:     rid,
				})
			}
			if err := tx.Create(&userRoles).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *userRepository) UpdateUserDisable(id int, isDisable bool) error {
	return r.db.Model(&entity.UserAuth{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Update("is_disable", isDisable).Error
}

// DeleteUser 软删除用户认证信息与对应资料，并清理角色绑定；不触碰评论等业务数据。
// 用户名/邮箱加上删除后缀释放唯一约束，使被删用户可用同名/同邮箱重新注册。
func (r *userRepository) DeleteUser(id int) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var userAuth entity.UserAuth
		if err := tx.Where("deleted_at IS NULL").First(&userAuth, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrRecordNotFound
			}
			return err
		}

		now := time.Now()
		suffix := fmt.Sprintf("_deleted_%d_%d", id, now.UnixNano())

		// entity.Model.DeletedAt 为 *time.Time（非 gorm.DeletedAt），需显式更新 deleted_at 列，
		// 不能调用 tx.Delete（会物理删除行，破坏评论对用户昵称/头像的关联展示）
		if userAuth.UserInfoId > 0 {
			var userInfo entity.UserInfo
			if err := tx.Where("deleted_at IS NULL").First(&userInfo, userAuth.UserInfoId).Error; err != nil {
				if !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
			} else {
				if err := tx.Model(&entity.UserInfo{}).
					Where("id = ?", userInfo.ID).
					Updates(map[string]interface{}{
						"email":      userInfo.Email + suffix,
						"deleted_at": now,
					}).Error; err != nil {
					return err
				}
			}
		}

		if err := tx.Where("user_auth_id = ?", id).Delete(&entity.UserAuthRole{}).Error; err != nil {
			return err
		}

		return tx.Model(&entity.UserAuth{}).
			Where("id = ?", userAuth.ID).
			Updates(map[string]interface{}{
				"username":   userAuth.Username + suffix,
				"deleted_at": now,
			}).Error
	})
}

func (r *userRepository) GetList(page, size int, loginType int8, nickname, username string) ([]entity.UserAuth, int64, error) {
	var list []entity.UserAuth
	var total int64

	query := r.db.Model(&entity.UserAuth{}).
		Where("user_auth.deleted_at IS NULL").
		Joins("LEFT JOIN user_info ON user_info.id = user_auth.user_info_id AND user_info.deleted_at IS NULL")

	if loginType != 0 {
		query = query.Where("user_auth.login_type = ?", loginType)
	}
	if username != "" {
		query = query.Where("user_auth.username LIKE ?", "%"+username+"%")
	}
	if nickname != "" {
		query = query.Where("user_info.nickname LIKE ?", "%"+nickname+"%")
	}

	err := query.Count(&total).
		Preload("UserInfo").
		Preload("Roles").
		Scopes(Paginate(page, size)).
		Find(&list).Error

	return list, total, err
}

// Redis operations

func (r *userRepository) GetArticleLikeSet(ctx context.Context, authId int) ([]string, error) {
	return r.rdb.SMembers(ctx, global.ARTICLE_USER_LIKE_SET+strconv.Itoa(authId)).Result()
}

func (r *userRepository) GetCommentLikeSet(ctx context.Context, authId int) ([]string, error) {
	return r.rdb.SMembers(ctx, global.COMMENT_USER_LIKE_SET+strconv.Itoa(authId)).Result()
}

func (r *userRepository) GetOnlineUsers(ctx context.Context, keyword string) ([]*entity.UserAuth, error) {
	onlineList := make([]*entity.UserAuth, 0)
	keys := r.rdb.Keys(ctx, global.ONLINE_USER+"*").Val()

	for _, key := range keys {
		val, err := r.rdb.Get(ctx, key).Result()
		if err != nil || val == "" {
			continue
		}
		var auth entity.UserAuth
		if err := json.Unmarshal([]byte(val), &auth); err != nil {
			continue
		}
		onlineList = append(onlineList, &auth)
	}

	return onlineList, nil
}

func (r *userRepository) SetOnlineUser(ctx context.Context, auth *entity.UserAuth, ttl time.Duration) error {
	authJson, _ := json.Marshal(auth)
	return r.rdb.Set(ctx, global.ONLINE_USER+strconv.Itoa(auth.ID), string(authJson), ttl).Err()
}

func (r *userRepository) DelOnlineUser(ctx context.Context, userId int) error {
	return r.rdb.Del(ctx, global.ONLINE_USER+strconv.Itoa(userId)).Err()
}

func (r *userRepository) SetOfflineMark(ctx context.Context, userId int, ttl time.Duration) error {
	return r.rdb.Set(ctx, global.OFFLINE_USER+strconv.Itoa(userId), "1", ttl).Err()
}

func (r *userRepository) CheckOffline(ctx context.Context, userId int) (bool, error) {
	key := global.OFFLINE_USER + strconv.Itoa(userId)
	val, err := r.rdb.Exists(ctx, key).Result()
	return val == 1, err
}

// DelUserTokenWhitelist 清理指定用户在 token / refresh_token 白名单中的所有会话
func (r *userRepository) DelUserTokenWhitelist(ctx context.Context, userId int) error {
	for _, prefix := range []string{global.TOKEN_WHITELIST, global.REFRESH_TOKEN_WHITELIST} {
		keys := r.rdb.Keys(ctx, prefix+"*").Val()
		for _, key := range keys {
			if val, err := r.rdb.Get(ctx, key).Int(); err == nil && val == userId {
				r.rdb.Del(ctx, key)
			}
		}
	}
	return nil
}
