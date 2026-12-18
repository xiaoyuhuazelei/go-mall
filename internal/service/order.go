package service

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"mall/internal/dto"
	"mall/internal/model"
	"mall/internal/repository"
	"mall/pkg/cache"
	"mall/pkg/database"
	"mall/pkg/errs"
	"mall/pkg/idem"
	"mall/pkg/logger"
	"mall/pkg/metrics"
	"mall/pkg/mq"
	"mall/pkg/stock"
	"mall/pkg/utils"
)

// errOrderStateChanged 订单在扫描与取消之间被支付或取消，跳过即可（并发下的正常现象）。
var errOrderStateChanged = errors.New("订单状态已变化")

// OrderService 订单业务规则，下单与取消都在事务内完成。
type OrderService struct {
	db        *gorm.DB
	orders    repository.OrderRepository
	carts     repository.CartRepository
	products  repository.ProductRepository
	skus      repository.SKURepository
	addresses repository.AddressRepository
	coupons   repository.CouponRepository
	cache     *cache.Client
	// 库存闸门：Redis 原子占位，只做削峰；nil 表示未启用
	gate *stock.Gate

	// 延迟消息：下单成功后投递，消费端触发超时取消；不可用时由扫表兜底
	mq        mq.Producer
	delay     time.Duration // 延迟时长，等于待支付超时
	mqHealthy atomic.Bool   // 最近一次投递是否成功，扫表据此调整频率
	// consumerHealthy 消费端是否已成功启动。只有生产端健康、消费端也在线，才按正常频率扫表。
	consumerHealthy atomic.Bool

	// 指标（可为 nil，关闭时所有调用都是空操作）
	metrics *metrics.Metrics

	// 幂等键去重：Redis 快速拦截，MySQL 唯一索引兜底；nil 表示未启用
	idem *idem.Store
}

// OrderServiceConfig 订单服务的可选依赖，避免构造函数参数爆炸。
type OrderServiceConfig struct {
	Cache   *cache.Client
	MQ      mq.Producer
	Gate    *stock.Gate
	Idem    *idem.Store
	Timeout time.Duration // 待支付超时，同时也是延迟消息的延迟时长
	Metrics *metrics.Metrics
}

func NewOrderService(
	db *gorm.DB,
	orders repository.OrderRepository,
	carts repository.CartRepository,
	products repository.ProductRepository,
	skus repository.SKURepository,
	addresses repository.AddressRepository,
	coupons repository.CouponRepository,
	cfg OrderServiceConfig,
) *OrderService {
	s := &OrderService{
		db:        db,
		orders:    orders,
		carts:     carts,
		products:  products,
		skus:      skus,
		addresses: addresses,
		coupons:   coupons,
		cache:     cfg.Cache,
		gate:      cfg.Gate,
		mq:        cfg.MQ,
		delay:     cfg.Timeout,
		metrics:   cfg.Metrics,
		idem:      cfg.Idem,
	}
	s.mqHealthy.Store(cfg.MQ != nil)
	return s
}

// MQHealthy MQ 是否可用（生产端投递正常且消费端已启动）。
// 扫表任务据此在正常兜底频率和降级频率之间切换。
func (s *OrderService) MQHealthy() bool {
	return s.mq != nil && s.mqHealthy.Load() && s.consumerHealthy.Load()
}

// MarkMQConsumerReady 标记延迟消息消费端已启动。
// 消费端启动失败时保持 false，扫表任务会自动切到降级频率。
func (s *OrderService) MarkMQConsumerReady() {
	s.consumerHealthy.Store(true)
}

// publishTimeout 下单成功后投递延迟消息。
// 消息只是“加速器”，投递失败不影响下单结果，只降级由扫表兜底。
func (s *OrderService) publishTimeout(order *model.Order) {
	if s.mq == nil {
		return
	}

	body, err := json.Marshal(map[string]uint64{"order_id": order.ID})
	if err != nil {
		logger.L().Error("序列化订单超时消息失败",
			zap.Uint64("order_id", order.ID), zap.Error(err))
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := s.mq.SendDelay(ctx, mq.Message{Key: order.OrderNo, Body: body}, s.delay); err != nil {
		s.mqHealthy.Store(false)
		s.metrics.MQMessage("produce", "error")
		logger.L().Warn("发送订单超时消息失败，已降级为扫表兜底",
			zap.Uint64("order_id", order.ID), zap.Error(err))
		return
	}
	s.mqHealthy.Store(true)
	s.metrics.MQMessage("produce", "success")
}

// Create 下单入口：带 Idempotency-Key 时先做幂等去重，最后统一记结果指标。
func (s *OrderService) Create(
	ctx context.Context,
	userID uint64,
	req dto.CreateOrderReq,
	idempotencyKey string,
) (*model.Order, error) {
	order, err := s.createIdempotent(ctx, userID, req, idempotencyKey)
	switch {
	case err == nil:
		s.metrics.OrderCreated("success")
	case isStockNotEnough(err):
		s.metrics.OrderCreated("out_of_stock")
	default:
		s.metrics.OrderCreated("error")
	}
	return order, err
}

// createIdempotent 幂等包装：抢锁 → 下单 → 回填订单号；失败释放占位符。
//
// 三个分支：
//   - 抢到锁：正常下单，成功后把占位符换成订单号；
//   - 处理中：上一个同 key 请求还没结束，返回 409 让客户端稍后重试；
//   - 已完成：直接回查并返回同一笔订单（幂等重放）。
//
// Redis 不可用时 fail-open 继续下单，只靠 uk_user_idem 兜底——和闸门同一原则：
// 去重能力可以降级，建单能力不能中断。
func (s *OrderService) createIdempotent(
	ctx context.Context,
	userID uint64,
	req dto.CreateOrderReq,
	key string,
) (*model.Order, error) {
	if key == "" {
		return s.create(ctx, userID, req, "")
	}
	if err := validateIdempotencyKey(key); err != nil {
		return nil, err
	}

	state, token, _, err := s.idem.Begin(ctx, userID, key)
	if err != nil {
		logger.L().Warn("幂等键抢锁失败，降级为唯一索引兜底",
			zap.Uint64("user_id", userID), zap.Error(err))
	} else {
		switch state {
		case idem.StateInFlight:
			return nil, errs.New(errs.CodeRequestInFlight, "")
		case idem.StateDone:
			return s.replayByIdempotencyKey(ctx, userID, key)
		}
	}

	order, err := s.create(ctx, userID, req, key)
	if err == nil {
		if cErr := s.idem.Complete(ctx, userID, key, token, order.OrderNo); cErr != nil {
			logger.L().Warn("幂等键回填失败，依赖唯一索引兜底", zap.Error(cErr))
		}
		return order, nil
	}

	// 唯一索引冲突：同 key 的并发请求已经建单，回查返回同一笔，不能把 1062 抛给用户
	if repository.IsDuplicateKey(err) {
		if existing, qErr := s.replayByIdempotencyKey(ctx, userID, key); qErr == nil {
			// 本请求没抢到锁（token 为空），用无条件写入把结果补上
			_ = s.idem.Remember(context.WithoutCancel(ctx), userID, key, existing.OrderNo)
			return existing, nil
		}
	}
	_ = s.idem.Abort(context.WithoutCancel(ctx), userID, key, token)
	return nil, err
}

// replayByIdempotencyKey 按幂等键回查订单；查不到说明 Redis 记录比库新（清库/回滚），
// 释放占位符让客户端重试，而不是返回一个并不存在的订单。
func (s *OrderService) replayByIdempotencyKey(ctx context.Context, userID uint64, key string) (*model.Order, error) {
	existing, err := s.orders.GetByUserAndIdempotencyKey(ctx, userID, key)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// Redis 说已完成，库里却没有：脏记录，删掉让客户端重试
			_ = s.idem.Forget(context.WithoutCancel(ctx), userID, key)
			return nil, errs.New(errs.CodeRequestInFlight, "")
		}
		return nil, errs.Wrap(err, errs.CodeInternal, "查询幂等订单失败")
	}
	return existing, nil
}

// validateIdempotencyKey 限制长度与字符集：key 会拼进 Redis key 和唯一索引，
// 不做校验等于允许任意字符串落库。
func validateIdempotencyKey(key string) error {
	if len(key) == 0 || len(key) > 64 {
		return errs.New(errs.CodeInvalidParam, "Idempotency-Key 长度必须在 1~64 之间")
	}
	for _, ch := range key {
		switch {
		case ch >= 'a' && ch <= 'z', ch >= 'A' && ch <= 'Z', ch >= '0' && ch <= '9', ch == '-', ch == '_':
		default:
			return errs.New(errs.CodeInvalidParam, "Idempotency-Key 只能包含字母、数字、- 和 _")
		}
	}
	return nil
}

// isStockNotEnough 区分「明确的库存不足」和「其它失败」：
// 前者是正常业务结果（40004），后者才值得告警。
func isStockNotEnough(err error) bool {
	if be, ok := errs.As(err); ok && be.Code == errs.CodeStockNotEnough {
		return true
	}
	return false
}

// resolveReceiver 解析下单收货信息：
//   - 传了 address_id：按当前用户读取地址并生成快照，忽略请求里的 receiver_*；
//   - 没传：沿用旧的三个收货字段，缺任何一项返回参数错误（保持老客户端兼容）。
func (s *OrderService) resolveReceiver(ctx context.Context, userID uint64, req *dto.CreateOrderReq) error {
	if req.AddressID != nil {
		address, err := s.addresses.GetByUserAndID(ctx, userID, *req.AddressID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errs.New(errs.CodeAddressNotFound, "")
			}
			return errs.Wrap(err, errs.CodeInternal, "查询收货地址失败")
		}
		req.ReceiverName = address.ReceiverName
		req.ReceiverPhone = address.ReceiverPhone
		req.ReceiverAddress = address.FullAddress()
		return nil
	}
	if strings.TrimSpace(req.ReceiverName) == "" ||
		strings.TrimSpace(req.ReceiverPhone) == "" ||
		strings.TrimSpace(req.ReceiverAddress) == "" {
		return errs.New(errs.CodeInvalidParam, "请填写收货信息或选择收货地址")
	}
	return nil
}

// appliedCoupon 下单时确定使用的优惠券快照。
type appliedCoupon struct {
	id       uint64
	title    string
	discount int64
}

// resolveCoupon 校验用户券并计算优惠：
//   - 必须属于当前用户、未使用、在有效期内，且订单商品小计达到门槛；
//   - 停发只影响领取，不影响已领取的券使用；
//   - 优惠不超过商品小计（管理端已要求门槛 > 优惠金额，这里是防御性兜底）。
//
// 真正把券标记为已使用是在订单插入之后，由同一事务内的 CAS UPDATE 完成。
func (s *OrderService) resolveCoupon(
	ctx context.Context,
	userID uint64,
	userCouponID *uint64,
	subtotal int64,
	now time.Time,
) (*appliedCoupon, error) {
	if userCouponID == nil {
		return nil, nil
	}

	userCoupon, err := s.coupons.GetUserCoupon(ctx, userID, *userCouponID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.New(errs.CodeCouponNotFound, "")
		}
		return nil, errs.Wrap(err, errs.CodeInternal, "查询优惠券失败")
	}
	if userCoupon.Status != model.UserCouponStatusUnused {
		return nil, errs.New(errs.CodeCouponUnavailable, "优惠券已使用")
	}
	if userCoupon.Coupon == nil {
		return nil, errs.New(errs.CodeCouponNotFound, "")
	}
	if now.Before(userCoupon.Coupon.StartAt) {
		return nil, errs.New(errs.CodeCouponUnavailable, "优惠券尚未开始使用")
	}
	if now.After(userCoupon.Coupon.EndAt) {
		return nil, errs.New(errs.CodeCouponUnavailable, "优惠券已过期")
	}
	if subtotal < userCoupon.Coupon.MinOrderAmount {
		return nil, errs.New(errs.CodeCouponNotApplicable, "")
	}

	discount := userCoupon.Coupon.Amount
	if discount > subtotal {
		discount = subtotal
	}
	return &appliedCoupon{
		id:       userCoupon.ID,
		title:    userCoupon.Coupon.Title,
		discount: discount,
	}, nil
}

// create 实际下单流程：
//  1. 解析收货信息（地址快照或请求字段）
//  2. 对本次结算的购物车项加锁并校验归属，防止同一购物车项被并发重复消费
//  3. 先按 product_id 锁商品行，再按 sku_id 锁 SKU 行，固定加锁顺序避免死锁
//  4. 用 SKU 当前价格计算总额，不信任客户端
//  5. 写订单与明细快照（保存 sku 编码/规格），维护商品聚合库存，删除已下单购物车项
func (s *OrderService) create(
	ctx context.Context,
	userID uint64,
	req dto.CreateOrderReq,
	idempotencyKey string,
) (*model.Order, error) {
	if err := s.resolveReceiver(ctx, userID, &req); err != nil {
		return nil, err
	}

	var (
		created    *model.Order
		productIDs []uint64
	)

	// 订单号提前生成：Redis 占用令牌时要用它做 reserve key。
	orderNo, err := generateOrderNo()
	if err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "生成订单号失败")
	}

	// 闸门放在事务外，用购物车快照先占位，避免 Redis 调用占住数据库事务窗口。
	// 返回 false 表示 Redis 明确判定库存不足；任何异常都是放行，交回 MySQL 裁决。
	stockItems, ok := s.acquireStock(ctx, orderNo, userID, req.CartItemIDs)
	if !ok {
		return nil, errs.New(errs.CodeStockNotEnough, "")
	}

	err = database.Tx(ctx, s.db, func(txCtx context.Context) error {
		// 锁住本次结算的购物车行：同一购物车项只能被一笔订单消费，同时阻止并发修改数量。
		items, err := s.carts.ListByIDsAndUserForUpdate(txCtx, userID, req.CartItemIDs)
		if err != nil {
			return errs.Wrap(err, errs.CodeInternal, "查询购物车失败")
		}
		if len(items) == 0 {
			return errs.New(errs.CodeCartEmpty, "")
		}
		if len(items) != len(uniqueIDs(req.CartItemIDs)) {
			return errs.New(errs.CodeCartItemNotFound, "")
		}

		sort.Slice(items, func(i, j int) bool {
			return items[i].SKUID < items[j].SKUID
		})

		productIDs = uniqueCartProductIDs(items)
		lockedProducts, err := s.products.LockByIDs(txCtx, productIDs)
		if err != nil {
			return errs.Wrap(err, errs.CodeInternal, "锁定商品失败")
		}
		if len(lockedProducts) != len(productIDs) {
			return errs.New(errs.CodeProductNotFound, "")
		}
		productByID := make(map[uint64]model.Product, len(lockedProducts))
		for i := range lockedProducts {
			productByID[lockedProducts[i].ID] = lockedProducts[i]
		}

		skuIDs := uniqueCartSKUIDs(items)
		lockedSKUs, err := s.skus.ListByIDsForUpdate(txCtx, skuIDs)
		if err != nil {
			return errs.Wrap(err, errs.CodeInternal, "锁定 SKU 失败")
		}
		skuByID := make(map[uint64]model.ProductSKU, len(lockedSKUs))
		for i := range lockedSKUs {
			skuByID[lockedSKUs[i].ID] = lockedSKUs[i]
		}

		var total int64
		orderItems := make([]model.OrderItem, 0, len(items))
		deltas := make(map[uint64]*productStockDelta)

		for i := range items {
			item := items[i]
			product, ok := productByID[item.ProductID]
			if !ok {
				return errs.New(errs.CodeProductNotFound, "")
			}
			if product.Status != model.ProductStatusOnShelf {
				return errs.New(errs.CodeProductOffShelf, "")
			}

			sku, ok := skuByID[item.SKUID]
			if !ok {
				return errs.New(errs.CodeSKUNotFound, "")
			}
			if sku.ProductID != item.ProductID {
				return errs.New(errs.CodeInvalidParam, "SKU 不属于该商品")
			}
			if sku.Status != model.SKUStatusEnabled {
				return errs.New(errs.CodeSKUOffShelf, "")
			}

			affected, err := s.skus.LockStock(txCtx, sku.ID, item.Quantity)
			if err != nil {
				return errs.Wrap(err, errs.CodeInternal, "锁定库存失败")
			}
			if affected == 0 {
				return errs.New(errs.CodeStockNotEnough, "")
			}

			amount := sku.Price * int64(item.Quantity)
			total += amount
			addProductStockDelta(deltas, item.ProductID, -item.Quantity, item.Quantity, 0)
			orderItems = append(orderItems, model.OrderItem{
				ProductID:   item.ProductID,
				SKUID:       sku.ID,
				SKUCode:     sku.SKUCode,
				SKUSpec:     sku.Spec,
				ProductName: product.Name,
				Price:       sku.Price,
				Quantity:    item.Quantity,
				Amount:      amount,
			})
		}

		if err := s.applyProductStockDeltas(txCtx, deltas); err != nil {
			return err
		}

		now := time.Now()
		applied, err := s.resolveCoupon(txCtx, userID, req.UserCouponID, total, now)
		if err != nil {
			return err
		}
		discount := int64(0)
		couponTitle := ""
		var userCouponID *uint64
		if applied != nil {
			discount = applied.discount
			couponTitle = applied.title
			id := applied.id
			userCouponID = &id
		}

		order := &model.Order{
			OrderNo:         orderNo,
			UserID:          userID,
			IdempotencyKey:  idemKeyPtr(idempotencyKey),
			TotalAmount:     total - discount,
			OriginalAmount:  total,
			DiscountAmount:  discount,
			UserCouponID:    userCouponID,
			CouponTitle:     couponTitle,
			Status:          model.OrderStatusPending,
			ReceiverName:    req.ReceiverName,
			ReceiverPhone:   req.ReceiverPhone,
			ReceiverAddress: req.ReceiverAddress,
			Remark:          req.Remark,
			Items:           orderItems,
		}
		if err := s.orders.Create(txCtx, order); err != nil {
			return errs.Wrap(err, errs.CodeInternal, "创建订单失败")
		}

		if applied != nil {
			affected, err := s.coupons.ConsumeUserCoupon(txCtx, userID, applied.id, order.ID, now)
			if err != nil {
				return errs.Wrap(err, errs.CodeInternal, "核销优惠券失败")
			}
			if affected == 0 {
				return errs.New(errs.CodeCouponUnavailable, "优惠券已被使用")
			}
		}

		affected, err := s.carts.DeleteByIDs(txCtx, userID, req.CartItemIDs)
		if err != nil {
			return errs.Wrap(err, errs.CodeInternal, "清理购物车失败")
		}
		if affected != int64(len(items)) {
			return errs.New(errs.CodeCartItemNotFound, "购物车已变化，请刷新后重试")
		}

		created = order
		return nil
	})
	if err != nil {
		// MySQL 裁决失败（库存不足/已下架/并发）：把已占的令牌还回去
		s.releaseGate(ctx, orderNo, stockItems)
		return nil, err
	}

	// 库存已变，事务提交后删除商品详情缓存
	s.invalidateProducts(ctx, productIDs)

	// 事务提交后再投递延迟消息：消息消费时订单一定已可见
	s.publishTimeout(created)

	return created, nil
}

// idemKeyPtr 空串写成 NULL：MySQL 唯一索引允许多个 NULL，
// 否则所有「没带幂等键」的老请求会互相冲突，第二单直接 1062。
func idemKeyPtr(key string) *string {
	if key == "" {
		return nil
	}
	return &key
}

// List 我的订单分页。
func (s *OrderService) List(ctx context.Context, userID uint64, req dto.OrderListReq) ([]model.Order, int64, error) {
	page := dto.PageReq{Page: req.Page, Size: req.Size}
	page.Normalize()

	list, total, err := s.orders.ListByUser(ctx, userID, req.Status, page.Offset(), page.Size)
	if err != nil {
		return nil, 0, errs.Wrap(err, errs.CodeInternal, "查询订单失败")
	}
	return list, total, nil
}

// AdminList 管理端订单列表，可按订单号/收货人/手机号、状态、用户筛选。
func (s *OrderService) AdminList(ctx context.Context, req dto.AdminOrderListReq) ([]model.Order, int64, error) {
	page := dto.PageReq{Page: req.Page, Size: req.Size}
	page.Normalize()

	list, total, err := s.orders.ListAll(ctx, repository.OrderFilter{
		UserID:  req.UserID,
		Status:  req.Status,
		Keyword: req.Keyword,
		Offset:  page.Offset(),
		Limit:   page.Size,
	})
	if err != nil {
		return nil, 0, errs.Wrap(err, errs.CodeInternal, "查询订单失败")
	}
	return list, total, nil
}

// AdminGet 管理端查看任意订单详情（含明细快照）。
func (s *OrderService) AdminGet(ctx context.Context, id uint64) (*model.Order, error) {
	order, err := s.orders.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.New(errs.CodeOrderNotFound, "")
		}
		return nil, errs.Wrap(err, errs.CodeInternal, "查询订单失败")
	}
	return order, nil
}

// Get 订单详情，只能看自己的订单。
func (s *OrderService) Get(ctx context.Context, userID, id uint64) (*model.Order, error) {
	order, err := s.orders.GetByUserAndID(ctx, userID, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errs.New(errs.CodeOrderNotFound, "")
		}
		return nil, errs.Wrap(err, errs.CodeInternal, "查询订单失败")
	}
	return order, nil
}

// Cancel 取消订单并释放锁定库存。
// 用状态 CAS 保证并发下只成功一次，不会重复释放库存。
func (s *OrderService) Cancel(ctx context.Context, userID, id uint64) error {
	var (
		released  releaseResult
		orderNo   string
		gateItems []stock.Item
	)

	err := database.Tx(ctx, s.db, func(txCtx context.Context) error {
		order, err := s.orders.GetByUserAndID(txCtx, userID, id)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errs.New(errs.CodeOrderNotFound, "")
			}
			return errs.Wrap(err, errs.CodeInternal, "查询订单失败")
		}
		orderNo = order.OrderNo
		if order.Status != model.OrderStatusPending {
			return errs.New(errs.CodeOrderStatusInvalid, "")
		}

		affected, err := s.orders.UpdateStatusCAS(
			txCtx, userID, id, model.OrderStatusPending, model.OrderStatusCanceled,
		)
		if err != nil {
			return errs.Wrap(err, errs.CodeInternal, "取消订单失败")
		}
		if affected == 0 {
			return errs.New(errs.CodeOrderStatusInvalid, "")
		}

		if _, err := s.coupons.ReleaseByOrder(txCtx, order.ID); err != nil {
			return errs.Wrap(err, errs.CodeInternal, "退回优惠券失败")
		}

		result, err := s.releaseStock(txCtx, order)
		if err != nil {
			return err
		}
		released = result
		// 只回滚真正还回 MySQL 的 SKU，避免 Redis 比 MySQL 多出一截
		gateItems = stockItemsFor(order, result.skuIDs)
		return nil
	})
	if err != nil {
		return err
	}

	// 事务提交后再放令牌：MySQL 已经确认释放，Redis 这边失败也只是少卖，由对账收敛
	s.releaseGate(ctx, orderNo, gateItems)

	s.metrics.OrderCanceled("user")
	s.invalidateProducts(ctx, released.productIDs)
	return nil
}

// CancelExpired 系统发起的超时取消：不校验归属，只对仍处于待支付的订单生效。
//
// 返回 false 表示订单已被支付或已被用户取消（并发下的正常现象），无需处理；
// 状态 CAS 与用户侧 Cancel 共用同一套语义，因此不会重复释放库存。
func (s *OrderService) CancelExpired(ctx context.Context, order *model.Order) (bool, error) {
	var released releaseResult

	err := database.Tx(ctx, s.db, func(txCtx context.Context) error {
		affected, err := s.orders.CancelIfPending(txCtx, order.ID)
		if err != nil {
			return errs.Wrap(err, errs.CodeInternal, "取消超时订单失败")
		}
		if affected == 0 {
			return errOrderStateChanged
		}

		if _, err := s.coupons.ReleaseByOrder(txCtx, order.ID); err != nil {
			return errs.Wrap(err, errs.CodeInternal, "退回优惠券失败")
		}

		result, err := s.releaseStock(txCtx, order)
		if err != nil {
			return err
		}
		released = result
		return nil
	})
	if errors.Is(err, errOrderStateChanged) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	// 与手动取消同样：先由 MySQL 确认，再放 Redis 令牌（只放真正释放成功的）
	s.releaseGate(ctx, order.OrderNo, stockItemsFor(order, released.skuIDs))

	s.metrics.OrderCanceled("timeout")
	s.invalidateProducts(ctx, released.productIDs)
	return true, nil
}

// releaseResult 取消订单时真正释放成功的 SKU/商品集合。
// 商品 ID 用于清缓存，SKU ID 用于只释放真正还回 MySQL 的 Redis 令牌。
type releaseResult struct {
	productIDs []uint64
	skuIDs     []uint64
}

// releaseStock 逐项释放锁定库存，返回真正释放成功的商品与 SKU。
//
// 释放是「尽力而为」：某个 SKU 0 行影响时不阻断取消。
// 0 行大多是 locked_stock 已不足以覆盖本单（数据不一致），不能凭空增加可售库存；
// 只记录日志并跳过该 SKU，让订单仍然能取消；库存一致性交给人工对账兜底。
func (s *OrderService) releaseStock(
	txCtx context.Context, order *model.Order,
) (releaseResult, error) {
	var result releaseResult
	items := sortedItems(order.Items)
	if len(items) == 0 {
		return result, nil
	}

	productIDs := uniqueOrderProductIDs(items)
	if _, err := s.products.LockByIDs(txCtx, productIDs); err != nil {
		return result, errs.Wrap(err, errs.CodeInternal, "锁定商品失败")
	}
	skuIDs := uniqueOrderSKUIDs(items)
	lockedSKUs, err := s.skus.ListByIDsForUpdate(txCtx, skuIDs)
	if err != nil {
		return result, errs.Wrap(err, errs.CodeInternal, "锁定 SKU 失败")
	}
	skuByID := make(map[uint64]model.ProductSKU, len(lockedSKUs))
	for i := range lockedSKUs {
		skuByID[lockedSKUs[i].ID] = lockedSKUs[i]
	}

	deltas := make(map[uint64]*productStockDelta)
	for _, item := range items {
		affected, err := s.skus.ReleaseStock(txCtx, item.SKUID, item.Quantity)
		if err != nil {
			return result, errs.Wrap(err, errs.CodeInternal, "释放锁定库存失败")
		}
		if affected == 0 {
			s.logReleaseSkipped(txCtx, order, item)
			continue
		}
		result.skuIDs = append(result.skuIDs, item.SKUID)
		result.productIDs = append(result.productIDs, item.ProductID)

		stockDelta := 0
		if sku, ok := skuByID[item.SKUID]; ok && sku.Status == model.SKUStatusEnabled {
			stockDelta = item.Quantity
		}
		addProductStockDelta(deltas, item.ProductID, stockDelta, -item.Quantity, 0)
	}
	if err := s.applyProductStockDeltas(txCtx, deltas); err != nil {
		return result, err
	}
	return result, nil
}

// logReleaseSkipped 区分「SKU 数据缺失」与「locked_stock 不一致」；
// 前者通常是迁移/测试清理的副作用，后者需要人工介入，所以日志级别不同。
func (s *OrderService) logReleaseSkipped(ctx context.Context, order *model.Order, item model.OrderItem) {
	exists, err := s.skus.Exists(ctx, item.SKUID)
	switch {
	case err != nil:
		logger.L().Error("释放锁定库存失败且无法确认 SKU 状态",
			zap.Uint64("order_id", order.ID), zap.Uint64("sku_id", item.SKUID), zap.Error(err))
	case !exists:
		logger.L().Warn("SKU 不存在，跳过释放锁定库存",
			zap.Uint64("order_id", order.ID), zap.Uint64("sku_id", item.SKUID),
			zap.Int("quantity", item.Quantity))
	default:
		logger.L().Error("释放锁定库存失败：locked_stock 不足，跳过（不凭空增加可售库存）",
			zap.Uint64("order_id", order.ID), zap.Uint64("sku_id", item.SKUID),
			zap.Int("quantity", item.Quantity))
	}
}

// Pay 模拟支付：待支付 → 已支付，把锁定库存确认为销量。
// 状态 CAS 保证重复支付只成功一次，因此 ConfirmStock 也只会执行一次。
func (s *OrderService) Pay(ctx context.Context, userID, id uint64) error {
	var productIDs []uint64

	err := database.Tx(ctx, s.db, func(txCtx context.Context) error {
		order, err := s.orders.GetByUserAndID(txCtx, userID, id)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errs.New(errs.CodeOrderNotFound, "")
			}
			return errs.Wrap(err, errs.CodeInternal, "查询订单失败")
		}
		if order.Status != model.OrderStatusPending {
			return errs.New(errs.CodeOrderStatusInvalid, "")
		}

		affected, err := s.orders.MarkPaid(txCtx, userID, id, time.Now())
		if err != nil {
			return errs.Wrap(err, errs.CodeInternal, "支付失败")
		}
		if affected == 0 {
			return errs.New(errs.CodeOrderStatusInvalid, "")
		}

		ids, cerr := s.confirmStock(txCtx, order)
		if cerr != nil {
			return cerr
		}
		productIDs = ids
		return nil
	})
	if err != nil {
		return err
	}

	// locked_stock 与 sales 已变，事务提交后清理商品缓存
	s.metrics.OrderPaid()
	s.invalidateProducts(ctx, productIDs)
	return nil
}

// confirmStock 把订单占用的锁定库存确认为销量（含已售累加）。
// 必须在支付事务内调用：任一条失败返回错误，由外层回滚整笔支付。
// 加锁顺序与下单/取消一致：先商品行、再 SKU 行。
func (s *OrderService) confirmStock(txCtx context.Context, order *model.Order) ([]uint64, error) {
	items := sortedItems(order.Items)
	productIDs := uniqueOrderProductIDs(items)
	if _, err := s.products.LockByIDs(txCtx, productIDs); err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "锁定商品失败")
	}
	skuIDs := uniqueOrderSKUIDs(items)
	if _, err := s.skus.ListByIDsForUpdate(txCtx, skuIDs); err != nil {
		return nil, errs.Wrap(err, errs.CodeInternal, "锁定 SKU 失败")
	}

	deltas := make(map[uint64]*productStockDelta)
	for _, item := range items {
		affected, err := s.skus.ConfirmStock(txCtx, item.SKUID, item.Quantity)
		if err != nil {
			return nil, errs.Wrap(err, errs.CodeInternal, "确认库存失败")
		}
		if affected == 0 {
			// 锁定库存不足说明数据被外部改动，回滚整笔支付，订单保持待支付
			logger.L().Error("确认库存失败：锁定数量不足",
				zap.Uint64("order_id", order.ID), zap.Uint64("sku_id", item.SKUID))
			return nil, errs.New(errs.CodeInternal, "库存数据异常")
		}
		addProductStockDelta(deltas, item.ProductID, 0, -item.Quantity, item.Quantity)
	}
	if err := s.applyProductStockDeltas(txCtx, deltas); err != nil {
		return nil, err
	}
	return productIDs, nil
}

// Ship 管理员发货：已支付 → 已发货。
// 只有已支付订单可以发货；重复发货/未支付订单抛状态错误。
func (s *OrderService) Ship(ctx context.Context, id uint64) error {
	order, err := s.orders.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.New(errs.CodeOrderNotFound, "")
		}
		return errs.Wrap(err, errs.CodeInternal, "查询订单失败")
	}
	if order.Status != model.OrderStatusPaid {
		return errs.New(errs.CodeOrderStatusInvalid, "只有已支付订单可以发货")
	}
	// 管理员没有「我的订单」归属，但 CAS 仍带 id + status；这里复用用户侧 CAS，
	// user_id 取订单自己的值，等价于按 id 做状态迁移，避免再写一份相同 SQL。
	affected, err := s.orders.UpdateStatusCAS(ctx, order.UserID, id, model.OrderStatusPaid, model.OrderStatusShipped)
	if err != nil {
		return errs.Wrap(err, errs.CodeInternal, "发货失败")
	}
	if affected == 0 {
		return errs.New(errs.CodeOrderStatusInvalid, "")
	}
	logger.L().Info("订单已发货",
		zap.Uint64("order_id", id), zap.String("order_no", order.OrderNo))
	return nil
}

// ConfirmReceipt 用户确认收货：已发货 → 已完成。只能确认自己的订单。
func (s *OrderService) ConfirmReceipt(ctx context.Context, userID, id uint64) error {
	order, err := s.orders.GetByUserAndID(ctx, userID, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errs.New(errs.CodeOrderNotFound, "")
		}
		return errs.Wrap(err, errs.CodeInternal, "查询订单失败")
	}
	if order.Status != model.OrderStatusShipped {
		return errs.New(errs.CodeOrderStatusInvalid, "只有已发货订单可以确认收货")
	}
	affected, err := s.orders.UpdateStatusCAS(ctx, userID, id, model.OrderStatusShipped, model.OrderStatusCompleted)
	if err != nil {
		return errs.Wrap(err, errs.CodeInternal, "确认收货失败")
	}
	if affected == 0 {
		return errs.New(errs.CodeOrderStatusInvalid, "")
	}
	return nil
}

// HandlePaymentCallback 处理支付网关回调（模拟网关，签名由中间件校验）。
//
// 幂等策略：
//   - 已支付的订单再收到回调 → 直接返回成功，不重复确认库存（网关重试是常态）；
//   - 并发回调 → MarkPaidByOrderNo 的状态 CAS 只有一方 affected=1；输的一方回滚后
//     用新读视图回查，确认已支付则同样返回成功，不向网关报错；
//   - 已取消的订单收到支付成功 → 返回状态错误（需要退款流程，当前未实现），
//     先让网关/人工看见，而不是静默吞掉。
//
// 金额必须与订单一致，否则拒绝——防止网关侧金额被篡改或订单金额不一致时错误入账。
func (s *OrderService) HandlePaymentCallback(ctx context.Context, req dto.PaymentCallbackReq) error {
	if req.Status != "SUCCESS" {
		// 非成功状态只记录，不改状态：网关可能先发 FAILED 再发 SUCCESS
		logger.L().Info("支付回调非成功状态，忽略",
			zap.String("order_no", req.OrderNo), zap.String("status", req.Status))
		return nil
	}
	amount, err := utils.ParsePriceYuan(req.Amount)
	if err != nil {
		return errs.New(errs.CodeInvalidParam, "回调金额格式非法")
	}

	var productIDs []uint64
	err = database.Tx(ctx, s.db, func(txCtx context.Context) error {
		order, err := s.orders.GetByOrderNo(txCtx, req.OrderNo)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errs.New(errs.CodeOrderNotFound, "")
			}
			return errs.Wrap(err, errs.CodeInternal, "查询订单失败")
		}
		if order.TotalAmount != amount {
			logger.L().Warn("支付回调金额不一致",
				zap.String("order_no", order.OrderNo),
				zap.Int64("order_amount", order.TotalAmount),
				zap.Int64("callback_amount", amount))
			return errs.New(errs.CodePayAmountMismatch, "")
		}
		switch order.Status {
		case model.OrderStatusPending:
			// 继续走下面的支付迁移
		case model.OrderStatusPaid, model.OrderStatusShipped, model.OrderStatusCompleted:
			// 已经支付过（可能已发货/已完成）：网关重试或延迟回调，幂等成功
			return nil
		case model.OrderStatusCanceled:
			return errs.New(errs.CodeOrderStatusInvalid, "订单已取消，不能支付")
		default:
			return errs.New(errs.CodeOrderStatusInvalid, "")
		}

		affected, err := s.orders.MarkPaidByOrderNo(txCtx, req.OrderNo, time.Now())
		if err != nil {
			return errs.Wrap(err, errs.CodeInternal, "支付失败")
		}
		if affected == 0 {
			// 并发回调输掉 CAS：交给事务外回查是否已支付。
			// 不能在事务内回查：REPEATABLE READ 下本事务的快照仍可能看到「待支付」，
			// 会把网关重试的合法重复回调误报成状态冲突。同时回滚本事务。
			return errOrderStateChanged
		}
		ids, cerr := s.confirmStock(txCtx, order)
		if cerr != nil {
			return cerr
		}
		productIDs = ids
		return nil
	})
	if errors.Is(err, errOrderStateChanged) {
		// 新读视图：此时赢得 CAS 的回调已提交，能看到已支付状态则幂等成功
		latest, gerr := s.orders.GetByOrderNo(ctx, req.OrderNo)
		switch {
		case gerr == nil && model.IsPaidStatus(latest.Status):
			return nil
		case gerr != nil:
			return errs.Wrap(gerr, errs.CodeInternal, "查询订单失败")
		default:
			return errs.New(errs.CodeOrderStatusInvalid, "")
		}
	}
	if err != nil {
		return err
	}

	if len(productIDs) > 0 {
		s.metrics.OrderPaid()
		s.invalidateProducts(ctx, productIDs)
	}
	return nil
}

// invalidateProducts 库存变更后删除商品详情缓存。
// 必须在事务提交后调用：提交前删除可能被并发读请求回填旧库存。
func (s *OrderService) invalidateProducts(ctx context.Context, ids []uint64) {
	if s.cache == nil || len(ids) == 0 {
		return
	}
	cacheCtx, cancel := detachedSideEffectContext(ctx)
	defer cancel()

	seen := make(map[uint64]struct{}, len(ids))
	keys := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		keys = append(keys, s.cache.ProductKey(id))
	}

	if err := s.cache.DeleteMany(cacheCtx, keys); err != nil && !errors.Is(err, cache.ErrCircuitOpen) {
		logger.L().Warn("删除商品缓存失败", zap.Int("count", len(keys)), zap.Error(err))
	}
}

// generateOrderNo 生成订单号：14 位本地时间戳 + 8 字节密码学随机数（16 位 hex）。
// 唯一索引仍是最后一道兜底；随机空间扩大后，秒级高并发下的冲突概率显著降低。
func generateOrderNo() (string, error) {
	var entropy [8]byte
	if _, err := cryptorand.Read(entropy[:]); err != nil {
		return "", fmt.Errorf("读取订单号随机数失败: %w", err)
	}
	return time.Now().Format("20060102150405") + hex.EncodeToString(entropy[:]), nil
}

func uniqueIDs(ids []uint64) map[uint64]struct{} {
	set := make(map[uint64]struct{}, len(ids))
	for _, id := range ids {
		set[id] = struct{}{}
	}
	return set
}

func sortedUniqueIDs(ids []uint64) []uint64 {
	set := make(map[uint64]struct{}, len(ids))
	out := make([]uint64, 0, len(ids))
	for _, id := range ids {
		if _, ok := set[id]; ok {
			continue
		}
		set[id] = struct{}{}
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func uniqueCartProductIDs(items []model.CartItem) []uint64 {
	ids := make([]uint64, 0, len(items))
	for i := range items {
		ids = append(ids, items[i].ProductID)
	}
	return sortedUniqueIDs(ids)
}

func uniqueCartSKUIDs(items []model.CartItem) []uint64 {
	ids := make([]uint64, 0, len(items))
	for i := range items {
		ids = append(ids, items[i].SKUID)
	}
	return sortedUniqueIDs(ids)
}

func uniqueOrderProductIDs(items []model.OrderItem) []uint64 {
	ids := make([]uint64, 0, len(items))
	for i := range items {
		ids = append(ids, items[i].ProductID)
	}
	return sortedUniqueIDs(ids)
}

func uniqueOrderSKUIDs(items []model.OrderItem) []uint64 {
	ids := make([]uint64, 0, len(items))
	for i := range items {
		ids = append(ids, items[i].SKUID)
	}
	return sortedUniqueIDs(ids)
}

// sortedItems 按 sku_id 升序返回明细副本。
// 商品行由调用方先按 product_id 加锁，SKU 行统一按 id 升序加锁，避免交叉死锁。
func sortedItems(items []model.OrderItem) []model.OrderItem {
	sorted := make([]model.OrderItem, len(items))
	copy(sorted, items)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].SKUID < sorted[j].SKUID })
	return sorted
}

// stockItemsFor 取指定 SKU 的占用明细，用于只回滚真正释放成功的 SKU。
func stockItemsFor(order *model.Order, skuIDs []uint64) []stock.Item {
	if order == nil || len(order.Items) == 0 || len(skuIDs) == 0 {
		return nil
	}
	released := make(map[uint64]struct{}, len(skuIDs))
	for _, id := range skuIDs {
		released[id] = struct{}{}
	}
	items := make([]stock.Item, 0, len(skuIDs))
	for _, item := range order.Items {
		if _, ok := released[item.SKUID]; ok {
			items = append(items, stock.Item{SKUID: item.SKUID, Quantity: item.Quantity})
		}
	}
	return items
}

type productStockDelta struct {
	Stock  int
	Locked int
	Sales  int
}

func addProductStockDelta(
	deltas map[uint64]*productStockDelta,
	productID uint64,
	stock, locked, sales int,
) {
	delta := deltas[productID]
	if delta == nil {
		delta = &productStockDelta{}
		deltas[productID] = delta
	}
	delta.Stock += stock
	delta.Locked += locked
	delta.Sales += sales
}

// applyProductStockDeltas 在同一事务内维护商品聚合库存/销量。
// 调用前必须已经锁住商品行；SKU 行也已按 id 升序锁住。
func (s *OrderService) applyProductStockDeltas(
	ctx context.Context, deltas map[uint64]*productStockDelta,
) error {
	productIDs := make([]uint64, 0, len(deltas))
	for id := range deltas {
		productIDs = append(productIDs, id)
	}
	sort.Slice(productIDs, func(i, j int) bool { return productIDs[i] < productIDs[j] })

	for _, id := range productIDs {
		delta := deltas[id]
		fields := make(map[string]any, 3)
		if delta.Stock != 0 {
			fields["stock"] = gorm.Expr("stock + ?", delta.Stock)
		}
		if delta.Locked != 0 {
			fields["locked_stock"] = gorm.Expr("locked_stock + ?", delta.Locked)
		}
		if delta.Sales != 0 {
			fields["sales"] = gorm.Expr("sales + ?", delta.Sales)
		}
		if len(fields) == 0 {
			continue
		}
		if err := s.products.Update(ctx, id, fields); err != nil {
			return errs.Wrap(err, errs.CodeInternal, "更新商品聚合库存失败")
		}
	}
	return nil
}

// acquireStock 在事务前占用 Redis 令牌。
//
// 返回 ok=false 表示闸门明确判定库存不足，调用方直接返回 40004；
// 购物车读不到、Redis 报错等一律返回 ok=true，把裁决权交回 MySQL——
// 闸门只是削峰，不能因为它的故障把正常下单拒掉。
func (s *OrderService) acquireStock(
	ctx context.Context, orderNo string, userID uint64, cartItemIDs []uint64,
) ([]stock.Item, bool) {
	if s.gate == nil {
		return nil, true
	}

	items, err := s.carts.ListByIDsAndUser(ctx, userID, cartItemIDs)
	if err != nil {
		logger.L().Warn("预读购物车失败，跳过库存闸门", zap.String("order_no", orderNo), zap.Error(err))
		return nil, true
	}
	if len(items) == 0 {
		// 空购物车交给事务内的 40007 处理，保持错误码一致
		return nil, true
	}

	stockItems := make([]stock.Item, 0, len(items))
	for _, item := range items {
		if item.SKUID == 0 {
			// 未回填 SKU 的旧购物车交给 MySQL 事务报错，不拿 0 去占闸门
			continue
		}
		stockItems = append(stockItems, stock.Item{SKUID: item.SKUID, Quantity: item.Quantity})
	}

	ok, gateErr := s.gate.Acquire(ctx, orderNo, stockItems)
	if gateErr != nil {
		// Acquire 内部已回滚，这里继续走 MySQL，最坏只是多打一次数据库
		logger.L().Warn("库存闸门不可用，直接放行由 MySQL 裁决",
			zap.String("order_no", orderNo), zap.Error(gateErr))
		return nil, true
	}
	if !ok {
		return nil, false
	}
	return stockItems, true
}

// releaseGate 释放令牌；失败只打 WARN——令牌有 TTL，对账也会把可用量写回。
func (s *OrderService) releaseGate(ctx context.Context, orderNo string, items []stock.Item) {
	if s.gate == nil || orderNo == "" || len(items) == 0 {
		return
	}
	if err := s.gate.Release(context.WithoutCancel(ctx), orderNo, items); err != nil {
		logger.L().Warn("释放库存令牌失败，依赖 TTL 与对账兜底",
			zap.String("order_no", orderNo), zap.Error(err))
	}
}
