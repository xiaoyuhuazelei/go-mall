package dto

import (
	"time"

	"mall/internal/model"
)

// AddressReq 新增/编辑收货地址。
// 省市区可选（非中国大陆地址或用户不想填时可以留空），详细地址必填。
type AddressReq struct {
	ReceiverName  string `json:"receiver_name" binding:"required,max=32"`
	ReceiverPhone string `json:"receiver_phone" binding:"required,len=11,numeric"`
	Province      string `json:"province" binding:"max=32"`
	City          string `json:"city" binding:"max=32"`
	District      string `json:"district" binding:"max=32"`
	Detail        string `json:"detail" binding:"required,max=200"`
	// IsDefault 只是「设为默认」的意图：更新时传 false 不会取消当前默认地址。
	IsDefault bool `json:"is_default"`
}

// AddressResp 收货地址响应。
type AddressResp struct {
	ID            uint64    `json:"id"`
	ReceiverName  string    `json:"receiver_name"`
	ReceiverPhone string    `json:"receiver_phone"`
	Province      string    `json:"province"`
	City          string    `json:"city"`
	District      string    `json:"district"`
	Detail        string    `json:"detail"`
	IsDefault     bool      `json:"is_default"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func NewAddressResp(address *model.UserAddress) AddressResp {
	if address == nil {
		return AddressResp{}
	}
	return AddressResp{
		ID:            address.ID,
		ReceiverName:  address.ReceiverName,
		ReceiverPhone: address.ReceiverPhone,
		Province:      address.Province,
		City:          address.City,
		District:      address.District,
		Detail:        address.Detail,
		IsDefault:     address.IsDefault,
		CreatedAt:     address.CreatedAt,
		UpdatedAt:     address.UpdatedAt,
	}
}

func NewAddressRespList(list []model.UserAddress) []AddressResp {
	out := make([]AddressResp, 0, len(list))
	for i := range list {
		out = append(out, NewAddressResp(&list[i]))
	}
	return out
}
