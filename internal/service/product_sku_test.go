package service

import (
	"testing"

	"mall/internal/dto"
	"mall/internal/model"
	"mall/pkg/errs"
)

func uint64Ptr(v uint64) *uint64 { return &v }
func int8Ptr(v int8) *int8       { return &v }
func boolPtr(v bool) *bool       { return &v }

func TestBuildCreateSKUModelsLegacy(t *testing.T) {
	skus, err := buildCreateSKUModels(nil, "19.90", 5)
	if err != nil {
		t.Fatalf("buildCreateSKUModels() error = %v", err)
	}
	if len(skus) != 1 {
		t.Fatalf("len(skus) = %d, want 1", len(skus))
	}
	got := skus[0]
	if got.SKUCode != "DEFAULT" || got.Spec != "默认" {
		t.Fatalf("legacy SKU = %s/%s, want DEFAULT/默认", got.SKUCode, got.Spec)
	}
	if got.Price != 1990 || got.Stock != 5 || !got.IsDefault || got.Status != model.SKUStatusEnabled {
		t.Fatalf("legacy SKU fields = %+v", got)
	}
}

func TestBuildSKUListDefaultsAndValidation(t *testing.T) {
	skus, err := buildSKUList(nil, []dto.ProductSKUReq{
		{SKUCode: "BLACK-M", Spec: "颜色:黑;尺码:M", Price: "19.90", Stock: 5},
		{SKUCode: "WHITE-L", Spec: "颜色:白;尺码:L", Price: "29.90", Stock: 7},
	}, false)
	if err != nil {
		t.Fatalf("buildSKUList() error = %v", err)
	}
	if len(skus) != 2 || !skus[0].IsDefault || skus[1].IsDefault {
		t.Fatalf("default SKU = %+v, want first active default", skus)
	}

	_, err = buildSKUList(nil, []dto.ProductSKUReq{
		{SKUCode: "SAME", Spec: "颜色:黑", Price: "1.00", Stock: 1},
		{SKUCode: "same", Spec: "颜色:白", Price: "2.00", Stock: 1},
	}, false)
	assertBizCode(t, err, errs.CodeSKUCodeExists)

	_, err = buildSKUList(nil, []dto.ProductSKUReq{
		{SKUCode: "S1", Spec: "相同", Price: "1.00", Stock: 1},
		{SKUCode: "S2", Spec: "相同", Price: "2.00", Stock: 1},
	}, false)
	assertBizCode(t, err, errs.CodeSKUSpecExists)

	_, err = buildSKUList(nil, []dto.ProductSKUReq{
		{SKUCode: "S1", Spec: "停用", Price: "1.00", Stock: 1, Status: int8Ptr(model.SKUStatusDisabled)},
	}, false)
	if be, ok := errs.As(err); !ok || be.Code != errs.CodeInvalidParam {
		t.Fatalf("all disabled error = %v, want invalid param", err)
	}
}

func TestBuildUpdatedSKUsUpdatesAndMovesDefault(t *testing.T) {
	current := []model.ProductSKU{
		{ID: 1, ProductID: 10, SKUCode: "A", Spec: "红", Price: 100, Stock: 2, Status: model.SKUStatusEnabled, IsDefault: true},
		{ID: 2, ProductID: 10, SKUCode: "B", Spec: "蓝", Price: 200, Stock: 3, Status: model.SKUStatusEnabled},
	}
	skus, err := buildUpdatedSKUs(current, []dto.ProductSKUReq{
		{ID: uint64Ptr(1), SKUCode: "A", Spec: "红", Price: "2.00", Stock: 4, Status: int8Ptr(model.SKUStatusDisabled), IsDefault: boolPtr(false)},
		{ID: uint64Ptr(2), SKUCode: "B", Spec: "蓝", Price: "3.00", Stock: 5, IsDefault: boolPtr(true)},
	})
	if err != nil {
		t.Fatalf("buildUpdatedSKUs() error = %v", err)
	}
	if len(skus) != 2 {
		t.Fatalf("len(skus) = %d, want 2", len(skus))
	}
	if skus[0].Stock != 4 || skus[0].Status != model.SKUStatusDisabled || skus[0].IsDefault {
		t.Fatalf("updated A = %+v", skus[0])
	}
	if skus[1].IsDefault == false || skus[1].Price != 300 || skus[1].Stock != 5 {
		t.Fatalf("updated B = %+v", skus[1])
	}
}

func TestApplyLegacySKUUpdateOnlySingleActive(t *testing.T) {
	current := []model.ProductSKU{
		{ID: 1, SKUCode: "A", Spec: "红", Price: 100, Stock: 2, Status: model.SKUStatusEnabled, IsDefault: true},
		{ID: 2, SKUCode: "B", Spec: "蓝", Price: 200, Stock: 3, Status: model.SKUStatusDisabled},
	}
	stock := 9
	price := int64(990)
	skus, err := applyLegacySKUUpdate(current, true, price, &stock)
	if err != nil {
		t.Fatalf("applyLegacySKUUpdate() error = %v", err)
	}
	if skus[0].Price != price || skus[0].Stock != stock {
		t.Fatalf("single active SKU = %+v, want price/stock updated", skus[0])
	}
	if skus[1].Price != 200 || skus[1].Stock != 3 {
		t.Fatalf("disabled SKU changed: %+v", skus[1])
	}

	multi := []model.ProductSKU{
		{ID: 1, Status: model.SKUStatusEnabled},
		{ID: 2, Status: model.SKUStatusEnabled},
	}
	_, err = applyLegacySKUUpdate(multi, true, price, nil)
	if be, ok := errs.As(err); !ok || be.Code != errs.CodeInvalidParam {
		t.Fatalf("multi active error = %v, want invalid param", err)
	}
}

func TestSummarizeSKUs(t *testing.T) {
	summary := summarizeSKUs([]model.ProductSKU{
		{Price: 300, Stock: 4, LockedStock: 1, Sales: 2, Status: model.SKUStatusEnabled},
		{Price: 200, Stock: 5, LockedStock: 3, Sales: 4, Status: model.SKUStatusEnabled},
		{Price: 100, Stock: 99, LockedStock: 10, Sales: 20, Status: model.SKUStatusDisabled},
	})
	if summary.Price != 200 || summary.Stock != 9 || summary.LockedStock != 14 || summary.Sales != 26 {
		t.Fatalf("summary = %+v, want price=200 stock=9 locked=14 sales=26", summary)
	}
}

func assertBizCode(t *testing.T, err error, want errs.Code) {
	t.Helper()
	be, ok := errs.As(err)
	if !ok || be.Code != want {
		t.Fatalf("error = %v, want biz code %d", err, want)
	}
}
