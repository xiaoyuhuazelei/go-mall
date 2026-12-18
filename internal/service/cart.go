package service

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"mall/internal/dto"
	"mall/internal/model"
	"mall/internal/repository"
	"mall/pkg/database"
	"mall/pkg/errs"
)

const maxCartQuantity = 99

// CartService 购物车业务规则。
type CartService struct {
	db       *gorm.DB
	cart     repository.CartRepository
	products repository.ProductRepository
	skus     repository.SKURepository
	users    repository.UserRepository
}

func NewCartService(
	db *gorm.DB,
	cart repository.CartRepository,
	products repository.ProductRepository,
	skus repository.SKURepository,
	users repository.UserRepository,
) *CartService {
	return &CartService{
		db:       db,
		cart:     cart,
		products: products,
		skus:     skus,
		users:    users,
	}
}

// Add 加购：商品必须上架、SKU 必须启用且库存足够；重复加购累加数量。
// 传 sku_id 时按 SKU；只有 product_id 时兼容旧客户端，解析默认/首个启用 SKU。
//
// 加购是「先读数量再写数量」的读改写：先锁用户行把同一用户的并发加购串行化，
// 再对购物车行加锁，避免两个请求都读到 quantity=1 后都写回 2，或并发插入撞唯一键。
func (s *CartService) Add(ctx context.Context, userID uint64, req dto.AddCartItemReq) (*model.CartItem, error) {
	var result *model.CartItem
	err := database.Tx(ctx, s.db, func(txCtx context.Context) error {
		if err := s.lockUser(txCtx, userID); err != nil {
			return err
		}

		product, sku, err := s.resolveProductSKU(txCtx, req)
		if err != nil {
			return err
		}

		existing, err := s.cart.GetByUserAndSKUForUpdate(txCtx, userID, sku.ID)
		switch {
		case err == nil:
			quantity := existing.Quantity + req.Quantity
			if quantity > maxCartQuantity {
				return errs.New(errs.CodeCartQuantityInvalid, "")
			}
			if quantity > sku.Stock {
				return errs.New(errs.CodeStockNotEnough, "")
			}
			affected, err := s.cart.UpdateQuantity(txCtx, userID, existing.ID, quantity)
			if err != nil {
				return errs.Wrap(err, errs.CodeInternal, "更新购物车失败")
			}
			if affected == 0 {
				return errs.New(errs.CodeCartItemNotFound, "")
			}
			existing.Quantity = quantity
			existing.Product = product
			existing.SKU = sku
			result = existing
			return nil

		case errors.Is(err, gorm.ErrRecordNotFound):
			if req.Quantity > sku.Stock {
				return errs.New(errs.CodeStockNotEnough, "")
			}
			item := &model.CartItem{
				UserID:    userID,
				ProductID: sku.ProductID,
				SKUID:     sku.ID,
				Quantity:  req.Quantity,
			}
			if err := s.cart.Create(txCtx, item); err != nil {
				if repository.IsDuplicateKey(err) {
					return errs.New(errs.CodeRequestInFlight, "购物车正在更新，请稍后重试")
				}
				return errs.Wrap(err, errs.CodeInternal, "加入购物车失败")
			}
			item.Product = product
			item.SKU = sku
			result = item
			return nil

		default:
			return errs.Wrap(err, errs.CodeInternal, "查询购物车失败")
		}
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// lockUser 锁定当前用户行，作为购物车写操作的串行化点。
func (s *CartService) lockUser(ctx context.Context, userID uint64) error {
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

// resolveProductSKU 把「sku_id」或旧的「product_id」统一解析成商品 + 启用 SKU。
func (s *CartService) resolveProductSKU(
	ctx context.Context, req dto.AddCartItemReq,
) (*model.Product, *model.ProductSKU, error) {
	hasProduct := req.ProductID != nil && *req.ProductID > 0
	hasSKU := req.SKUID != nil && *req.SKUID > 0
	if !hasProduct && !hasSKU {
		return nil, nil, errs.New(errs.CodeInvalidParam, "sku_id 和 product_id 至少传一个")
	}

	var sku *model.ProductSKU
	if hasSKU {
		found, err := s.skus.GetByID(ctx, *req.SKUID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, nil, errs.New(errs.CodeSKUNotFound, "")
			}
			return nil, nil, errs.Wrap(err, errs.CodeInternal, "查询 SKU 失败")
		}
		if hasProduct && *req.ProductID != found.ProductID {
			return nil, nil, errs.New(errs.CodeInvalidParam, "sku_id 不属于该商品")
		}
		sku = found
	} else {
		found, err := s.skus.GetDefaultForProduct(ctx, *req.ProductID)
		if err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, nil, errs.Wrap(err, errs.CodeInternal, "查询 SKU 失败")
			}
			// 区分商品不存在和商品存在但所有 SKU 都停用
			if _, perr := s.products.GetByID(ctx, *req.ProductID); perr != nil {
				if errors.Is(perr, gorm.ErrRecordNotFound) {
					return nil, nil, errs.New(errs.CodeProductNotFound, "")
				}
				return nil, nil, errs.Wrap(perr, errs.CodeInternal, "查询商品失败")
			}
			return nil, nil, errs.New(errs.CodeSKUOffShelf, "")
		}
		sku = found
	}

	product, err := s.products.GetByID(ctx, sku.ProductID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, errs.New(errs.CodeProductNotFound, "")
		}
		return nil, nil, errs.Wrap(err, errs.CodeInternal, "查询商品失败")
	}
	if product.Status != model.ProductStatusOnShelf {
		return nil, nil, errs.New(errs.CodeProductOffShelf, "")
	}
	if sku.Status != model.SKUStatusEnabled {
		return nil, nil, errs.New(errs.CodeSKUOffShelf, "")
	}
	return product, sku, nil
}

// List 购物车列表，价格与库存实时取自 SKU。
func (s *CartService) List(ctx context.Context, userID uint64) ([]model.CartItem, error) {
	list, err := s.cart.ListByUser(ctx, userID)
	if err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "查询购物车失败")
	}
	return list, nil
}

// UpdateQuantity 修改数量。与加购共用用户级串行化，避免并发读改写。
func (s *CartService) UpdateQuantity(ctx context.Context, userID, id uint64, quantity int) error {
	if quantity < 1 || quantity > maxCartQuantity {
		return errs.New(errs.CodeCartQuantityInvalid, "")
	}
	return database.Tx(ctx, s.db, func(txCtx context.Context) error {
		if err := s.lockUser(txCtx, userID); err != nil {
			return err
		}
		items, err := s.cart.ListByIDsAndUserForUpdate(txCtx, userID, []uint64{id})
		if err != nil {
			return errs.Wrap(err, errs.CodeInternal, "查询购物车失败")
		}
		if len(items) == 0 {
			return errs.New(errs.CodeCartItemNotFound, "")
		}
		// MySQL 默认只报告实际变更行；同值更新应视为成功而不是「项不存在」。
		if items[0].Quantity == quantity {
			return nil
		}
		affected, err := s.cart.UpdateQuantity(txCtx, userID, id, quantity)
		if err != nil {
			return errs.Wrap(err, errs.CodeInternal, "更新购物车失败")
		}
		if affected == 0 {
			return errs.New(errs.CodeCartItemNotFound, "")
		}
		return nil
	})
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
