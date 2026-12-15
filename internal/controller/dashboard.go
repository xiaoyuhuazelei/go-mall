package controller

import (
	"github.com/gin-gonic/gin"

	"mall/internal/service"
	"mall/pkg/response"
)

// DashboardController 管理端数据概览。
type DashboardController struct {
	dashboard *service.DashboardService
}

func NewDashboardController(dashboard *service.DashboardService) *DashboardController {
	return &DashboardController{dashboard: dashboard}
}

// Overview GET /api/v1/admin/dashboard
func (ctl *DashboardController) Overview(c *gin.Context) {
	overview, err := ctl.dashboard.Overview(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, overview)
}
