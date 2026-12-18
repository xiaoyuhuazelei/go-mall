package controller

import (
	"github.com/gin-gonic/gin"

	"mall/internal/dto"
	"mall/internal/service"
	"mall/pkg/ctxdata"
	"mall/pkg/errs"
	"mall/pkg/response"
)

// FavoriteController 用户收藏接口，全部需要登录，数据按当前用户隔离。
type FavoriteController struct {
	favorites *service.FavoriteService
}

func NewFavoriteController(favorites *service.FavoriteService) *FavoriteController {
	return &FavoriteController{favorites: favorites}
}

// List GET /api/v1/favorites
func (ctl *FavoriteController) List(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var page dto.PageReq
	if err := c.ShouldBindQuery(&page); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "查询参数非法"))
		return
	}
	page.Normalize()

	list, total, err := ctl.favorites.List(c.Request.Context(), userID, page.Offset(), page.Size)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, dto.NewFavoriteRespList(list), total, page.Page, page.Size)
}

// Add POST /api/v1/favorites
func (ctl *FavoriteController) Add(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var req dto.FavoriteReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "参数校验失败"))
		return
	}

	if err := ctl.favorites.Add(c.Request.Context(), userID, req.ProductID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.NewFavoriteStatusResp(req.ProductID, true))
}

// Remove DELETE /api/v1/favorites/:product_id
func (ctl *FavoriteController) Remove(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var uri dto.FavoriteProductReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "商品 ID 非法"))
		return
	}

	if err := ctl.favorites.Remove(c.Request.Context(), userID, uri.ProductID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.NewFavoriteStatusResp(uri.ProductID, false))
}

// Status GET /api/v1/favorites/:product_id/status
func (ctl *FavoriteController) Status(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var uri dto.FavoriteProductReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "商品 ID 非法"))
		return
	}

	favorited, err := ctl.favorites.Status(c.Request.Context(), userID, uri.ProductID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.NewFavoriteStatusResp(uri.ProductID, favorited))
}
