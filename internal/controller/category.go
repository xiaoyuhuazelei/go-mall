package controller

import (
	"github.com/gin-gonic/gin"

	"mall/internal/dto"
	"mall/internal/service"
	"mall/pkg/errs"
	"mall/pkg/response"
)

// CategoryController 分类接口。
type CategoryController struct {
	categories *service.CategoryService
}

func NewCategoryController(categories *service.CategoryService) *CategoryController {
	return &CategoryController{categories: categories}
}

// Create POST /api/v1/categories
func (ctl *CategoryController) Create(c *gin.Context) {
	var req dto.CreateCategoryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "参数校验失败"))
		return
	}

	category, err := ctl.categories.Create(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.NewCategoryResp(category))
}

// List GET /api/v1/categories
func (ctl *CategoryController) List(c *gin.Context) {
	list, err := ctl.categories.List(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.NewCategoryRespList(list))
}

// Tree GET /api/v1/categories/tree
func (ctl *CategoryController) Tree(c *gin.Context) {
	tree, err := ctl.categories.Tree(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, tree)
}

// Update PUT /api/v1/categories/:id
func (ctl *CategoryController) Update(c *gin.Context) {
	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "分类 ID 非法"))
		return
	}

	var req dto.UpdateCategoryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "参数校验失败"))
		return
	}

	if err := ctl.categories.Update(c.Request.Context(), uri.ID, req); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// Delete DELETE /api/v1/categories/:id
func (ctl *CategoryController) Delete(c *gin.Context) {
	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "分类 ID 非法"))
		return
	}

	if err := ctl.categories.Delete(c.Request.Context(), uri.ID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}
