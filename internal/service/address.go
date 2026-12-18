package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	"mall/internal/dto"
	"mall/internal/model"
	"mall/internal/repository"
	"mall/pkg/database"
	"mall/pkg/errs"
)

const (
	maxAddressesPerUser = 20
	// maxAddressLength 与 orders.receiver_address 的长度对齐：地址快照必须能放进订单。
	maxAddressLength = 200
)

// AddressService 收货地址业务规则。
// 默认地址切换和删除后的默认地址提升都放在事务内，并通过用户行锁串行化同一用户的地址写操作；
// 数据库唯一索引作为最后一道「每个用户最多一个默认地址」约束。
type AddressService struct {
	db        *gorm.DB
	addresses repository.AddressRepository
	users     repository.UserRepository
}

func NewAddressService(
	db *gorm.DB,
	addresses repository.AddressRepository,
	users repository.UserRepository,
) *AddressService {
	return &AddressService{db: db, addresses: addresses, users: users}
}

// lockUser 锁定当前用户行，串行化同一用户的地址数量与默认地址切换。
func (s *AddressService) lockUser(ctx context.Context, userID uint64) error {
	user, err := s.users.LockByID(ctx, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.New(errs.CodeTokenInvalid, "")
		}
		return errs.Wrap(err, errs.CodeInternal, "锁定用户失败")
	}
	if user.Status != model.UserStatusActive {
		return errs.New(errs.CodeUserDisabled, "")
	}
	return nil
}

// List 地址列表：默认地址在前，其余按 id 倒序。
func (s *AddressService) List(ctx context.Context, userID uint64) ([]model.UserAddress, error) {
	list, err := s.addresses.ListByUser(ctx, userID)
	if err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "查询收货地址失败")
	}
	return list, nil
}

// Create 新增地址：第一条自动成为默认；指定默认时在同一事务内清掉旧默认。
func (s *AddressService) Create(ctx context.Context, userID uint64, req dto.AddressReq) (*model.UserAddress, error) {
	address := &model.UserAddress{
		UserID:        userID,
		ReceiverName:  req.ReceiverName,
		ReceiverPhone: req.ReceiverPhone,
		Province:      req.Province,
		City:          req.City,
		District:      req.District,
		Detail:        req.Detail,
	}
	normalizeAddress(address)
	if err := validateAddress(address); err != nil {
		return nil, err
	}

	if err := database.Tx(ctx, s.db, func(txCtx context.Context) error {
		if err := s.lockUser(txCtx, userID); err != nil {
			return err
		}
		count, err := s.addresses.CountByUser(txCtx, userID)
		if err != nil {
			return errs.Wrap(err, errs.CodeInternal, "查询收货地址数量失败")
		}
		if count >= maxAddressesPerUser {
			return errs.New(errs.CodeInvalidParam, "收货地址最多 20 个")
		}

		address.IsDefault = req.IsDefault || count == 0
		if address.IsDefault {
			if err := s.addresses.ClearDefault(txCtx, userID); err != nil {
				return errs.Wrap(err, errs.CodeInternal, "重置默认地址失败")
			}
		}
		if err := s.addresses.Create(txCtx, address); err != nil {
			return errs.Wrap(err, errs.CodeInternal, "新增收货地址失败")
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return address, nil
}

// Update 编辑地址：is_default=true 时切换默认；false 不会取消已有默认，保证总有默认地址可用。
func (s *AddressService) Update(ctx context.Context, userID, id uint64, req dto.AddressReq) error {
	address := &model.UserAddress{
		ID:            id,
		UserID:        userID,
		ReceiverName:  req.ReceiverName,
		ReceiverPhone: req.ReceiverPhone,
		Province:      req.Province,
		City:          req.City,
		District:      req.District,
		Detail:        req.Detail,
	}
	normalizeAddress(address)
	if err := validateAddress(address); err != nil {
		return err
	}

	return database.Tx(ctx, s.db, func(txCtx context.Context) error {
		if err := s.lockUser(txCtx, userID); err != nil {
			return err
		}
		existing, err := s.addresses.GetByUserAndID(txCtx, userID, id)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errs.New(errs.CodeAddressNotFound, "")
			}
			return errs.Wrap(err, errs.CodeInternal, "查询收货地址失败")
		}

		address.IsDefault = existing.IsDefault || req.IsDefault
		if req.IsDefault && !existing.IsDefault {
			if err := s.addresses.ClearDefault(txCtx, userID); err != nil {
				return errs.Wrap(err, errs.CodeInternal, "重置默认地址失败")
			}
		}

		// RowsAffected 可能为 0（内容没变时 MySQL 只统计实际变更行），存在性已在上面的查询确认过。
		if _, err := s.addresses.Update(txCtx, userID, id, address); err != nil {
			return errs.Wrap(err, errs.CodeInternal, "更新收货地址失败")
		}
		return nil
	})
}

// SetDefault 设为默认：同一事务内先清旧默认再设置，重复设置也安全。
func (s *AddressService) SetDefault(ctx context.Context, userID, id uint64) error {
	return database.Tx(ctx, s.db, func(txCtx context.Context) error {
		if err := s.lockUser(txCtx, userID); err != nil {
			return err
		}
		if _, err := s.addresses.GetByUserAndID(txCtx, userID, id); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errs.New(errs.CodeAddressNotFound, "")
			}
			return errs.Wrap(err, errs.CodeInternal, "查询收货地址失败")
		}
		if err := s.addresses.ClearDefault(txCtx, userID); err != nil {
			return errs.Wrap(err, errs.CodeInternal, "重置默认地址失败")
		}
		affected, err := s.addresses.SetDefault(txCtx, userID, id)
		if err != nil {
			return errs.Wrap(err, errs.CodeInternal, "设置默认地址失败")
		}
		if affected == 0 {
			return errs.New(errs.CodeAddressNotFound, "")
		}
		return nil
	})
}

// Delete 删除地址：删的是默认地址时，把剩余地址中最近更新的一条提升为默认。
func (s *AddressService) Delete(ctx context.Context, userID, id uint64) error {
	return database.Tx(ctx, s.db, func(txCtx context.Context) error {
		if err := s.lockUser(txCtx, userID); err != nil {
			return err
		}
		existing, err := s.addresses.GetByUserAndID(txCtx, userID, id)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errs.New(errs.CodeAddressNotFound, "")
			}
			return errs.Wrap(err, errs.CodeInternal, "查询收货地址失败")
		}

		affected, err := s.addresses.DeleteByUserAndID(txCtx, userID, id)
		if err != nil {
			return errs.Wrap(err, errs.CodeInternal, "删除收货地址失败")
		}
		if affected == 0 {
			return errs.New(errs.CodeAddressNotFound, "")
		}
		if !existing.IsDefault {
			return nil
		}

		latest, err := s.addresses.LatestByUser(txCtx, userID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return errs.Wrap(err, errs.CodeInternal, "查询收货地址失败")
		}
		if _, err := s.addresses.SetDefault(txCtx, userID, latest.ID); err != nil {
			return errs.Wrap(err, errs.CodeInternal, "提升默认地址失败")
		}
		return nil
	})
}

func normalizeAddress(address *model.UserAddress) {
	address.ReceiverName = strings.TrimSpace(address.ReceiverName)
	address.Province = strings.TrimSpace(address.Province)
	address.City = strings.TrimSpace(address.City)
	address.District = strings.TrimSpace(address.District)
	address.Detail = strings.TrimSpace(address.Detail)
}

// validateAddress 与 orders.receiver_address 字段对齐：必填文本非空，拼出的单行地址不能超过 200 字。
func validateAddress(address *model.UserAddress) error {
	if address.ReceiverName == "" {
		return errs.New(errs.CodeInvalidParam, "收货人不能为空")
	}
	if address.Detail == "" {
		return errs.New(errs.CodeInvalidParam, "详细地址不能为空")
	}
	if utf8.RuneCountInString(address.FullAddress()) > maxAddressLength {
		return errs.New(errs.CodeInvalidParam, "收货地址过长（最多 200 字）")
	}
	return nil
}
