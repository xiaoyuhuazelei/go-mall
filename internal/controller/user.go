package controller

import (
	"github.com/gin-gonic/gin"

	"mall/internal/dto"
	"mall/internal/service"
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

// List GET /api/v1/users?page=1&size=10
func (ctl *UserController) List(c *gin.Context) {
	var req dto.PageReq
	if err := c.ShouldBindQuery(&req); err != nil {
		response.Fail(c, errs.Wrap(err, errs.CodeInvalidParam, "分页参数非法"))
		return
	}
	req.Normalize()

	list, total, err := ctl.users.List(c.Request.Context(), req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Page(c, dto.NewUserRespList(list), total, req.Page, req.Size)
}
