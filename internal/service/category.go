package service

import (
	"context"
	"errors"
	"strings"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"mall/internal/dto"
	"mall/internal/model"
	"mall/internal/repository"
	"mall/pkg/cache"
	"mall/pkg/errs"
	"mall/pkg/logger"
)

// CategoryService 分类业务规则。
type CategoryService struct {
	categories repository.CategoryRepository
	products   repository.ProductRepository
	cache      *cache.Client
}

func NewCategoryService(
	categories repository.CategoryRepository,
	products repository.ProductRepository,
	cacheClient *cache.Client,
) *CategoryService {
	return &CategoryService{categories: categories, products: products, cache: cacheClient}
}

// Create 创建分类：父分类必须存在，同层级名称不能重复。
func (s *CategoryService) Create(ctx context.Context, req dto.CreateCategoryReq) (*model.Category, error) {
	if req.ParentID != 0 {
		if _, err := s.categories.GetByID(ctx, req.ParentID); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, errs.New(errs.CodeCategoryNotFound, "父分类不存在")
			}
			return nil, errs.Wrap(err, errs.CodeInternal, "查询父分类失败")
		}
	}

	name := strings.TrimSpace(req.Name)
	if _, err := s.categories.GetByNameAndParent(ctx, name, req.ParentID); err == nil {
		return nil, errs.New(errs.CodeCategoryNameExists, "")
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errs.Wrap(err, errs.CodeInternal, "查询分类失败")
	}

	category := &model.Category{
		ParentID: req.ParentID,
		Name:     name,
		Sort:     req.Sort,
		Status:   model.CategoryStatusEnabled,
	}
	if err := s.categories.Create(ctx, category); err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "创建分类失败")
	}
	return category, nil
}

// List 分类列表，按 sort 升序。
func (s *CategoryService) List(ctx context.Context) ([]model.Category, error) {
	list, err := s.categories.List(ctx)
	if err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "查询分类列表失败")
	}
	return list, nil
}

// Update 更新分类，只覆盖显式传入的字段。
func (s *CategoryService) Update(ctx context.Context, id uint64, req dto.UpdateCategoryReq) error {
	if _, err := s.categories.GetByID(ctx, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.New(errs.CodeCategoryNotFound, "")
		}
		return errs.Wrap(err, errs.CodeInternal, "查询分类失败")
	}

	fields := make(map[string]any, 3)
	if req.Name != nil {
		fields["name"] = strings.TrimSpace(*req.Name)
	}
	if req.Sort != nil {
		fields["sort"] = *req.Sort
	}
	if req.Status != nil {
		fields["status"] = *req.Status
	}
	if len(fields) == 0 {
		return nil
	}
	if err := s.categories.Update(ctx, id, fields); err != nil {
		return errs.Wrap(err, errs.CodeInternal, "更新分类失败")
	}

	// 分类名/状态变了，该分类下商品的详情缓存（含 category_name）必须失效
	s.invalidateProducts(ctx, id)
	return nil
}

// Delete 删除分类：有子分类或商品时拒绝，避免误删。
func (s *CategoryService) Delete(ctx context.Context, id uint64) error {
	if _, err := s.categories.GetByID(ctx, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.New(errs.CodeCategoryNotFound, "")
		}
		return errs.Wrap(err, errs.CodeInternal, "查询分类失败")
	}

	children, err := s.categories.CountChildren(ctx, id)
	if err != nil {
		return errs.Wrap(err, errs.CodeInternal, "查询子分类失败")
	}
	if children > 0 {
		return errs.New(errs.CodeCategoryHasChildren, "")
	}

	products, err := s.products.CountByCategoryID(ctx, id)
	if err != nil {
		return errs.Wrap(err, errs.CodeInternal, "查询分类下商品失败")
	}
	if products > 0 {
		return errs.New(errs.CodeCategoryHasProducts, "")
	}

	if err := s.categories.Delete(ctx, id); err != nil {
		return errs.Wrap(err, errs.CodeInternal, "删除分类失败")
	}
	return nil
}

// invalidateProducts 分类变更后批量失效该分类下商品的详情缓存。
func (s *CategoryService) invalidateProducts(ctx context.Context, categoryID uint64) {
	if s.cache == nil {
		return
	}

	ids, err := s.products.ListIDsByCategory(ctx, categoryID)
	if err != nil {
		logger.L().Warn("查询分类下商品失败，跳过缓存失效",
			zap.Uint64("category_id", categoryID), zap.Error(err))
		return
	}

	keys := make([]string, 0, len(ids))
	for _, id := range ids {
		keys = append(keys, s.cache.ProductKey(id))
	}
	if err := s.cache.DeleteMany(ctx, keys); err != nil && !errors.Is(err, cache.ErrCircuitOpen) {
		logger.L().Warn("失效分类下商品缓存失败",
			zap.Uint64("category_id", categoryID), zap.Int("count", len(keys)), zap.Error(err))
	}
}
