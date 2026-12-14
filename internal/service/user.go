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

// UserService 承载用户相关业务规则，不感知 gin / HTTP。
type UserService struct {
	users repository.UserRepository
	db    *gorm.DB // 预留：跨表操作时用 database.Tx(ctx, s.db, ...)
}

func NewUserService(users repository.UserRepository, db *gorm.DB) *UserService {
	return &UserService{users: users, db: db}
}

// Create 创建用户：查重 → 加密 → 落库。
func (s *UserService) Create(ctx context.Context, req dto.CreateUserReq) (*model.User, error) {
	if _, err := s.users.GetByUsername(ctx, req.Username); err == nil {
		return nil, errs.New(errs.CodeUserExists, "")
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errs.Wrap(err, errs.CodeInternal, "查询用户失败")
	}

	hashed, err := utils.HashPassword(req.Password)
	if err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "密码加密失败")
	}

	user := &model.User{
		Username: req.Username,
		Password: hashed,
		Nickname: req.Nickname,
		Status:   model.UserStatusActive,
	}
	if req.Email != "" {
		email := req.Email
		user.Email = &email
	}

	if err := s.users.Create(ctx, user); err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "创建用户失败")
	}
	return user, nil
}

// Get 查询用户详情。
func (s *UserService) Get(ctx context.Context, id uint64) (*model.User, error) {
	user, err := s.users.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.New(errs.CodeUserNotFound, "")
		}
		return nil, errs.Wrap(err, errs.CodeInternal, "查询用户失败")
	}
	return user, nil
}

// List 分页查询用户。
func (s *UserService) List(ctx context.Context, page dto.PageReq) ([]model.User, int64, error) {
	list, total, err := s.users.List(ctx, page.Offset(), page.Size)
	if err != nil {
		return nil, 0, errs.Wrap(err, errs.CodeInternal, "查询用户列表失败")
	}
	return list, total, nil
}
