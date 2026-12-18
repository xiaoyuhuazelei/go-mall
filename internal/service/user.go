package service

import (
	"context"
	"errors"
	"strings"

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

	// bcrypt 的明文上限是 72 字节；中文密码可能 32 个字符就超过上限。
	if len(req.Password) > 72 {
		return nil, errs.New(errs.CodeInvalidParam, "密码长度不能超过 72 字节")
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
		// 并发同名、重复邮箱或与软删除账号冲突都会落到唯一索引。
		if repository.IsDuplicateKey(err) {
			return nil, errs.New(errs.CodeUserExists, "用户名或邮箱已存在")
		}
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
	list, total, err := s.users.List(ctx, repository.UserFilter{
		Offset: page.Offset(),
		Limit:  page.Size,
	})
	if err != nil {
		return nil, 0, errs.Wrap(err, errs.CodeInternal, "查询用户列表失败")
	}
	return list, total, nil
}

// ListAdmin 管理端用户列表，支持关键字、状态、角色筛选。
func (s *UserService) ListAdmin(ctx context.Context, req dto.UserListReq) ([]model.User, int64, error) {
	page := dto.PageReq{Page: req.Page, Size: req.Size}
	page.Normalize()

	list, total, err := s.users.List(ctx, repository.UserFilter{
		Keyword: strings.TrimSpace(req.Keyword),
		Status:  req.Status,
		Role:    req.Role,
		Offset:  page.Offset(),
		Limit:   page.Size,
	})
	if err != nil {
		return nil, 0, errs.Wrap(err, errs.CodeInternal, "查询用户列表失败")
	}
	return list, total, nil
}

// UpdateStatus 启用 / 禁用用户。管理员不能禁用自己，避免把自己锁在后台外。
func (s *UserService) UpdateStatus(ctx context.Context, operatorID, id uint64, status int8) error {
	if status != model.UserStatusDisabled && status != model.UserStatusActive {
		return errs.New(errs.CodeInvalidParam, "用户状态非法")
	}
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	if id == operatorID && status == model.UserStatusDisabled {
		return errs.New(errs.CodeInvalidParam, "不能禁用当前登录账号")
	}

	if err := s.users.UpdateFields(ctx, id, map[string]any{"status": status}); err != nil {
		return errs.Wrap(err, errs.CodeInternal, "更新用户状态失败")
	}
	return nil
}

// UpdateRole 授予 / 撤销管理员角色。同样禁止操作自己，避免误降权。
func (s *UserService) UpdateRole(ctx context.Context, operatorID, id uint64, role int8) error {
	if role != model.UserRoleUser && role != model.UserRoleAdmin {
		return errs.New(errs.CodeInvalidParam, "用户角色非法")
	}
	if _, err := s.Get(ctx, id); err != nil {
		return err
	}
	if id == operatorID && role != model.UserRoleAdmin {
		return errs.New(errs.CodeInvalidParam, "不能取消当前登录账号的管理员权限")
	}

	if err := s.users.UpdateFields(ctx, id, map[string]any{"role": role}); err != nil {
		return errs.Wrap(err, errs.CodeInternal, "更新用户角色失败")
	}
	return nil
}
