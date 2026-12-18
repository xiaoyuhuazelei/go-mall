package errs

import (
	"errors"
	"fmt"
	"net/http"
)

// Code 业务错误码，按段位划分：1xxxx 通用，2xxxx 用户。
type Code int

const (
	CodeOK Code = 0

	CodeInternal        Code = 10000
	CodeInvalidParam    Code = 10001
	CodeNotFound        Code = 10002
	CodeUnauthorized    Code = 10003
	CodeForbidden       Code = 10004
	CodeTooManyRequests Code = 10005

	CodeUserNotFound  Code = 20001
	CodeUserExists    Code = 20002
	CodePasswordWrong Code = 20003
	CodeTokenInvalid  Code = 20004
	CodeUserDisabled  Code = 20005

	CodeCategoryNotFound    Code = 30001
	CodeCategoryNameExists  Code = 30002
	CodeCategoryHasChildren Code = 30003
	CodeCategoryHasProducts Code = 30004
	CodeProductNotFound     Code = 30005
	CodePriceInvalid        Code = 30006
	CodeStockInvalid        Code = 30007
	// CodeCategoryDepthExceeded 分类层级超过上限（默认 3 级）
	CodeCategoryDepthExceeded Code = 30008
	// SKU：编码/规格在同一个商品内唯一
	CodeSKUNotFound   Code = 30009
	CodeSKUOffShelf   Code = 30010
	CodeSKUCodeExists Code = 30011
	CodeSKUSpecExists Code = 30012

	CodeCartItemNotFound    Code = 40001
	CodeCartQuantityInvalid Code = 40002
	CodeOrderNotFound       Code = 40003
	CodeStockNotEnough      Code = 40004
	CodeProductOffShelf     Code = 40005
	CodeOrderStatusInvalid  Code = 40006
	CodeCartEmpty           Code = 40007
	// CodeRequestInFlight 幂等键仍是「处理中」：同一请求还没跑完，客户端应稍后重试
	CodeRequestInFlight Code = 40008
	// CodeAddressNotFound 收货地址不存在或不属于当前用户（不暴露地址是否存在）
	CodeAddressNotFound Code = 40009
	// 优惠券：40010 不存在/不属于当前用户、40011 已领完、40012 重复领取、
	// 40013 状态/时间不可用、40014 未达使用门槛
	CodeCouponNotFound       Code = 40010
	CodeCouponSoldOut        Code = 40011
	CodeCouponAlreadyClaimed Code = 40012
	CodeCouponUnavailable    Code = 40013
	CodeCouponNotApplicable  Code = 40014

	// 5xxxx 支付回调
	CodePaySignInvalid    Code = 50001
	CodePayAmountMismatch Code = 50002
)

// CodeServiceUnavailable readiness 检查失败时返回 HTTP 503。
const CodeServiceUnavailable Code = 10006

var defaultMessages = map[Code]string{
	CodeOK:                    "ok",
	CodeInternal:              "服务器内部错误",
	CodeInvalidParam:          "参数错误",
	CodeNotFound:              "资源不存在",
	CodeUnauthorized:          "未登录或登录已过期",
	CodeForbidden:             "无权限访问",
	CodeTooManyRequests:       "请求过于频繁",
	CodeUserNotFound:          "用户不存在",
	CodeUserExists:            "用户名已存在",
	CodePasswordWrong:         "用户名或密码错误",
	CodeTokenInvalid:          "登录状态无效，请重新登录",
	CodeUserDisabled:          "账号已被禁用",
	CodeCategoryNotFound:      "分类不存在",
	CodeCategoryNameExists:    "分类名称已存在",
	CodeCategoryHasChildren:   "该分类下存在子分类，无法删除",
	CodeCategoryHasProducts:   "该分类下存在商品，无法删除",
	CodeProductNotFound:       "商品不存在",
	CodePriceInvalid:          "价格格式不正确",
	CodeStockInvalid:          "库存数量不合法",
	CodeCategoryDepthExceeded: "分类层级不能超过 3 级",
	CodeSKUNotFound:           "SKU 不存在",
	CodeSKUOffShelf:           "SKU 已停用",
	CodeSKUCodeExists:         "SKU 编码已存在",
	CodeSKUSpecExists:         "SKU 规格已存在",
	CodePaySignInvalid:        "支付回调验签失败",
	CodePayAmountMismatch:     "支付金额与订单不一致",
	CodeCartItemNotFound:      "购物车项不存在",
	CodeCartQuantityInvalid:   "购物车数量必须在 1~99 之间",
	CodeOrderNotFound:         "订单不存在",
	CodeStockNotEnough:        "库存不足",
	CodeProductOffShelf:       "商品已下架",
	CodeOrderStatusInvalid:    "订单状态不允许该操作",
	CodeCartEmpty:             "购物车为空",
	CodeRequestInFlight:       "请求处理中，请稍后重试",
	CodeAddressNotFound:       "收货地址不存在",
	CodeCouponNotFound:        "优惠券不存在",
	CodeCouponSoldOut:         "优惠券已领完",
	CodeCouponAlreadyClaimed:  "已领取过该优惠券",
	CodeCouponUnavailable:     "优惠券不可用",
	CodeCouponNotApplicable:   "未达到优惠券使用门槛",
}

// DefaultMessage 返回错误码的默认文案。
func DefaultMessage(code Code) string {
	if code == CodeServiceUnavailable {
		return "服务暂不可用"
	}
	if msg, ok := defaultMessages[code]; ok {
		return msg
	}
	return "未知错误"
}

// BizError 区分“对外文案”和“对内原因”，Err 不会返回给客户端。
type BizError struct {
	Code    Code
	Message string
	Err     error
}

func New(code Code, msg string) *BizError {
	if msg == "" {
		msg = DefaultMessage(code)
	}
	return &BizError{Code: code, Message: msg}
}

// Wrap 包装底层错误，保留原因用于日志追踪。
func Wrap(err error, code Code, msg string) *BizError {
	e := New(code, msg)
	e.Err = err
	return e
}

func (e *BizError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("code=%d msg=%s cause=%v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("code=%d msg=%s", e.Code, e.Message)
}

func (e *BizError) Unwrap() error {
	return e.Err
}

// As 从错误链中提取 BizError。
func As(err error) (*BizError, bool) {
	var be *BizError
	if errors.As(err, &be) {
		return be, true
	}
	return nil, false
}

// HTTPStatus 统一维护“业务码 → HTTP 状态码”的映射。
func HTTPStatus(code Code) int {
	switch code {
	case CodeInvalidParam:
		return http.StatusBadRequest
	case CodeUnauthorized:
		return http.StatusUnauthorized
	case CodeForbidden:
		return http.StatusForbidden
	case CodeNotFound, CodeUserNotFound:
		return http.StatusNotFound
	case CodeUserExists:
		return http.StatusConflict
	case CodeTokenInvalid, CodePasswordWrong:
		return http.StatusUnauthorized
	case CodeUserDisabled:
		return http.StatusForbidden
	case CodeCategoryNotFound, CodeProductNotFound, CodeSKUNotFound:
		return http.StatusNotFound
	case CodeCategoryNameExists, CodeSKUCodeExists, CodeSKUSpecExists:
		return http.StatusConflict
	case CodeCategoryHasChildren, CodeCategoryHasProducts, CodePriceInvalid, CodeStockInvalid, CodeCategoryDepthExceeded, CodeSKUOffShelf:
		return http.StatusBadRequest
	case CodeCartItemNotFound, CodeOrderNotFound, CodeAddressNotFound, CodeCouponNotFound:
		return http.StatusNotFound
	case CodeStockNotEnough, CodeProductOffShelf, CodeCartQuantityInvalid, CodeCartEmpty:
		return http.StatusBadRequest
	case CodeOrderStatusInvalid, CodeRequestInFlight, CodeCouponSoldOut, CodeCouponAlreadyClaimed:
		return http.StatusConflict
	case CodeCouponUnavailable, CodeCouponNotApplicable:
		return http.StatusBadRequest
	case CodePaySignInvalid:
		return http.StatusUnauthorized
	case CodePayAmountMismatch:
		return http.StatusBadRequest
	case CodeTooManyRequests:
		return http.StatusTooManyRequests
	case CodeServiceUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}
