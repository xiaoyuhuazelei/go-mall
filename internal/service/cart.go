package service

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"mall/internal/dto"
	"mall/internal/model"
	"mall/internal/repository"
	"mall/pkg/errs"
)

const maxCartQuantity = 99

// CartService 购物车业务规则。
type CartService struct {
	cart     repository.CartRepository
	products repository.ProductRepository
}

func NewCartService(cart repository.CartRepository, products repository.ProductRepository) *CartService {
	return &CartService{cart: cart, products: products}
}

// Add 加购：商品必须上架且有库存；重复加购累加数量。
func (s *CartService) Add(ctx context.Context, userID uint64, req dto.AddCartItemReq) (*model.CartItem, error) {
	product, err := s.products.GetByID(ctx, req.ProductID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.New(errs.CodeProductNotFound, "")
		}
		return nil, errs.Wrap(err, errs.CodeInternal, "查询商品失败")
	}
	if product.Status != model.ProductStatusOnShelf {
		return nil, errs.New(errs.CodeProductOffShelf, "")
	}
	if product.Stock < req.Quantity {
		return nil, errs.New(errs.CodeStockNotEnough, "")
	}

	existing, err := s.cart.GetByUserAndProduct(ctx, userID, req.ProductID)
	switch {
	case err == nil:
		quantity := existing.Quantity + req.Quantity
		if quantity > maxCartQuantity {
			return nil, errs.New(errs.CodeCartQuantityInvalid, "")
		}
		if _, err := s.cart.UpdateQuantity(ctx, userID, existing.ID, quantity); err != nil {
			return nil, errs.Wrap(err, errs.CodeInternal, "更新购物车失败")
		}
		existing.Quantity = quantity
		existing.Product = product
		return existing, nil

	case errors.Is(err, gorm.ErrRecordNotFound):
		item := &model.CartItem{
			UserID:    userID,
			ProductID: req.ProductID,
			Quantity:  req.Quantity,
		}
		if err := s.cart.Create(ctx, item); err != nil {
			return nil, errs.Wrap(err, errs.CodeInternal, "加入购物车失败")
		}
		item.Product = product
		return item, nil

	default:
		return nil, errs.Wrap(err, errs.CodeInternal, "查询购物车失败")
	}
}

// List 购物车列表，价格与库存实时取自商品表。
func (s *CartService) List(ctx context.Context, userID uint64) ([]model.CartItem, error) {
	list, err := s.cart.ListByUser(ctx, userID)
	if err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "查询购物车失败")
	}
	return list, nil
}

// UpdateQuantity 修改数量。
func (s *CartService) UpdateQuantity(ctx context.Context, userID, id uint64, quantity int) error {
	if quantity < 1 || quantity > maxCartQuantity {
		return errs.New(errs.CodeCartQuantityInvalid, "")
	}
	affected, err := s.cart.UpdateQuantity(ctx, userID, id, quantity)
	if err != nil {
		return errs.Wrap(err, errs.CodeInternal, "更新购物车失败")
	}
	if affected == 0 {
		return errs.New(errs.CodeCartItemNotFound, "")
	}
	return nil
}

// Remove 删除购物车项。
func (s *CartService) Remove(ctx context.Context, userID, id uint64) error {
	affected, err := s.cart.Delete(ctx, userID, id)
	if err != nil {
		return errs.Wrap(err, errs.CodeInternal, "删除购物车项失败")
	}
	if affected == 0 {
		return errs.New(errs.CodeCartItemNotFound, "")
	}
	return nil
}

// Clear 清空购物车。
func (s *CartService) Clear(ctx context.Context, userID uint64) error {
	if err := s.cart.Clear(ctx, userID); err != nil {
		return errs.Wrap(err, errs.CodeInternal, "清空购物车失败")
	}
	return nil
}
