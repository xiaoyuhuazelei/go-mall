package service

import (
	"context"

	"mall/internal/model"
	"mall/internal/repository"
	"mall/pkg/errs"
)

// FavoriteService 用户商品收藏业务规则。
// 收藏/取消收藏都是幂等操作：并发重复请求由唯一键兜底，取消不存在也视为成功。
type FavoriteService struct {
	favorites repository.FavoriteRepository
	products  repository.ProductRepository
}

func NewFavoriteService(favorites repository.FavoriteRepository, products repository.ProductRepository) *FavoriteService {
	return &FavoriteService{favorites: favorites, products: products}
}

// List 分页查询当前用户的收藏；商品软删除后不再返回，但已下架商品仍能看到并清理。
func (s *FavoriteService) List(ctx context.Context, userID uint64, offset, limit int) ([]model.UserFavorite, int64, error) {
	list, total, err := s.favorites.List(ctx, userID, offset, limit)
	if err != nil {
		return nil, 0, errs.Wrap(err, errs.CodeInternal, "查询收藏列表失败")
	}
	return list, total, nil
}

// Add 收藏商品：商品必须仍然存在（排除软删除）；重复收藏直接成功。
func (s *FavoriteService) Add(ctx context.Context, userID, productID uint64) error {
	exists, err := s.products.Exists(ctx, productID)
	if err != nil {
		return errs.Wrap(err, errs.CodeInternal, "检查商品是否存在失败")
	}
	if !exists {
		return errs.New(errs.CodeProductNotFound, "")
	}
	if err := s.favorites.Add(ctx, userID, productID); err != nil {
		return errs.Wrap(err, errs.CodeInternal, "收藏商品失败")
	}
	return nil
}

// Remove 取消收藏：按 user_id + product_id 删除，记录不存在也算成功。
func (s *FavoriteService) Remove(ctx context.Context, userID, productID uint64) error {
	if err := s.favorites.Remove(ctx, userID, productID); err != nil {
		return errs.Wrap(err, errs.CodeInternal, "取消收藏失败")
	}
	return nil
}

// Status 查询当前用户是否收藏了某个商品；商品已删除时返回 30005，避免详情页拿到无意义的 true。
func (s *FavoriteService) Status(ctx context.Context, userID, productID uint64) (bool, error) {
	exists, err := s.products.Exists(ctx, productID)
	if err != nil {
		return false, errs.Wrap(err, errs.CodeInternal, "检查商品是否存在失败")
	}
	if !exists {
		return false, errs.New(errs.CodeProductNotFound, "")
	}
	favorited, err := s.favorites.Exists(ctx, userID, productID)
	if err != nil {
		return false, errs.Wrap(err, errs.CodeInternal, "查询收藏状态失败")
	}
	return favorited, nil
}
