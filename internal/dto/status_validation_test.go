package dto

import (
	"testing"

	"github.com/go-playground/validator/v10"
)

func TestStatusRequestsRequireExplicitField(t *testing.T) {
	v := validator.New()
	v.SetTagName("binding")

	zero := int8(0)
	cases := []struct {
		name string
		req  any
	}{
		{"user status", &UpdateUserStatusReq{}},
		{"user role", &UpdateUserRoleReq{}},
		{"product status", &UpdateProductStatusReq{}},
		{"coupon status", &CouponStatusReq{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := v.Struct(tc.req); err == nil {
				t.Fatalf("missing field should fail validation: %T", tc.req)
			}
		})
	}

	if err := v.Struct(&UpdateUserStatusReq{Status: &zero}); err != nil {
		t.Fatalf("explicit zero user status should be valid: %v", err)
	}
	if err := v.Struct(&UpdateUserRoleReq{Role: &zero}); err != nil {
		t.Fatalf("explicit zero role should be valid: %v", err)
	}
	if err := v.Struct(&UpdateProductStatusReq{Status: &zero}); err != nil {
		t.Fatalf("explicit zero product status should be valid: %v", err)
	}
	if err := v.Struct(&CouponStatusReq{Status: &zero}); err != nil {
		t.Fatalf("explicit zero coupon status should be valid: %v", err)
	}
}
