package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"mall/config"
	"mall/internal/controller"
	"mall/internal/repository"
	"mall/internal/router"
	"mall/internal/service"
	"mall/pkg/cache"
	"mall/pkg/database"
	"mall/pkg/idem"
	"mall/pkg/logger"
	"mall/pkg/metrics"
	"mall/pkg/mq"
	"mall/pkg/ratelimit"
	"mall/pkg/stock"
	"mall/pkg/utils"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "mall 启动失败: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	configPath := flag.String("config", "config/config.yaml", "配置文件路径")
	flag.Parse()

	// 1. 配置
	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}

	// 2. 日志
	if err := logger.Init(logger.Config{
		Level:      cfg.Log.Level,
		Filename:   cfg.Log.Filename,
		MaxSize:    cfg.Log.MaxSize,
		MaxAge:     cfg.Log.MaxAge,
		MaxBackups: cfg.Log.MaxBackups,
		Compress:   cfg.Log.Compress,
		Console:    cfg.Log.Console,
	}); err != nil {
		return err
	}
	defer logger.Sync()

	logger.L().Info("配置加载完成",
		zap.String("app", cfg.App.Name),
		zap.String("env", cfg.App.Env),
		zap.String("addr", cfg.Server.Addr),
	)

	// 2.1 指标：关闭时为 nil，所有埋点自动退化为空操作
	metricsReg := metrics.New(cfg.Metrics.Enabled)
	if metricsReg != nil {
		logger.L().Info("Prometheus 指标已启用", zap.String("path", cfg.Metrics.Path))
	}

	// 3. 数据库
	db, err := database.New(database.Config{
		Host:            cfg.MySQL.Host,
		Port:            cfg.MySQL.Port,
		User:            cfg.MySQL.User,
		Password:        cfg.MySQL.Password,
		Database:        cfg.MySQL.Database,
		Charset:         cfg.MySQL.Charset,
		MaxIdleConns:    cfg.MySQL.MaxIdleConns,
		MaxOpenConns:    cfg.MySQL.MaxOpenConns,
		ConnMaxLifetime: cfg.MySQL.ConnMaxLifetime,
		LogLevel:        cfg.MySQL.LogLevel,
	})
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("获取底层连接池失败: %w", err)
	}
	defer func() { _ = sqlDB.Close() }()

	// 4. 缓存：Redis 连不上时降级为无缓存模式，不影响主流程
	var cacheClient *cache.Client
	if client, cacheErr := cache.New(cache.Config{
		Host:        cfg.Redis.Host,
		Port:        cfg.Redis.Port,
		Password:    cfg.Redis.Password,
		DB:          cfg.Redis.DB,
		PoolSize:    cfg.Redis.PoolSize,
		DialTimeout: cfg.Redis.DialTimeout,
		KeyPrefix:   cfg.Redis.KeyPrefix,
		ProductTTL:  cfg.Redis.ProductTTL,
		NullTTL:     cfg.Redis.NullTTL,
		LockTTL:     cfg.Redis.LockTTL,

		StaleRetention: cfg.Redis.StaleRetention,
		ListTTL:        cfg.Redis.ListTTL,
		JitterRatio:    cfg.Redis.JitterRatio,

		BreakerThreshold: cfg.Redis.BreakerThreshold,
		BreakerCooldown:  cfg.Redis.BreakerCooldown,
	}); cacheErr != nil {
		logger.L().Warn("Redis 不可用，本次启动以无缓存模式运行", zap.Error(cacheErr))
	} else {
		cacheClient = client
		defer func() { _ = client.Close() }()

		s := client.Settings()
		logger.L().Info("Redis 缓存初始化完成",
			zap.String("addr", s.Addr),
			zap.String("key_prefix", s.KeyPrefix),
			zap.Duration("product_ttl", s.ProductTTL),
			zap.Duration("product_ttl_jitter_max", s.JitterMax),
			zap.Int("jitter_ratio", s.JitterRatio),
			zap.Duration("null_ttl", s.NullTTL),
			zap.Duration("lock_ttl", s.LockTTL),
			zap.Duration("refresh_timeout", service.RefreshTimeoutFor(s.LockTTL)),
			zap.Duration("stale_retention", s.StaleRetention),
			zap.Duration("list_ttl", s.ListTTL),
			zap.Int("breaker_threshold", s.BreakerThreshold),
			zap.Duration("breaker_cooldown", s.BreakerCooldown),
		)
	}

	// 5. 库存准入闸门：Redis 只做门槛，MySQL 才是权威。
	// Redis 不可用或闸门出错时一律放行（fail-open），最坏只是多打几次数据库。
	var gate *stock.Gate
	if cfg.Stock.Enabled {
		if cacheClient == nil {
			logger.L().Warn("Redis 不可用，库存闸门未启用，下单直接由 MySQL 裁决")
		} else {
			reserveTTL := cfg.Stock.ReserveTTLOrDefault(cfg.Order.Timeout)
			gate = stock.New(cacheClient, cfg.Redis.KeyPrefix, reserveTTL, metricsReg)
			logger.L().Info("库存闸门已启用",
				zap.Duration("reserve_ttl", reserveTTL),
				zap.Duration("reconcile_interval", cfg.Stock.ReconcileInterval),
				zap.Int("reconcile_batch", cfg.Stock.ReconcileBatch),
			)
		}
	}

	// 6. 依赖装配：repository → service → controller → router
	userRepo := repository.NewUserRepository(db)
	userSvc := service.NewUserService(userRepo, db)
	userCtl := controller.NewUserController(userSvc)

	tokenManager := utils.NewTokenManager(cfg.JWT.Secret, cfg.JWT.Issuer, cfg.JWT.Expire)
	authSvc := service.NewAuthService(userRepo, tokenManager)
	authCtl := controller.NewAuthController(authSvc)

	categoryRepo := repository.NewCategoryRepository(db)
	productRepo := repository.NewProductRepository(db)
	skuRepo := repository.NewSKURepository(db)

	categorySvc := service.NewCategoryService(categoryRepo, productRepo, cacheClient)
	productSvc := service.NewProductService(db, productRepo, skuRepo, categoryRepo, cacheClient, gate)

	categoryCtl := controller.NewCategoryController(categorySvc)
	productCtl := controller.NewProductController(productSvc, metricsReg)

	cartRepo := repository.NewCartRepository(db)
	orderRepo := repository.NewOrderRepository(db)
	addressRepo := repository.NewAddressRepository(db)
	couponRepo := repository.NewCouponRepository(db)
	favoriteRepo := repository.NewFavoriteRepository(db)

	// RocketMQ 生产者：只做加速，启动失败不阻塞，订单超时自动降级为扫表
	// 先把 SDK 自身日志调到 warn，否则会持续刷 "update offset to broker success"
	mq.SetClientLogLevel(cfg.MQ.LogLevel)
	var orderProducer mq.Producer
	if cfg.MQ.Enabled {
		orderProducer, err = mq.NewProducer(mq.Config{
			NameServer: cfg.MQ.NameServer,
			Group:      cfg.MQ.ProducerGroup,
			Topic:      cfg.MQ.Topic,
			DelayLevel: cfg.MQ.DelayLevel,
		})
		if err != nil {
			logger.L().Warn("RocketMQ 生产者启动失败，订单超时降级为扫表", zap.Error(err))
			orderProducer = nil
		} else {
			logger.L().Info("RocketMQ 生产者已启动", zap.String("topic", cfg.MQ.Topic))
		}
	}

	cartSvc := service.NewCartService(db, cartRepo, productRepo, skuRepo, userRepo)
	// 幂等键：与闸门同样 fail-open，Redis 不可用时靠 orders.uk_user_idem 兜底
	idemStore := idem.New(cacheClient, cfg.Redis.KeyPrefix,
		cfg.Order.IdempotencyTTL, cfg.Order.IdempotencyLockTTL,
	)
	if idemStore != nil {
		logger.L().Info("下单幂等键已启用",
			zap.Duration("ttl", cfg.Order.IdempotencyTTL),
			zap.Duration("lock_ttl", cfg.Order.IdempotencyLockTTL),
		)
	}
	orderSvc := service.NewOrderService(db, orderRepo, cartRepo, productRepo, skuRepo, addressRepo, couponRepo, service.OrderServiceConfig{
		Cache:   cacheClient,
		MQ:      orderProducer,
		Gate:    gate,
		Idem:    idemStore,
		Timeout: cfg.Order.Timeout,
		Metrics: metricsReg,
	})

	addressSvc := service.NewAddressService(db, addressRepo, userRepo)
	addressCtl := controller.NewAddressController(addressSvc)

	couponSvc := service.NewCouponService(db, couponRepo)
	couponCtl := controller.NewCouponController(couponSvc)

	favoriteSvc := service.NewFavoriteService(favoriteRepo, productRepo)
	favoriteCtl := controller.NewFavoriteController(favoriteSvc)

	cartCtl := controller.NewCartController(cartSvc)
	orderCtl := controller.NewOrderController(orderSvc)
	dashboardCtl := controller.NewDashboardController(
		service.NewDashboardService(userRepo, productRepo, orderRepo),
	)

	// RocketMQ 消费者：消费延迟消息触发超时取消，失败同样降级
	var orderConsumer mq.Consumer
	if orderProducer != nil {
		handler := service.NewOrderTimeoutConsumer(orderRepo, orderSvc, cfg.Order.Timeout, metricsReg)
		orderConsumer, err = mq.NewConsumer(mq.Config{
			NameServer: cfg.MQ.NameServer,
			Group:      cfg.MQ.ConsumerGroup,
			Topic:      cfg.MQ.Topic,
		}, handler.Handle)
		if err != nil {
			logger.L().Warn("RocketMQ 消费者创建失败，订单超时降级为扫表", zap.Error(err))
			orderConsumer = nil
		} else if err := orderConsumer.Start(); err != nil {
			logger.L().Warn("RocketMQ 消费者启动失败，订单超时降级为扫表", zap.Error(err))
			_ = orderConsumer.Shutdown()
			orderConsumer = nil
		} else {
			orderSvc.MarkMQConsumerReady()
			logger.L().Info("RocketMQ 消费者已启动", zap.String("group", cfg.MQ.ConsumerGroup))
		}
	}

	// 订单超时扫描：兜底任务，随服务一起优雅退出
	orderTimeout := service.NewOrderTimeoutTask(
		orderRepo, orderSvc, cfg.Order.Timeout,
		cfg.Order.ScanInterval, cfg.Order.ScanIntervalDegraded, cfg.Order.ScanBatch,
	)
	// 库存对账：把 Redis 门槛单向收敛到 MySQL 权威值；闸门未启用时不跑
	reconcile := service.NewStockReconcileTask(
		skuRepo, gate, cfg.Stock.ReconcileInterval, cfg.Stock.ReconcileBatch, metricsReg,
	)

	taskCtx, stopTask := context.WithCancel(context.Background())
	defer stopTask()
	taskDone := make(chan struct{})
	go func() {
		defer close(taskDone)
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			orderTimeout.Run(taskCtx)
		}()
		if gate != nil {
			wg.Add(1)
			go func() {
				defer wg.Done()
				reconcile.Run(taskCtx)
			}()
		}
		wg.Wait()
	}()

	// 7. HTTP
	gin.SetMode(cfg.Server.Mode)
	engine := gin.New()
	if err := engine.SetTrustedProxies(cfg.Server.TrustedProxies); err != nil {
		return fmt.Errorf("配置可信代理失败: %w", err)
	}

	// 限流：登录按 IP、下单按用户；Redis 不可用时中间件 fail-open
	var limiter *ratelimit.Limiter
	if cfg.RateLimit.Enabled {
		limiter = ratelimit.New(cacheClient, cfg.Redis.KeyPrefix)
	}

	// 支付回调：启用时才注册路由；密钥为空代表关闭
	paymentSecret := ""
	if cfg.Payment.Enabled {
		paymentSecret = cfg.Payment.CallbackSecret
	}

	router.New(engine, &router.Handlers{
		Auth:       authCtl,
		Users:      userCtl,
		Categories: categoryCtl,
		Products:   productCtl,
		Cart:       cartCtl,
		Orders:     orderCtl,
		Addresses:  addressCtl,
		Coupons:    couponCtl,
		Favorites:  favoriteCtl,
		Dashboard:  dashboardCtl,
	}, tokenManager, router.Options{
		Metrics:        metricsReg,
		MetricsPath:    cfg.Metrics.Path,
		ReadinessCheck: sqlDB.PingContext,
		Users:          userRepo,
		Limiter:        limiter,
		LoginLimit:     ratelimit.Rule{Rate: cfg.RateLimit.LoginRate, Burst: cfg.RateLimit.LoginBurst},
		RegisterLimit:  ratelimit.Rule{Rate: cfg.RateLimit.RegisterRate, Burst: cfg.RateLimit.RegisterBurst},
		OrderLimit:     ratelimit.Rule{Rate: cfg.RateLimit.OrderRate, Burst: cfg.RateLimit.OrderBurst},
		PaymentSecret:  paymentSecret,
		PaymentMaxSkew: cfg.Payment.MaxSkew,
		MockPay:        cfg.Payment.Enabled && cfg.Payment.MockPayEnabled,
	})

	srv := &http.Server{
		Addr:              cfg.Server.Addr,
		Handler:           engine,
		ReadTimeout:       cfg.Server.ReadTimeout,
		ReadHeaderTimeout: cfg.Server.ReadHeaderTimeout,
		WriteTimeout:      cfg.Server.WriteTimeout,
		IdleTimeout:       cfg.Server.IdleTimeout,
		MaxHeaderBytes:    1 << 20,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.L().Info("HTTP 服务启动", zap.String("addr", cfg.Server.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	// 7. 优雅退出
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		return fmt.Errorf("HTTP 服务异常退出: %w", err)
	case sig := <-quit:
		logger.L().Info("收到退出信号，开始优雅关闭", zap.String("signal", sig.String()))
	}

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		return fmt.Errorf("优雅关闭失败: %w", err)
	}

	// 停掉后台扫描任务，等它退出（最多 5s）
	stopTask()
	select {
	case <-taskDone:
	case <-time.After(5 * time.Second):
		logger.L().Warn("订单超时扫描任务未在 5s 内退出")
	}

	// 关闭 MQ 消费者与生产者
	if orderConsumer != nil {
		if err := orderConsumer.Shutdown(); err != nil {
			logger.L().Warn("关闭 RocketMQ 消费者失败", zap.Error(err))
		}
	}
	if orderProducer != nil {
		if err := orderProducer.Shutdown(); err != nil {
			logger.L().Warn("关闭 RocketMQ 生产者失败", zap.Error(err))
		}
	}

	logger.L().Info("服务已退出")
	return nil
}
