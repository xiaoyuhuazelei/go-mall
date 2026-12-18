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

// maxCategoryDepth 分类树最大层级（顶级为第 1 层）。层级过深时前端渲染和筛选都会失控。
const maxCategoryDepth = 3

// Create 创建分类：父分类必须存在，层级不超过上限，同层级名称不能重复。
func (s *CategoryService) Create(ctx context.Context, req dto.CreateCategoryReq) (*model.Category, error) {
	if req.ParentID != 0 {
		chain, err := s.ancestorIDs(ctx, req.ParentID)
		if err != nil {
			return nil, err
		}
		if len(chain)+1 > maxCategoryDepth {
			return nil, errs.New(errs.CodeCategoryDepthExceeded, "")
		}
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, errs.New(errs.CodeInvalidParam, "分类名称不能为空")
	}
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

// Tree 返回嵌套分类树，供前端一次渲染多级分类。
func (s *CategoryService) Tree(ctx context.Context) ([]dto.CategoryTreeResp, error) {
	list, err := s.categories.List(ctx)
	if err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "查询分类列表失败")
	}
	return dto.NewCategoryTree(list), nil
}

// Update 更新分类，只覆盖显式传入的字段。
//
// 允许改父分类（移动到别的层级），但要做三件事：
//  1. 不能挂到自己下面；
//  2. 不能挂到自己的子孙下面（成环）；
//  3. 移动后「父层级 + 子树高度」不能超过层级上限。
func (s *CategoryService) Update(ctx context.Context, id uint64, req dto.UpdateCategoryReq) error {
	current, err := s.categories.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.New(errs.CodeCategoryNotFound, "")
		}
		return errs.Wrap(err, errs.CodeInternal, "查询分类失败")
	}

	name := current.Name
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
		if name == "" {
			return errs.New(errs.CodeInvalidParam, "分类名称不能为空")
		}
	}
	parentID := current.ParentID
	if req.ParentID != nil {
		parentID = *req.ParentID
		if parentID == id {
			return errs.New(errs.CodeInvalidParam, "不能把分类挂到自己下面")
		}
		if parentID != 0 {
			chain, err := s.ancestorIDs(ctx, parentID)
			if err != nil {
				return err
			}
			for _, ancestor := range chain {
				if ancestor == id {
					return errs.New(errs.CodeInvalidParam, "不能把分类移动到自己的子分类下面")
				}
			}
			height, err := s.subtreeHeight(ctx, id)
			if err != nil {
				return err
			}
			if len(chain)+height > maxCategoryDepth {
				return errs.New(errs.CodeCategoryDepthExceeded, "")
			}
		}
	}

	// 同层级不能重名（改名的同时换父级也要校验目标位置）
	if existing, err := s.categories.GetByNameAndParent(ctx, name, parentID); err == nil {
		if existing.ID != id {
			return errs.New(errs.CodeCategoryNameExists, "")
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return errs.Wrap(err, errs.CodeInternal, "查询分类失败")
	}

	fields := make(map[string]any, 4)
	if req.Name != nil {
		fields["name"] = name
	}
	if req.Sort != nil {
		fields["sort"] = *req.Sort
	}
	if req.Status != nil {
		fields["status"] = *req.Status
	}
	if req.ParentID != nil {
		fields["parent_id"] = parentID
	}
	if len(fields) == 0 {
		return nil
	}
	if err := s.categories.Update(ctx, id, fields); err != nil {
		return errs.Wrap(err, errs.CodeInternal, "更新分类失败")
	}

	// 分类名/状态变了，该分类下商品的详情缓存（含 category_name）必须失效，
	// 商品列表缓存里的 category_name 也不能继续使用旧版本。
	s.invalidateProducts(ctx, id)
	s.bumpProductListVersion(ctx)
	return nil
}

// ancestorIDs 返回 id 自身及其所有上级（不含 0）。链长即层级，同时用于判环与层级校验。
func (s *CategoryService) ancestorIDs(ctx context.Context, id uint64) ([]uint64, error) {
	chain := make([]uint64, 0, maxCategoryDepth)
	for cur := id; cur != 0; {
		category, err := s.categories.GetByID(ctx, cur)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, errs.New(errs.CodeCategoryNotFound, "父分类不存在")
			}
			return nil, errs.Wrap(err, errs.CodeInternal, "查询上级分类失败")
		}
		chain = append(chain, cur)
		cur = category.ParentID
		// 正常数据不会超过上限；超过说明存量数据被外部改出了环，兜底跳出
		if len(chain) > 100 {
			return nil, errs.New(errs.CodeInvalidParam, "分类层级数据异常")
		}
	}
	return chain, nil
}

// subtreeHeight 返回以 id 为根的子树高度（含自身，叶子为 1）。
func (s *CategoryService) subtreeHeight(ctx context.Context, id uint64) (int, error) {
	all, err := s.categories.List(ctx)
	if err != nil {
		return 0, errs.Wrap(err, errs.CodeInternal, "查询分类列表失败")
	}
	children := make(map[uint64][]uint64, len(all))
	for i := range all {
		children[all[i].ParentID] = append(children[all[i].ParentID], all[i].ID)
	}

	var height func(cur uint64, seen map[uint64]bool) int
	height = func(cur uint64, seen map[uint64]bool) int {
		if seen[cur] {
			return 0
		}
		seen[cur] = true
		h := 1
		for _, child := range children[cur] {
			if next := height(child, seen) + 1; next > h {
				h = next
			}
		}
		return h
	}
	return height(id, make(map[uint64]bool)), nil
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

// bumpProductListVersion 分类信息变更后让商品列表缓存整体失效。
func (s *CategoryService) bumpProductListVersion(ctx context.Context) {
	if s.cache == nil {
		return
	}
	cacheCtx, cancel := detachedSideEffectContext(ctx)
	defer cancel()
	if err := s.cache.BumpVersion(cacheCtx, "product:list"); err != nil && !errors.Is(err, cache.ErrCircuitOpen) {
		logger.L().Warn("分类变更后递增商品列表版本号失败", zap.Error(err))
	}
}

// invalidateProducts 分类变更后批量失效该分类下商品的详情缓存。
func (s *CategoryService) invalidateProducts(ctx context.Context, categoryID uint64) {
	if s.cache == nil {
		return
	}
	cacheCtx, cancel := detachedSideEffectContext(ctx)
	defer cancel()

	ids, err := s.products.ListIDsByCategory(cacheCtx, categoryID)
	if err != nil {
		logger.L().Warn("查询分类下商品失败，跳过缓存失效",
			zap.Uint64("category_id", categoryID), zap.Error(err))
		return
	}

	keys := make([]string, 0, len(ids))
	for _, id := range ids {
		keys = append(keys, s.cache.ProductKey(id))
	}
	if err := s.cache.DeleteMany(cacheCtx, keys); err != nil && !errors.Is(err, cache.ErrCircuitOpen) {
		logger.L().Warn("失效分类下商品缓存失败",
			zap.Uint64("category_id", categoryID), zap.Int("count", len(keys)), zap.Error(err))
	}
}
