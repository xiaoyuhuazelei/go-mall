package router

import (
	"time"

	"github.com/gin-gonic/gin"

	"mall/internal/controller"
	"mall/internal/middleware"
	"mall/internal/repository"
	"mall/pkg/ctxdata"
	"mall/pkg/metrics"
	"mall/pkg/ratelimit"
	"mall/pkg/response"
	"mall/pkg/utils"
)

// Handlers 汇总全部 controller，main 只依赖这一层做注入。
type Handlers struct {
	Auth       *controller.AuthController
	Users      *controller.UserController
	Categories *controller.CategoryController
	Products   *controller.ProductController
	Cart       *controller.CartController
	Orders     *controller.OrderController
	Addresses  *controller.AddressController
	Coupons    *controller.CouponController
	Dashboard  *controller.DashboardController
}

// Options 路由的旁路依赖，避免 New 的参数列表继续膨胀。
type Options struct {
	Metrics     *metrics.Metrics
	MetricsPath string
	// Users 管理员中间件按 user_id 查库确认角色
	Users repository.UserRepository
	// 限流：nil 或规则未配置时对应接口不限流
	Limiter       *ratelimit.Limiter
	LoginLimit    ratelimit.Rule
	RegisterLimit ratelimit.Rule
	OrderLimit    ratelimit.Rule

	// 支付回调签名：PaymentSecret 为空时回调路由不注册
	PaymentSecret  string
	PaymentMaxSkew time.Duration
}

// orderLimitKey 已登录按用户限流；取不到用户（理论上不会发生）退回按 IP。
func orderLimitKey(c *gin.Context) string {
	if userID, ok := ctxdata.UserID(c); ok {
		return ratelimit.KeyUser("order", userID)
	}
	return ratelimit.KeyIP("order", c.ClientIP())
}

// New 注册中间件与路由，顺序：RequestID → AccessLog → Recovery → Metrics → CORS。
// Metrics 放在 Recovery 之后，保证 panic 被兜住后仍能按 500 计数。
func New(engine *gin.Engine, h *Handlers, tokens *utils.TokenManager, opts Options) {
	engine.Use(
		middleware.RequestID(),
		middleware.AccessLog(),
		middleware.Recovery(),
		middleware.Metrics(opts.Metrics),
		middleware.CORS(),
	)

	if opts.Metrics != nil {
		path := opts.MetricsPath
		if path == "" {
			path = "/metrics"
		}
		engine.GET(path, gin.WrapH(opts.Metrics.Handler()))
	}

	engine.GET("/healthz", func(c *gin.Context) {
		response.OK(c, gin.H{"status": "ok"})
	})

	v1 := engine.Group("/api/v1")
	{
		// ===== 公开接口 =====
		auth := v1.Group("/auth")
		{
			// 登录按 IP 限流：挡住撞库/暴力尝试
			auth.POST("/login", middleware.RateLimit(middleware.RateLimitOptions{
				Limiter: opts.Limiter,
				Rule:    opts.LoginLimit,
				Scope:   "login",
				Key: func(c *gin.Context) string {
					return ratelimit.KeyIP("login", c.ClientIP())
				},
				Metrics: opts.Metrics,
			}), h.Auth.Login)
		}

		// ===== 支付网关回调 =====
		// 不登录：网关没有用户身份，靠签名 + 时间戳窗口鉴权。
		if opts.PaymentSecret != "" {
			payments := v1.Group("/payments")
			{
				payments.POST("/callback",
					middleware.PaySignature(opts.PaymentSecret, opts.PaymentMaxSkew),
					h.Orders.PayCallback,
				)
			}
		}

		users := v1.Group("/users")
		{
			// 注册按 IP 限流：挡住批量注册/撞库
			users.POST("", middleware.RateLimit(middleware.RateLimitOptions{
				Limiter: opts.Limiter,
				Rule:    opts.RegisterLimit,
				Scope:   "register",
				Key: func(c *gin.Context) string {
					return ratelimit.KeyIP("register", c.ClientIP())
				},
				Metrics: opts.Metrics,
			}), h.Users.Create)
		}

		categories := v1.Group("/categories")
		{
			categories.GET("", h.Categories.List)
			categories.GET("/tree", h.Categories.Tree)
		}

		products := v1.Group("/products")
		{
			products.GET("", h.Products.List)
			products.GET("/:id", h.Products.Get)
		}

		// ===== 需登录接口 =====
		authorized := v1.Group("", middleware.Auth(tokens))
		{
			authorized.GET("/profile", h.Auth.Me)

			authorized.POST("/cart/items", h.Cart.Add)
			authorized.GET("/cart", h.Cart.List)
			authorized.PUT("/cart/items/:id", h.Cart.UpdateQuantity)
			authorized.DELETE("/cart/items/:id", h.Cart.Remove)
			authorized.DELETE("/cart", h.Cart.Clear)

			// 收货地址：全部按当前用户隔离，归属校验在 Service 里做
			authorized.GET("/addresses", h.Addresses.List)
			authorized.POST("/addresses", h.Addresses.Create)
			authorized.PUT("/addresses/:id", h.Addresses.Update)
			authorized.DELETE("/addresses/:id", h.Addresses.Delete)
			authorized.PATCH("/addresses/:id/default", h.Addresses.SetDefault)

			// 优惠券：领取与我的券都按当前用户隔离
			authorized.GET("/coupons", h.Coupons.List)
			authorized.POST("/coupons/:id/claim", h.Coupons.Claim)
			authorized.GET("/coupons/mine", h.Coupons.Mine)

			// 下单按用户限流：防连点，同时不误伤正常的并发用户
			authorized.POST("/orders", middleware.RateLimit(middleware.RateLimitOptions{
				Limiter: opts.Limiter,
				Rule:    opts.OrderLimit,
				Scope:   "order",
				Key:     orderLimitKey,
				Metrics: opts.Metrics,
			}), h.Orders.Create)
			authorized.GET("/orders", h.Orders.List)
			authorized.GET("/orders/:id", h.Orders.Get)
			authorized.POST("/orders/:id/cancel", h.Orders.Cancel)
			authorized.POST("/orders/:id/confirm", h.Orders.ConfirmReceipt)
			authorized.POST("/orders/:id/pay", h.Orders.Pay)
		}

		// ===== 管理员接口 =====
		// 角色不放进 JWT，每条请求查库确认：降权/禁用立即生效。
		admin := v1.Group("", middleware.Auth(tokens), middleware.RequireAdmin(opts.Users))
		{
			// 概览与只读查询
			admin.GET("/admin/dashboard", h.Dashboard.Overview)
			admin.GET("/admin/products", h.Products.AdminList)
			admin.GET("/admin/orders", h.Orders.AdminList)
			admin.GET("/admin/orders/:id", h.Orders.AdminGet)
			admin.POST("/admin/orders/:id/ship", h.Orders.Ship)

			// 优惠券：创建/列表/停发
			admin.GET("/admin/coupons", h.Coupons.AdminList)
			admin.POST("/admin/coupons", h.Coupons.AdminCreate)
			admin.PATCH("/admin/coupons/:id/status", h.Coupons.AdminUpdateStatus)

			admin.GET("/users", h.Users.List)
			admin.GET("/users/:id", h.Users.Get)
			admin.PATCH("/users/:id/status", h.Users.UpdateStatus)
			admin.PATCH("/users/:id/role", h.Users.UpdateRole)

			admin.POST("/categories", h.Categories.Create)
			admin.PUT("/categories/:id", h.Categories.Update)
			admin.DELETE("/categories/:id", h.Categories.Delete)

			admin.POST("/products", h.Products.Create)
			admin.PUT("/products/:id", h.Products.Update)
			admin.PATCH("/products/:id/status", h.Products.UpdateStatus)
			admin.DELETE("/products/:id", h.Products.Delete)
		}
	}
}
