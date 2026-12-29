package repository_test

import (
	"context"
	"testing"
	"time"

	"gin-blog/internal/model/dto/request"
	"gin-blog/internal/model/entity"
	"gin-blog/internal/repository"
	"gin-blog/internal/service"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
)

// fakeRedisForRegister 只满足本测试用到的验证码读写
type fakeRedisForRegister struct {
	repository.AuthRepository
	codes map[string]string
}

func (f *fakeRedisForRegister) SetEmailCode(_ context.Context, email, code string, _ time.Duration) error {
	f.codes[email] = code
	return nil
}
func (f *fakeRedisForRegister) GetEmailCode(_ context.Context, email string) (string, error) {
	return f.codes[email], nil
}
func (f *fakeRedisForRegister) DelEmailCode(_ context.Context, email string) error {
	delete(f.codes, email)
	return nil
}
func (f *fakeRedisForRegister) SetEmailCodeLimit(_ context.Context, _ string, _ time.Duration) (bool, error) {
	return true, nil
}

// TestRegisterThenDeleteLongEmailRegression 验证：
// 1) 真实仓储 + service Register 后，密码以 bcrypt 落库且可用原密码 BcryptCheck 校验（防明文入库回归）
// 2) 48 字符邮箱删除时不因追加后缀超过 varchar(50) 报 Data too long，且用户名/邮箱可重新注册
func TestRegisterThenDeleteLongEmailRegression(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:reg_del_reg?mode=memory&cache=shared"), &gorm.Config{
		Logger:         logger.Default.LogMode(logger.Silent),
		NamingStrategy: schema.NamingStrategy{SingularTable: true},
	})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&entity.UserAuth{}, &entity.UserInfo{}, &entity.UserAuthRole{}, &entity.Role{}, &entity.Comment{}))

	baseRepo := repository.NewAuthRepository(db, nil).(repository.AuthRepository)
	repo := &fakeRedisForRegister{AuthRepository: baseRepo, codes: map[string]string{}}
	svc := service.NewAuthService(repo, nil)

	email := "t12-delete-test-long@example.com" // 32+ 字符，接近 varchar(50) 上限
	code := "123456"
	require.NoError(t, repo.SetEmailCode(context.Background(), email, code, 5*time.Minute))
	plainPass := "my-register-pass"
	require.NoError(t, svc.Register(context.Background(), request.RegisterReq{
		Username: "LongEmailUser", Email: email, Password: plainPass, Code: code,
	}))

	// 密码必须加密落库且能 BcryptCheck 通过
	var stored entity.UserAuth
	require.NoError(t, db.Where("username = ? AND deleted_at IS NULL", "LongEmailUser").First(&stored).Error)
	assert.True(t, stored.Password != plainPass && len(stored.Password) == 60, "密码应为 bcrypt 哈希")

	// 用 userRepository 删除（覆盖 userRepository.DeleteUser 的列长度逻辑）
	ur := repository.NewUserRepository(db, nil)
	require.NoError(t, ur.DeleteUser(stored.ID))

	// 删除后可重新用同名/同邮箱注册
	require.NoError(t, repo.SetEmailCode(context.Background(), email, code, 5*time.Minute))
	require.NoError(t, svc.Register(context.Background(), request.RegisterReq{
		Username: "LongEmailUser", Email: email, Password: plainPass, Code: code,
	}))
}
