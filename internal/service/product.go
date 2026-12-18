package service

import (
	"context"
	"errors"
	mrand "math/rand"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"

	"mall/internal/dto"
	"mall/internal/model"
	"mall/internal/repository"
	"mall/pkg/cache"
	"mall/pkg/database"
	"mall/pkg/errs"
	"mall/pkg/logger"
	"mall/pkg/stock"
	"mall/pkg/utils"
)

// 后台刷新失败后的指数退避：
//
//	第 n 次连续失败后等待 min(base * 2^(n-1), max)，再叠加 50% 抖动。
//	数据库慢/挂时重试频率逐级下降，而不是按请求速率（或固定间隔）反复回源。
const (
	refreshBackoffBase   = time.Second
	refreshBackoffMax    = 30 * time.Second
	refreshBackoffMaxExp = 5 // 2^5 = 32s，已超过上限，再翻倍没有意义
)

// refreshState 某个 key 的连续刷新失败状态。
type refreshState struct {
	failures int
	nextAt   time.Time
}

// CacheStatus 表示本次商品详情的缓存状态，用于 X-Cache 响应头。
type CacheStatus string

const (
	CacheMiss  CacheStatus = "MISS"  // 未命中，本次同步回源数据库
	CacheHit   CacheStatus = "HIT"   // 命中且未逻辑过期
	CacheStale CacheStatus = "STALE" // 命中但已逻辑过期，返回旧值并触发异步刷新
)

// cachedProduct 缓存读取结果：hit 表示来自缓存，null 表示空值标记，stale 表示逻辑过期。
type cachedProduct struct {
	product *model.Product
	hit     bool
	null    bool
	stale   bool
}

// ProductService 商品业务规则。
type ProductService struct {
	db         *gorm.DB
	products   repository.ProductRepository
	skus       repository.SKURepository
	categories repository.CategoryRepository
	cache      *cache.Client
	// 库存闸门：管理端改库存后要把权威值同步过去；nil 表示未启用
	gate  *stock.Gate
	group singleflight.Group

	// 刷新失败退避：key → 连续失败状态
	refreshMu    sync.Mutex
	refreshRetry map[string]*refreshState
}

func NewProductService(
	db *gorm.DB,
	products repository.ProductRepository,
	skus repository.SKURepository,
	categories repository.CategoryRepository,
	cacheClient *cache.Client,
	gate *stock.Gate,
) *ProductService {
	return &ProductService{
		db:           db,
		products:     products,
		skus:         skus,
		categories:   categories,
		cache:        cacheClient,
		gate:         gate,
		refreshRetry: make(map[string]*refreshState),
	}
}

// Create 创建商品：校验分类 → 构建 SKU → 落库（默认下架）。
// 不传 skus 时用 price/stock 生成 DEFAULT 默认 SKU，兼容老客户端。
func (s *ProductService) Create(ctx context.Context, req dto.CreateProductReq) (*model.Product, error) {
	if err := s.checkCategory(ctx, req.CategoryID); err != nil {
		return nil, err
	}

	skuModels, err := buildCreateSKUModels(req.SKUs, req.Price, req.Stock)
	if err != nil {
		return nil, err
	}
	summary := summarizeSKUs(skuModels)
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, errs.New(errs.CodeInvalidParam, "商品名称不能为空")
	}

	product := &model.Product{
		CategoryID:  req.CategoryID,
		Name:        name,
		Description: req.Description,
		Price:       summary.Price,
		Stock:       summary.Stock,
		LockedStock: summary.LockedStock,
		Sales:       summary.Sales,
		CoverURL:    req.CoverURL,
		Status:      model.ProductStatusOffShelf,
	}
	if err := database.Tx(ctx, s.db, func(txCtx context.Context) error {
		if err := s.products.Create(txCtx, product); err != nil {
			return errs.Wrap(err, errs.CodeInternal, "创建商品失败")
		}
		for i := range skuModels {
			skuModels[i].ProductID = product.ID
			if err := s.skus.Create(txCtx, &skuModels[i]); err != nil {
				return errs.Wrap(err, errs.CodeInternal, "创建 SKU 失败")
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	product.SKUs = skuModels

	// 新商品默认下架，闸门 key 直接清掉；上架时再写入
	s.syncGate(ctx, product)
	return product, nil
}

// Get 商品详情。三条读取路径：
//
//  1. 命中且未逻辑过期 → 直接返回（HIT）
//  2. 命中但已逻辑过期 → 返回旧值（STALE），后台异步刷新，不阻塞请求
//  3. 未命中（首次访问 / 写操作刚删除缓存）→ singleflight + Redis 分布式锁 同步回源（MISS）
//
// 第二个返回值是缓存状态，供 X-Cache 响应头使用。
func (s *ProductService) Get(ctx context.Context, id uint64) (*model.Product, CacheStatus, error) {
	if s.cache == nil {
		product, err := s.queryProduct(ctx, id)
		return product, CacheMiss, err
	}

	key := s.cache.ProductKey(id)
	if result, ok := s.readCache(ctx, key); ok {
		if result.stale {
			// 逻辑过期：先把旧值返回给用户，刷新在后台进行
			s.refreshAsync(key, id)
		}
		return unwrapCached(result)
	}

	value, err, _ := s.group.Do(key, func() (any, error) {
		// 双检：进入 singleflight 前可能已有同进程的 goroutine 回源完成
		if result, ok := s.readCache(ctx, key); ok {
			return result, nil
		}

		lockKey := s.cache.LockKey(key)
		token := cache.NewLockToken()

		locked, lockErr := s.cache.TryLock(ctx, lockKey, token)
		if lockErr != nil && !errors.Is(lockErr, cache.ErrCircuitOpen) {
			logger.L().Warn("获取分布式锁失败，直接回源", zap.String("key", lockKey), zap.Error(lockErr))
		}

		// 熔断中：不做锁等待，直接回源
		if errors.Is(lockErr, cache.ErrCircuitOpen) {
			product, err := s.queryProduct(ctx, id)
			if err != nil {
				return nil, err
			}
			return cachedProduct{product: product}, nil
		}

		if lockErr == nil && locked {
			defer func() {
				unlockCtx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				if err := s.cache.Unlock(unlockCtx, lockKey, token); err != nil {
					logger.L().Warn("释放分布式锁失败", zap.String("key", lockKey), zap.Error(err))
				}
			}()

			// 拿到锁后再检一次：可能别的实例刚把缓存写好
			if result, ok := s.readCache(ctx, key); ok {
				return result, nil
			}

			product, err := s.queryProduct(ctx, id)
			if err != nil {
				if be, ok := errs.As(err); ok && be.Code == errs.CodeProductNotFound {
					if setErr := s.cache.SetNull(ctx, key); setErr != nil {
						logger.L().Warn("写入空值缓存失败", zap.Error(setErr))
					}
				}
				return nil, err
			}

			if setErr := s.cache.SetProduct(ctx, key, product); setErr != nil {
				logger.L().Warn("写入商品缓存失败", zap.Error(setErr))
			}
			return cachedProduct{product: product}, nil
		}

		// 没抢到锁：说明别的实例正在回源，短暂等待缓存被填充
		for attempt := 0; attempt < 5; attempt++ {
			time.Sleep(50 * time.Millisecond)
			if result, ok := s.readCache(ctx, key); ok {
				return result, nil
			}
		}

		// 兜底：宁可多查一次库，也不让请求一直等
		product, err := s.queryProduct(ctx, id)
		if err != nil {
			return nil, err
		}
		return cachedProduct{product: product}, nil
	})

	if err != nil {
		if be, ok := errs.As(err); ok {
			return nil, CacheMiss, be
		}
		return nil, CacheMiss, errs.Wrap(err, errs.CodeInternal, "查询商品失败")
	}

	result, ok := value.(cachedProduct)
	if !ok {
		return nil, CacheMiss, errs.New(errs.CodeInternal, "")
	}
	return unwrapCached(result)
}

// Update 更新商品，只覆盖显式传入的字段。
//
// skus 传入时以 SKU 列表为准（旧 price/stock 字段忽略）；不传 skus 时，
// 旧 price/stock 只允许更新「恰好一个启用 SKU」的商品，多 SKU 必须走 skus。
func (s *ProductService) Update(ctx context.Context, id uint64, req dto.UpdateProductReq) error {
	if _, _, err := s.Get(ctx, id); err != nil {
		return err
	}

	fields := make(map[string]any, 8)
	if req.CategoryID != nil {
		if err := s.checkCategory(ctx, *req.CategoryID); err != nil {
			return err
		}
		fields["category_id"] = *req.CategoryID
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			return errs.New(errs.CodeInvalidParam, "商品名称不能为空")
		}
		fields["name"] = name
	}
	if req.Description != nil {
		fields["description"] = *req.Description
	}
	if req.CoverURL != nil {
		fields["cover_url"] = *req.CoverURL
	}

	skuWork := req.SKUs != nil || req.Price != nil || req.Stock != nil
	if req.SKUs != nil && len(*req.SKUs) == 0 {
		return errs.New(errs.CodeInvalidParam, "skus 不能为空数组")
	}

	var legacyPrice int64
	if req.SKUs == nil && req.Price != nil {
		price, err := utils.ParsePriceYuan(*req.Price)
		if err != nil {
			return errs.Wrap(err, errs.CodePriceInvalid, "")
		}
		legacyPrice = price
	}
	if len(fields) == 0 && !skuWork {
		return nil
	}

	err := database.Tx(ctx, s.db, func(txCtx context.Context) error {
		if _, err := s.products.LockByID(txCtx, id); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errs.New(errs.CodeProductNotFound, "")
			}
			return errs.Wrap(err, errs.CodeInternal, "锁定商品失败")
		}

		if skuWork {
			current, err := s.skus.ListByProductIDForUpdate(txCtx, id)
			if err != nil {
				return errs.Wrap(err, errs.CodeInternal, "查询 SKU 失败")
			}

			var final []model.ProductSKU
			if req.SKUs != nil {
				final, err = buildUpdatedSKUs(current, *req.SKUs)
			} else {
				final, err = applyLegacySKUUpdate(current, req.Price != nil, legacyPrice, req.Stock)
			}
			if err != nil {
				return err
			}
			if err := persistSKUs(txCtx, s.skus, id, final); err != nil {
				return err
			}

			summary := summarizeSKUs(final)
			fields["price"] = summary.Price
			fields["stock"] = summary.Stock
			fields["locked_stock"] = summary.LockedStock
			fields["sales"] = summary.Sales
		}

		if len(fields) > 0 {
			if err := s.products.Update(txCtx, id, fields); err != nil {
				return errs.Wrap(err, errs.CodeInternal, "更新商品失败")
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	s.invalidate(ctx, id)

	if skuWork {
		// 库存是「覆盖」语义：Redis 可能短暂小于新值（少卖窗口），由对账收敛
		if updated, err := s.queryProduct(ctx, id); err != nil {
			logger.L().Warn("同步库存闸门前查询商品失败", zap.Uint64("product_id", id), zap.Error(err))
		} else {
			s.syncGate(ctx, updated)
		}
	}
	return nil
}

// UpdateStatus 上下架：上架前要求有库存。
func (s *ProductService) UpdateStatus(ctx context.Context, id uint64, status int8) error {
	product, _, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if status == model.ProductStatusOnShelf && product.Stock <= 0 {
		return errs.New(errs.CodeStockInvalid, "库存为 0，无法上架")
	}
	if err := s.products.Update(ctx, id, map[string]any{"status": status}); err != nil {
		return errs.Wrap(err, errs.CodeInternal, "更新商品状态失败")
	}

	s.invalidate(ctx, id)
	// 下架必须删 key：否则 Redis 里还有可用量，闸门会让请求通过（MySQL 再拒）
	product.Status = status
	s.syncGate(ctx, product)
	return nil
}

// Delete 软删除商品。
func (s *ProductService) Delete(ctx context.Context, id uint64) error {
	product, _, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := s.products.Delete(ctx, id); err != nil {
		return errs.Wrap(err, errs.CodeInternal, "删除商品失败")
	}

	s.invalidate(ctx, id)
	if s.gate != nil {
		for i := range product.SKUs {
			if err := s.gate.Drop(ctx, product.SKUs[i].ID); err != nil {
				logger.L().Warn("删除库存闸门 key 失败，等待对账收敛",
					zap.Uint64("product_id", id),
					zap.Uint64("sku_id", product.SKUs[i].ID), zap.Error(err))
			}
		}
	}
	return nil
}

// listPayload 列表缓存的载荷：数据和总数一起缓存，命中时不必再查一次 count。
type listPayload struct {
	Items []model.Product `json:"items"`
	Total int64           `json:"total"`
}

// List 商品列表（带缓存）。
//
// 列表的过滤组合太多，没法像详情那样逐个删 key，所以用「版本号」失效：
// 写操作让 mall:ver:product:list 自增，而 key 里带版本号，
// 旧 key 立刻不可达，并随 TTL 自然回收。
//
// 库存/销量变化（下单、取消）不递增版本号：列表最多陈旧 list_ttl（默认 30s），
// 下单仍以数据库的原子扣减为准。这是有意为之的取舍，避免每笔订单都清空列表缓存。
func (s *ProductService) List(ctx context.Context, req dto.ProductListReq) ([]model.Product, int64, CacheStatus, error) {
	page := dto.PageReq{Page: req.Page, Size: req.Size}
	page.Normalize()

	minPrice, err := optionalPrice(req.MinPrice)
	if err != nil {
		return nil, 0, CacheMiss, err
	}
	maxPrice, err := optionalPrice(req.MaxPrice)
	if err != nil {
		return nil, 0, CacheMiss, err
	}
	if minPrice != nil && maxPrice != nil && *minPrice > *maxPrice {
		return nil, 0, CacheMiss, errs.New(errs.CodeInvalidParam, "最低价不能大于最高价")
	}

	// 按父分类筛选时把子孙分类一起查出来：运营视角「点大类看全部商品」
	categoryIDs, err := s.descendantCategoryIDs(ctx, req.CategoryID)
	if err != nil {
		return nil, 0, CacheMiss, err
	}

	onShelf := model.ProductStatusOnShelf
	filter := repository.ProductFilter{
		Offset:      page.Offset(),
		Limit:       page.Size,
		Keyword:     strings.TrimSpace(req.Keyword),
		CategoryID:  req.CategoryID,
		CategoryIDs: categoryIDs,
		MinPrice:    minPrice,
		MaxPrice:    maxPrice,
		Status:      &onShelf,
		OrderBy:     orderBy(req.Sort, req.Order),
	}

	// 唯一会查库的路径
	load := func(ctx context.Context) (listPayload, error) {
		list, total, err := s.products.List(ctx, filter)
		if err != nil {
			return listPayload{}, errs.Wrap(err, errs.CodeInternal, "查询商品列表失败")
		}
		return listPayload{Items: list, Total: total}, nil
	}

	if s.cache == nil {
		payload, err := load(ctx)
		return payload.Items, payload.Total, CacheMiss, err
	}

	key, err := s.listKey(ctx, page, filter)
	if err != nil {
		// 版本号读不到（Redis 异常）：直接回源，不影响功能
		payload, loadErr := load(ctx)
		return payload.Items, payload.Total, CacheMiss, loadErr
	}

	var cached listPayload
	if found, _, _, err := s.cache.GetJSON(ctx, key, &cached); err == nil && found {
		return cached.Items, cached.Total, CacheHit, nil
	}

	value, err, _ := s.group.Do(key, func() (any, error) {
		// 双检：等锁期间同进程的其他 goroutine 可能已经回源完成
		var again listPayload
		if found, _, _, err := s.cache.GetJSON(ctx, key, &again); err == nil && found {
			return again, nil
		}

		payload, err := load(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.cache.SetJSON(ctx, key, payload, s.cache.ListTTL()); err != nil && !errors.Is(err, cache.ErrCircuitOpen) {
			logger.L().Warn("商品列表回写缓存失败", zap.String("key", key), zap.Error(err))
		}
		return payload, nil
	})
	if err != nil {
		return nil, 0, CacheMiss, err
	}

	payload, ok := value.(listPayload)
	if !ok {
		return nil, 0, CacheMiss, errs.New(errs.CodeInternal, "商品列表缓存异常")
	}
	return payload.Items, payload.Total, CacheMiss, nil
}

// AdminList 管理端商品列表：直接查库，不读商品列表缓存，保证上下架与库存立即可见。
// 状态为空时同时返回上架与下架商品，这是公开列表做不到的。
func (s *ProductService) AdminList(ctx context.Context, req dto.AdminProductListReq) ([]model.Product, int64, error) {
	page := dto.PageReq{Page: req.Page, Size: req.Size}
	page.Normalize()

	minPrice, err := optionalPrice(req.MinPrice)
	if err != nil {
		return nil, 0, err
	}
	maxPrice, err := optionalPrice(req.MaxPrice)
	if err != nil {
		return nil, 0, err
	}
	if minPrice != nil && maxPrice != nil && *minPrice > *maxPrice {
		return nil, 0, errs.New(errs.CodeInvalidParam, "最低价不能大于最高价")
	}

	categoryIDs, err := s.descendantCategoryIDs(ctx, req.CategoryID)
	if err != nil {
		return nil, 0, err
	}

	filter := repository.ProductFilter{
		Offset:      page.Offset(),
		Limit:       page.Size,
		Keyword:     strings.TrimSpace(req.Keyword),
		CategoryID:  req.CategoryID,
		CategoryIDs: categoryIDs,
		MinPrice:    minPrice,
		MaxPrice:    maxPrice,
		Status:      req.Status,
		OrderBy:     orderBy(req.Sort, req.Order),
		WithSKUs:    true,
	}

	list, total, err := s.products.List(ctx, filter)
	if err != nil {
		return nil, 0, errs.Wrap(err, errs.CodeInternal, "查询商品列表失败")
	}
	return list, total, nil
}

// descendantCategoryIDs 返回 rootID 及其全部子孙分类 id；rootID=0 表示不按分类筛选。
//
// 分类量小（几十条）且读多写少，直接全量取出来在内存里展开比递归 CTE 更简单，
// 也不用担心 MySQL 版本/递归深度。结果按 id 排序，保证缓存的 key 稳定。
func (s *ProductService) descendantCategoryIDs(ctx context.Context, rootID uint64) ([]uint64, error) {
	if rootID == 0 {
		return nil, nil
	}
	all, err := s.categories.List(ctx)
	if err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "查询分类列表失败")
	}
	return expandCategoryIDs(all, rootID), nil
}

// expandCategoryIDs 从全量分类里展开 rootID 的整棵子树（含自身），按 id 升序。
// 单独拆出来是为了能脱离数据库做单测。
func expandCategoryIDs(all []model.Category, rootID uint64) []uint64 {
	children := make(map[uint64][]uint64, len(all))
	for i := range all {
		children[all[i].ParentID] = append(children[all[i].ParentID], all[i].ID)
	}

	ids := make([]uint64, 0, 8)
	seen := make(map[uint64]bool, 8)
	queue := []uint64{rootID}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if seen[current] {
			continue
		}
		seen[current] = true
		ids = append(ids, current)
		queue = append(queue, children[current]...)
	}

	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// listKey 列表缓存 key：当前版本号 + 查询条件哈希。
// 用规范化后的 page/filter 拼条件，保证 page=0 和 page=1 命中同一个 key。
func (s *ProductService) listKey(ctx context.Context, page dto.PageReq, filter repository.ProductFilter) (string, error) {
	version, err := s.cache.Version(ctx, "product:list")
	if err != nil {
		return "", err
	}

	params := strings.Join([]string{
		strconv.Itoa(page.Page),
		strconv.Itoa(page.Size),
		categoryKeyParam(filter),
		filter.Keyword,
		optionalInt64String(filter.MinPrice),
		optionalInt64String(filter.MaxPrice),
		filter.OrderBy,
	}, "|")

	return s.cache.ProductListKey(version, params), nil
}

// categoryKeyParam 缓存 key 里的分类维度：父分类展开后 id 集合变了（比如分类树调整），
// key 也跟着变，旧缓存自动不可达，不需要额外失效逻辑。
func categoryKeyParam(filter repository.ProductFilter) string {
	if len(filter.CategoryIDs) == 0 {
		return strconv.FormatUint(filter.CategoryID, 10)
	}
	parts := make([]string, 0, len(filter.CategoryIDs))
	for _, id := range filter.CategoryIDs {
		parts = append(parts, strconv.FormatUint(id, 10))
	}
	return strings.Join(parts, ",")
}

func optionalInt64String(v *int64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatInt(*v, 10)
}

func (s *ProductService) queryProduct(ctx context.Context, id uint64) (*model.Product, error) {
	product, err := s.products.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.New(errs.CodeProductNotFound, "")
		}
		return nil, errs.Wrap(err, errs.CodeInternal, "查询商品失败")
	}
	return product, nil
}

// readCache 读缓存，失败按未命中处理（降级）。
func (s *ProductService) readCache(ctx context.Context, key string) (cachedProduct, bool) {
	var product model.Product
	found, isNull, stale, err := s.cache.GetJSON(ctx, key, &product)
	if err != nil {
		if !errors.Is(err, cache.ErrCircuitOpen) {
			logger.L().Warn("读取商品缓存失败", zap.String("key", key), zap.Error(err))
		}
		return cachedProduct{}, false
	}
	if !found {
		return cachedProduct{}, false
	}
	if isNull {
		return cachedProduct{null: true, hit: true}, true
	}
	// 旧版本缓存只有商品字段、没有 skus：按未命中处理，避免 C 端拿到无法选规格的详情。
	if len(product.SKUs) == 0 {
		return cachedProduct{}, false
	}
	return cachedProduct{product: &product, hit: true, stale: stale}, true
}

func unwrapCached(result cachedProduct) (*model.Product, CacheStatus, error) {
	if result.null {
		return nil, CacheHit, errs.New(errs.CodeProductNotFound, "")
	}
	switch {
	case result.stale:
		return result.product, CacheStale, nil
	case result.hit:
		return result.product, CacheHit, nil
	default:
		return result.product, CacheMiss, nil
	}
}

// RefreshTimeoutFor 后台刷新的超时 = 锁租期的 2/3。
// 留出 1/3 给「查库 + 写缓存 + 释放锁」，保证刷新在锁过期前结束；
// 绑定同一个参数计算，避免只调 lock_ttl 就打破这个约束。
func RefreshTimeoutFor(lockTTL time.Duration) time.Duration {
	if lockTTL <= 0 {
		return time.Second
	}
	timeout := lockTTL * 2 / 3
	if timeout <= 0 {
		timeout = time.Second
	}
	return timeout
}

// refreshAsync 逻辑过期后的异步刷新：
//   - 指数退避：连续失败时重试间隔翻倍（1s→2s→4s…封顶 30s + 抖动），避免持续打库；
//   - DoChan 去重：同一 key 只有一次刷新在跑，重复请求不会堆出 goroutine；
//   - Redis 锁：多实例下也只有一个实例真正回源；
//   - 锁内双检：抢锁期间别人可能已经刷新完；
//   - 独立的 context：请求结束后刷新仍能继续，不会被取消。
func (s *ProductService) refreshAsync(key string, id uint64) {
	if !s.allowRefresh(key) {
		return
	}

	s.group.DoChan(key+":refresh", func() (any, error) {
		// 超时绑定锁租期：锁 5s / 刷新 3.33s，刷新一定在锁过期前结束，
		// 否则数据库最慢的时候恰好失去互斥，多个实例同时回源。
		ctx, cancel := context.WithTimeout(context.Background(), RefreshTimeoutFor(s.cache.LockTTL()))
		defer cancel()

		lockKey := s.cache.LockKey(key)
		token := cache.NewLockToken()
		locked, err := s.cache.TryLock(ctx, lockKey, token)
		if err != nil || !locked {
			return nil, nil
		}
		defer func() {
			unlockCtx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_ = s.cache.Unlock(unlockCtx, lockKey, token)
		}()

		// 双检：抢锁期间可能已被别的实例刷新
		if result, ok := s.readCache(ctx, key); ok && !result.stale {
			return nil, nil
		}

		product, err := s.queryProduct(ctx, id)
		if err != nil {
			if be, ok := errs.As(err); ok && be.Code == errs.CodeProductNotFound {
				// 商品已不存在：清掉旧缓存，没必要退避
				_ = s.cache.Delete(ctx, key)
				return nil, nil
			}

			// 指数退避 + 留痕：数据库抖动时重试间隔逐次翻倍，而不是按请求速率回源
			delay, failures := s.markRefreshFailed(key)
			logger.L().Warn("商品缓存刷新失败，进入指数退避",
				zap.String("key", key),
				zap.Uint64("product_id", id),
				zap.Int("consecutive_failures", failures),
				zap.Duration("next_retry_in", delay),
				zap.Error(err),
			)
			return nil, nil
		}

		if err := s.cache.SetProduct(ctx, key, product); err != nil {
			logger.L().Warn("商品缓存回写失败",
				zap.String("key", key), zap.Uint64("product_id", id), zap.Error(err))
		}
		s.clearRefreshFailed(key)
		return nil, nil
	})
}

// allowRefresh 判断当前是否允许触发刷新（退避期内返回 false）。
// 注意：到期后不删除状态，连续失败计数要保留才能逐次翻倍；
// 只有刷新成功或商品已删除时才清除。
func (s *ProductService) allowRefresh(key string) bool {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()

	st, ok := s.refreshRetry[key]
	if !ok {
		return true
	}
	return !time.Now().Before(st.nextAt)
}

// markRefreshFailed 记一次失败，返回本次退避时长和连续失败次数。
func (s *ProductService) markRefreshFailed(key string) (time.Duration, int) {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()

	st, ok := s.refreshRetry[key]
	if !ok {
		st = &refreshState{}
		s.refreshRetry[key] = st
	}
	st.failures++

	delay := refreshBucket(st.failures)
	st.nextAt = time.Now().Add(delay)
	return delay, st.failures
}

// refreshBucket 第 n 次连续失败的退避时长：
//
//	min(base*2^(n-1), max) 再叠加 50% 抖动（equal jitter）。
//	用「一半固定 + 一半随机」而不是全随机：保证最低间隔，
//	避免抖动到接近 0 又退化成高频重试。
func refreshBucket(n int) time.Duration {
	exp := n - 1
	if exp < 0 {
		exp = 0
	}
	if exp > refreshBackoffMaxExp {
		exp = refreshBackoffMaxExp
	}

	delay := refreshBackoffBase << uint(exp)
	if delay > refreshBackoffMax {
		delay = refreshBackoffMax
	}

	half := delay / 2
	return half + time.Duration(mrand.Int63n(int64(half)+1))
}

func (s *ProductService) clearRefreshFailed(key string) {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()
	delete(s.refreshRetry, key)
}

// invalidate 写操作后删除缓存（而不是更新缓存），让下一次读自然回源。
func (s *ProductService) invalidate(ctx context.Context, id uint64) {
	if s.cache == nil {
		return
	}
	cacheCtx, cancel := detachedSideEffectContext(ctx)
	defer cancel()

	if err := s.cache.Delete(cacheCtx, s.cache.ProductKey(id)); err != nil && !errors.Is(err, cache.ErrCircuitOpen) {
		logger.L().Warn("删除商品缓存失败", zap.Uint64("product_id", id), zap.Error(err))
	}

	// 列表缓存无法按条件逐个删除：递增版本号，让所有旧列表 key 立刻失效
	if err := s.cache.BumpVersion(cacheCtx, "product:list"); err != nil && !errors.Is(err, cache.ErrCircuitOpen) {
		logger.L().Warn("递增商品列表版本号失败", zap.Uint64("product_id", id), zap.Error(err))
	}
}

// syncGate 把 MySQL 的权威 SKU 库存同步到 Redis 准入闸门（覆盖语义）。
//
// 商品下架或 SKU 停用时必须删 key，否则 Redis 还有可用量，闸门会先放行、MySQL 再拒。
// 已知取舍：管理端改库存是「直接覆盖」，如果在 Redis SET 成功前有请求进来，
// 闸门会按旧值（偏小）拒绝，形成毫秒级少卖窗口；SET 失败则一直偏小，
// 直到对账任务把 MySQL 值写回。方向永远是少卖，不会超卖。
func (s *ProductService) syncGate(ctx context.Context, product *model.Product) {
	if s.gate == nil || product == nil {
		return
	}
	for i := range product.SKUs {
		sku := &product.SKUs[i]
		var err error
		if product.Status == model.ProductStatusOnShelf && sku.Status == model.SKUStatusEnabled {
			err = s.gate.Sync(ctx, sku.ID, int64(sku.Stock))
		} else {
			err = s.gate.Drop(ctx, sku.ID)
		}
		if err != nil {
			logger.L().Warn("同步库存闸门失败，等待对账收敛",
				zap.Uint64("product_id", product.ID), zap.Uint64("sku_id", sku.ID), zap.Error(err))
		}
	}
}

func (s *ProductService) checkCategory(ctx context.Context, categoryID uint64) error {
	category, err := s.categories.GetByID(ctx, categoryID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.New(errs.CodeCategoryNotFound, "")
		}
		return errs.Wrap(err, errs.CodeInternal, "查询分类失败")
	}
	if category.Status != model.CategoryStatusEnabled {
		return errs.New(errs.CodeInvalidParam, "分类已停用")
	}
	return nil
}

func optionalPrice(raw string) (*int64, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	value, err := utils.ParsePriceYuan(raw)
	if err != nil {
		return nil, errs.Wrap(err, errs.CodePriceInvalid, "")
	}
	return &value, nil
}

// orderBy 只允许白名单字段，杜绝 ORDER BY 注入。
func orderBy(sortField, order string) string {
	column := "created_at"
	switch sortField {
	case "price":
		column = "price"
	case "sales":
		column = "sales"
	}

	direction := "DESC"
	if strings.EqualFold(order, "asc") {
		direction = "ASC"
	}
	return column + " " + direction
}
