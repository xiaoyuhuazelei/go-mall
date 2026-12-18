package controller

import (
	"github.com/gin-gonic/gin"

	"mall/internal/dto"
	"mall/internal/service"
	"mall/pkg/ctxdata"
	"mall/pkg/errs"
	"mall/pkg/response"
)

// UserController 只做参数绑定、调用 service、封装响应。
type UserController struct {
	users *service.UserService
}

func NewUserController(users *service.UserService) *UserController {
	return &UserController{users: users}
}

// Create POST /api/v1/users
func (ctl *UserController) Create(c *gin.Context) {
	var req dto.CreateUserReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "参数校验失败"))
		return
	}

	user, err := ctl.users.Create(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.NewUserResp(user))
}

// Get GET /api/v1/users/:id
func (ctl *UserController) Get(c *gin.Context) {
	var req dto.GetUserReq
	if err := c.ShouldBindUri(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "用户 ID 非法"))
		return
	}

	user, err := ctl.users.Get(c.Request.Context(), req.ID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, dto.NewUserResp(user))
}

// List GET /api/v1/users?page=1&size=10&keyword=&status=&role=
func (ctl *UserController) List(c *gin.Context) {
	var req dto.UserListReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "查询参数非法"))
		return
	}
	page := dto.PageReq{Page: req.Page, Size: req.Size}
	page.Normalize()

	list, total, err := ctl.users.ListAdmin(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, dto.NewUserRespList(list), total, page.Page, page.Size)
}

// UpdateStatus PATCH /api/v1/users/:id/status
func (ctl *UserController) UpdateStatus(c *gin.Context) {
	operatorID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "用户 ID 非法"))
		return
	}

	var req dto.UpdateUserStatusReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "参数校验失败"))
		return
	}

	if err := ctl.users.UpdateStatus(c.Request.Context(), operatorID, uri.ID, *req.Status); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}

// UpdateRole PATCH /api/v1/users/:id/role
func (ctl *UserController) UpdateRole(c *gin.Context) {
	operatorID, ok := ctxdata.UserID(c)
	if !ok {
		response.Fail(c, errs.New(errs.CodeUnauthorized, ""))
		return
	}

	var uri dto.IDReq
	if err := c.ShouldBindUri(&uri); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "用户 ID 非法"))
		return
	}

	var req dto.UpdateUserRoleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "参数校验失败"))
		return
	}

	if err := ctl.users.UpdateRole(c.Request.Context(), operatorID, uri.ID, *req.Role); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, nil)
}
