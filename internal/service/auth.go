package service

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"mall/internal/dto"
	"mall/internal/model"
	"mall/internal/repository"
	"mall/pkg/errs"
	"mall/pkg/utils"
)

// AuthService 负责登录校验与 token 签发。
type AuthService struct {
	users  repository.UserRepository
	tokens *utils.TokenManager
}

func NewAuthService(users repository.UserRepository, tokens *utils.TokenManager) *AuthService {
	return &AuthService{users: users, tokens: tokens}
}

// Login 校验用户名密码并签发 token。
// 用户不存在与密码错误都返回同一错误码，避免账号枚举。
func (s *AuthService) Login(ctx context.Context, req dto.LoginReq) (*dto.LoginResp, error) {
	user, err := s.users.GetByUsername(ctx, req.Username)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.New(errs.CodePasswordWrong, "")
		}
		return nil, errs.Wrap(err, errs.CodeInternal, "查询用户失败")
	}

	if !utils.CheckPassword(user.Password, req.Password) {
		return nil, errs.New(errs.CodePasswordWrong, "")
	}
	if user.Status != model.UserStatusActive {
		return nil, errs.New(errs.CodeUserDisabled, "")
	}

	token, expiresAt, err := s.tokens.Generate(user.ID, user.Username)
	if err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "签发 token 失败")
	}

	return &dto.LoginResp{
		Token:     token,
		ExpiresAt: expiresAt,
		User:      dto.NewUserResp(user),
	}, nil
}

// CurrentUser 供 /profile 使用：token 通过后按 ID 再取一次最新资料。
func (s *AuthService) CurrentUser(ctx context.Context, userID uint64) (*model.User, error) {
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.New(errs.CodeUserNotFound, "")
		}
		return nil, errs.Wrap(err, errs.CodeInternal, "查询用户失败")
	}
	if user.Status != model.UserStatusActive {
		return nil, errs.New(errs.CodeUserDisabled, "")
	}
	return user, nil
}
