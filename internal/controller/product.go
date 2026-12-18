package controller

import (
	"github.com/gin-gonic/gin"

	"mall/internal/dto"
	"mall/internal/service"
	"mall/pkg/errs"
	"mall/pkg/metrics"
	"mall/pkg/response"
)

// ProductController 商品接口。
type ProductController struct {
	products *service.ProductService
	metrics  *metrics.Metrics
}

func NewProductController(products *service.ProductService, m *metrics.Metrics) *ProductController {
	return &ProductController{products: products, metrics: m}
}

// recordCache 把 X-Cache 转成指标。缓存是否命中只有 service 知道，
// 这里只做「值 → 标签」的翻译，不参与任何业务判断。
func (ctl *ProductController) recordCache(name string, status service.CacheStatus) {
	if status == service.CacheHit {
		ctl.metrics.CacheRequest(name, "hit")
		return
	}
	ctl.metrics.CacheRequest(name, "miss")
}

// Create POST /api/v1/products
func (ctl *ProductController) Create(c *gin.Context) {
	var req dto.CreateProductReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "参数校验失败"))
		return
	}

	product, err := ctl.products.Create(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.NewProductResp(product))
}

// Get GET /api/v1/products/:id
func (ctl *ProductController) Get(c *gin.Context) {
	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "商品 ID 非法"))
		return
	}

	product, cacheStatus, err := ctl.products.Get(c.Request.Context(), uri.ID)
	c.Header("X-Cache", string(cacheStatus))
	if err != nil {
		response.Fail(c, err)
		return
	}
	ctl.recordCache("product_detail", cacheStatus)
	response.OK(c, dto.NewPublicProductResp(product))
}

// List GET /api/v1/products
func (ctl *ProductController) List(c *gin.Context) {
	var req dto.ProductListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "查询参数非法"))
		return
	}

	page := dto.PageReq{Page: req.Page, Size: req.Size}
	page.Normalize()

	list, total, cacheStatus, err := ctl.products.List(c.Request.Context(), req)
	c.Header("X-Cache", string(cacheStatus))
	if err != nil {
		response.Fail(c, err)
		return
	}
	ctl.recordCache("product_list", cacheStatus)
	response.Page(c, dto.NewProductRespList(list), total, page.Page, page.Size)
}

// AdminList GET /api/v1/admin/products
func (ctl *ProductController) AdminList(c *gin.Context) {
	var req dto.AdminProductListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "查询参数非法"))
		return
	}

	page := dto.PageReq{Page: req.Page, Size: req.Size}
	page.Normalize()

	list, total, err := ctl.products.AdminList(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, dto.NewProductRespList(list), total, page.Page, page.Size)
}

// Update PUT /api/v1/products/:id
func (ctl *ProductController) Update(c *gin.Context) {
	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "商品 ID 非法"))
		return
	}

	var req dto.UpdateProductReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "参数校验失败"))
		return
	}

	if err := ctl.products.Update(c.Request.Context(), uri.ID, req); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// UpdateStatus PATCH /api/v1/products/:id/status
func (ctl *ProductController) UpdateStatus(c *gin.Context) {
	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "商品 ID 非法"))
		return
	}

	var req dto.UpdateProductStatusReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "参数校验失败"))
		return
	}

	if err := ctl.products.UpdateStatus(c.Request.Context(), uri.ID, *req.Status); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// Delete DELETE /api/v1/products/:id
func (ctl *ProductController) Delete(c *gin.Context) {
	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "商品 ID 非法"))
		return
	}

	if err := ctl.products.Delete(c.Request.Context(), uri.ID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}
