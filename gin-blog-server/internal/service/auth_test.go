package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"gin-blog/internal/model/dto/request"
	"gin-blog/internal/model/entity"
	"gin-blog/internal/repository"
	"gin-blog/internal/utils"
	pkgErrors "gin-blog/pkg/errors"

	"github.com/go-redis/redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeCodeAuthRepo 内存模拟用户与 Redis 邮箱验证码/限频存储，now 可手动推进以测试有效期。
type fakeCodeAuthRepo struct {
	repository.AuthRepository
	users   map[string]*entity.UserAuth // 以用户名为 key
	codes   map[string]fakeCodeEntry
	limits  map[string]time.Time // 限频窗口截止时间
	lastTTL map[string]time.Duration
	now     time.Time
}

type fakeCodeEntry struct {
	code      string
	expiresAt time.Time
}

func (f *fakeCodeAuthRepo) GetUserAuthByEmail(email string) (*entity.UserAuth, error) {
	for _, u := range f.users {
		if strings.EqualFold(u.Username, email) || (u.UserInfo != nil && strings.EqualFold(u.UserInfo.Email, email)) {
			return u, nil
		}
	}
	return nil, repository.ErrRecordNotFound
}

func (f *fakeCodeAuthRepo) CreateNewUser(username, email, password string) (*entity.UserAuth, *entity.UserInfo, *entity.UserAuthRole, error) {
	info := &entity.UserInfo{Email: email, Nickname: username}
	info.ID = len(f.users) + 100
	ua := &entity.UserAuth{Username: username, UserInfoId: info.ID, UserInfo: info}
	ua.ID = len(f.users) + 1
	h, err := utils.BcryptHash(password)
	if err != nil {
		return nil, nil, nil, err
	}
	ua.Password = h
	f.users[username] = ua
	return ua, info, nil, nil
}

func (f *fakeCodeAuthRepo) GetUserAuthInfoByName(username string) (*entity.UserAuth, error) {
	for _, u := range f.users {
		if u.Username == username {
			return u, nil
		}
	}
	return nil, repository.ErrRecordNotFound
}

func (f *fakeCodeAuthRepo) GetUserInfoById(id int) (*entity.UserInfo, error) {
	return &entity.UserInfo{Email: "tester@example.com"}, nil
}

func (f *fakeCodeAuthRepo) GetRoleIdsByUserId(userId int) ([]int, error) {
	return []int{2}, nil
}

func (f *fakeCodeAuthRepo) SetEmailCode(ctx context.Context, email, code string, ttl time.Duration) error {
	f.codes[email] = fakeCodeEntry{code: code, expiresAt: f.now.Add(ttl)}
	f.lastTTL[email] = ttl
	return nil
}

func (f *fakeCodeAuthRepo) GetEmailCode(ctx context.Context, email string) (string, error) {
	entry, ok := f.codes[email]
	if !ok || !f.now.Before(entry.expiresAt) {
		return "", redis.Nil
	}
	return entry.code, nil
}

func (f *fakeCodeAuthRepo) DelEmailCode(ctx context.Context, email string) error {
	delete(f.codes, email)
	return nil
}

func (f *fakeCodeAuthRepo) SetEmailCodeLimit(ctx context.Context, email string, ttl time.Duration) (bool, error) {
	if expireAt, ok := f.limits[email]; ok && f.now.Before(expireAt) {
		return false, nil
	}
	f.limits[email] = f.now.Add(ttl)
	return true, nil
}

type fakePasswordUserRepo struct {
	repository.UserRepository
	auth *fakeCodeAuthRepo
}

func (f *fakePasswordUserRepo) UpdateUserPassword(id int, password string) error {
	for _, u := range f.auth.users {
		if u.ID == id {
			u.Password = password
		}
	}
	return nil
}

type sentMail struct {
	email string
	code  string
}

func newResetPwdTestService(t *testing.T) (*authService, *fakeCodeAuthRepo, *int, *[]sentMail) {
	t.Helper()
	oldHash, err := utils.BcryptHash("old-password")
	require.NoError(t, err)

	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	ar := &fakeCodeAuthRepo{
		users: map[string]*entity.UserAuth{
			"registered@example.com": {
				Model:    entity.Model{ID: 7},
				Username: "registered@example.com",
				Password: oldHash,
			},
		},
		codes:   map[string]fakeCodeEntry{},
		limits:  map[string]time.Time{},
		lastTTL: map[string]time.Duration{},
		now:     now,
	}
	ur := &fakePasswordUserRepo{auth: ar}
	sentCount := 0
	mails := []sentMail{}
	svc := &authService{
		authRepo: ar,
		userRepo: ur,
		sendEmail: func(email string, data *utils.EmailData) error {
			sentCount++
			mails = append(mails, sentMail{email: email, code: data.Code})
			return nil
		},
	}
	return svc, ar, &sentCount, &mails
}

func bizCode(t *testing.T, err error) int {
	t.Helper()
	require.Error(t, err)
	var be *pkgErrors.BizError
	require.ErrorAs(t, err, &be)
	return be.Code
}

// AC-07 ②：验证码 5 分钟有效（TTL 为 5 分钟，窗口内可用，超过 5 分钟失效）
func TestAC07_ResetPasswordCodeExpiresAfterFiveMinutes(t *testing.T) {
	svc, ar, _, mails := newResetPwdTestService(t)
	ctx := context.Background()
	email := "registered@example.com"

	require.NoError(t, svc.SendCode(ctx, email))
	assert.Equal(t, 5*time.Minute, ar.lastTTL[email])

	// 4 分 59 秒仍在有效期内
	ar.now = ar.now.Add(4*time.Minute + 59*time.Second)
	code := (*mails)[0].code
	assert.NoError(t, svc.ResetPassword(ctx, request.ResetPasswordReq{Email: email, Code: code, Password: "new-pass-1"}))

	// 重新发码（推进超过限频窗口），5 分 1 秒后已过期
	ar.now = ar.now.Add(60 * time.Second)
	require.NoError(t, svc.SendCode(ctx, email))
	code = (*mails)[1].code
	ar.now = ar.now.Add(5*time.Minute + time.Second)

	err := svc.ResetPassword(ctx, request.ResetPasswordReq{Email: email, Code: code, Password: "another-pass"})
	assert.Equal(t, pkgErrors.CodeCodeWrong, bizCode(t, err))
}

// AC-07 ② + ④：验证码一次性使用，重置后新密码可登录、旧密码失效
func TestAC07_ResetPasswordOneTimeCodeAndOldPasswordInvalidated(t *testing.T) {
	svc, ar, _, mails := newResetPwdTestService(t)
	ctx := context.Background()
	email := "registered@example.com"
	const newPassword = "brand-new-pass"

	require.NoError(t, svc.SendCode(ctx, email))
	code := (*mails)[0].code

	require.NoError(t, svc.ResetPassword(ctx, request.ResetPasswordReq{Email: email, Code: code, Password: newPassword}))
	_, _, _, _, _, err := svc.doLogin(ctx, request.LoginReq{Username: email, Password: newPassword}, "127.0.0.1", "local")
	assert.NoError(t, err)
	_, _, _, _, _, err = svc.doLogin(ctx, request.LoginReq{Username: email, Password: "old-password"}, "127.0.0.1", "local")
	assert.Equal(t, pkgErrors.CodeInvalidCredentials, bizCode(t, err))

	// 同一个验证码不能再次使用
	err = svc.ResetPassword(ctx, request.ResetPasswordReq{Email: email, Code: code, Password: "hijack-pass"})
	assert.Equal(t, pkgErrors.CodeCodeWrong, bizCode(t, err))
	assert.True(t, utils.BcryptCheck(newPassword, ar.users[email].Password))
}

// AC-07 ③：同邮箱 60s 内只发 1 封（限频），不同邮箱互不影响
func TestAC07_SendCodeRateLimitPerEmail60s(t *testing.T) {
	svc, ar, sentCount, _ := newResetPwdTestService(t)
	ctx := context.Background()
	email := "registered@example.com"

	require.NoError(t, svc.SendCode(ctx, email))
	assert.Equal(t, 1, *sentCount)

	// 60 秒窗口内重发被拒，且未发送邮件
	ar.now = ar.now.Add(59 * time.Second)
	err := svc.SendCode(ctx, email)
	assert.Equal(t, pkgErrors.CodeSendCodeTooOften, bizCode(t, err))
	assert.Equal(t, 1, *sentCount)

	// 不同邮箱不受该邮箱限频影响
	require.NoError(t, svc.SendCode(ctx, "other@example.com"))
	assert.Equal(t, 2, *sentCount)

	// 满 60 秒后可再次发送
	ar.now = ar.now.Add(1 * time.Second)
	require.NoError(t, svc.SendCode(ctx, email))
	assert.Equal(t, 3, *sentCount)
}

// AC-07 ①：邮箱不存在时报通用错误，与验证码错误的响应码和文案完全一致（不泄露是否注册）
func TestAC07_ResetPasswordUnknownEmailNotLeaked(t *testing.T) {
	svc, ar, _, mails := newResetPwdTestService(t)
	ctx := context.Background()
	const existingEmail = "registered@example.com"
	const unknownEmail = "nobody@example.com"

	require.NoError(t, svc.SendCode(ctx, existingEmail))
	validCode := (*mails)[0].code

	// 已注册邮箱 + 错误验证码
	errKnownWrongCode := svc.ResetPassword(ctx, request.ResetPasswordReq{
		Email: existingEmail, Code: "000000", Password: "new-pass-1",
	})
	// 已注册邮箱 + 正确验证码，对照组
	assert.NoError(t, svc.ResetPassword(ctx, request.ResetPasswordReq{
		Email: existingEmail, Code: validCode, Password: "new-pass-1",
	}))

	// 未注册邮箱 + 任意验证码（即使猜测一个刚发过的验证码也不行）
	for _, code := range []string{"000000", validCode, ""} {
		errUnknown := svc.ResetPassword(ctx, request.ResetPasswordReq{
			Email: unknownEmail, Code: code, Password: "new-pass-1",
		})
		beKnown, ok1 := errKnownWrongCode.(*pkgErrors.BizError)
		beUnknown, ok2 := errUnknown.(*pkgErrors.BizError)
		require.True(t, ok1 && ok2)
		assert.Equal(t, pkgErrors.CodeCodeWrong, beUnknown.Code)
		assert.Equal(t, beKnown.Code, beUnknown.Code)
		assert.Equal(t, beKnown.Message, beUnknown.Message)
		assert.NotEqual(t, pkgErrors.CodeUserNotFound, beUnknown.Code)
	}
	assert.NotEqual(t, ar.users[existingEmail].Password, "")
}

// # AC-10/AC-11 未注册邮箱注册不得误报“已注册”；username 作为登录名；已注册邮箱 6104、用户名重复 6103
func TestAuthServiceRegisterNewEmail(t *testing.T) {
	ar := &fakeCodeAuthRepo{
		users:   map[string]*entity.UserAuth{},
		codes:   map[string]fakeCodeEntry{},
		limits:  map[string]time.Time{},
		lastTTL: map[string]time.Duration{},
		now:     time.Now(),
	}
	svc := &authService{authRepo: ar}
	ctx := context.Background()

	email := "fresh@example.com"
	username := "Flandern"
	code := "246810"
	passA := "my-pass-123"
	passB := "other-pass-123"
	require.NoError(t, ar.SetEmailCode(ctx, email, code, emailCodeTTL))

	// 未注册邮箱：应成功注册，登录名为用户填的 username
	err := svc.Register(ctx, request.RegisterReq{Username: username, Email: email, Password: passA, Code: code})
	assert.NoError(t, err, "未注册邮箱不应误报已注册")
	require.Contains(t, ar.users, username)
	assert.Equal(t, email, ar.users[username].UserInfo.Email)
	assert.True(t, utils.BcryptCheck(passA, ar.users[username].Password))

	// 已注册邮箱：返回 6104
	require.NoError(t, ar.SetEmailCode(ctx, email, code, emailCodeTTL))
	err2 := svc.Register(ctx, request.RegisterReq{Username: "other-user", Email: email, Password: passB, Code: code})
	be, ok := err2.(*pkgErrors.BizError)
	require.True(t, ok)
	assert.Equal(t, pkgErrors.CodeEmailExist, be.Code)

	// 已占用用户名：返回 6103
	otherEmail := "other@example.com"
	require.NoError(t, ar.SetEmailCode(ctx, otherEmail, code, emailCodeTTL))
	err3 := svc.Register(ctx, request.RegisterReq{Username: username, Email: otherEmail, Password: passB, Code: code})
	be3, ok3 := err3.(*pkgErrors.BizError)
	require.True(t, ok3)
	assert.Equal(t, pkgErrors.CodeUserAlreadyExists, be3.Code)
}
