package controller

import (
	"github.com/gin-gonic/gin"

	"mall/internal/dto"
	"mall/internal/service"
	"mall/pkg/ctxdata"
	"mall/pkg/errs"
	"mall/pkg/response"
)

// AddressController 收货地址接口，全部需要登录，数据按当前用户隔离。
type AddressController struct {
	addresses *service.AddressService
}

func NewAddressController(addresses *service.AddressService) *AddressController {
	return &AddressController{addresses: addresses}
}

// List GET /api/v1/addresses
func (ctl *AddressController) List(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	list, err := ctl.addresses.List(c.Request.Context(), userID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.NewAddressRespList(list))
}

// Create POST /api/v1/addresses
func (ctl *AddressController) Create(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var req dto.AddressReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "参数校验失败"))
		return
	}

	address, err := ctl.addresses.Create(c.Request.Context(), userID, req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.NewAddressResp(address))
}

// Update PUT /api/v1/addresses/:id
func (ctl *AddressController) Update(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "地址 ID 非法"))
		return
	}

	var req dto.AddressReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "参数校验失败"))
		return
	}

	if err := ctl.addresses.Update(c.Request.Context(), userID, uri.ID, req); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// SetDefault PATCH /api/v1/addresses/:id/default
func (ctl *AddressController) SetDefault(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "地址 ID 非法"))
		return
	}

	if err := ctl.addresses.SetDefault(c.Request.Context(), userID, uri.ID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// Delete DELETE /api/v1/addresses/:id
func (ctl *AddressController) Delete(c *gin.Context) {
	userID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "地址 ID 非法"))
		return
	}

	if err := ctl.addresses.Delete(c.Request.Context(), userID, uri.ID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}
