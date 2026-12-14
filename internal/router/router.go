package router

import (
	"github.com/gin-gonic/gin"

	"mall/internal/controller"
	"mall/internal/middleware"
	"mall/pkg/metrics"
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
}

// Options 路由的旁路依赖，避免 New 的参数列表继续膨胀。
type Options struct {
	Metrics     *metrics.Metrics
	MetricsPath string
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
			auth.POST("/login", h.Auth.Login)
		}

		users := v1.Group("/users")
		{
			users.POST("", h.Users.Create)
			users.GET("", h.Users.List)
			users.GET("/:id", h.Users.Get)
		}

		categories := v1.Group("/categories")
		{
			categories.GET("", h.Categories.List)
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

			authorized.POST("/categories", h.Categories.Create)
			authorized.PUT("/categories/:id", h.Categories.Update)
			authorized.DELETE("/categories/:id", h.Categories.Delete)

			authorized.POST("/products", h.Products.Create)
			authorized.PUT("/products/:id", h.Products.Update)
			authorized.PATCH("/products/:id/status", h.Products.UpdateStatus)
			authorized.DELETE("/products/:id", h.Products.Delete)

			authorized.POST("/cart/items", h.Cart.Add)
			authorized.GET("/cart", h.Cart.List)
			authorized.PUT("/cart/items/:id", h.Cart.UpdateQuantity)
			authorized.DELETE("/cart/items/:id", h.Cart.Remove)
			authorized.DELETE("/cart", h.Cart.Clear)

			authorized.POST("/orders", h.Orders.Create)
			authorized.GET("/orders", h.Orders.List)
			authorized.GET("/orders/:id", h.Orders.Get)
			authorized.POST("/orders/:id/cancel", h.Orders.Cancel)
			authorized.POST("/orders/:id/pay", h.Orders.Pay)
		}
	}
}
