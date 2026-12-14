package dto

// IDReq 通用路径参数 :id。
type IDReq struct {
	ID uint64 `uri:"id" binding:"required,gt=0"`
}
