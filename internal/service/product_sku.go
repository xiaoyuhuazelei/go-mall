package service

import (
	"context"
	"strings"
	"unicode/utf8"

	"mall/internal/dto"
	"mall/internal/model"
	"mall/internal/repository"
	"mall/pkg/errs"
	"mall/pkg/utils"
)

const maxSKUsPerProduct = 20

// skuSummary 商品聚合字段：列表/筛选继续读 products 表，不用每次聚合子查询。
type skuSummary struct {
	Price       int64
	Stock       int
	LockedStock int
	Sales       int
}

func summarizeSKUs(skus []model.ProductSKU) skuSummary {
	var summary skuSummary
	hasActive := false
	for i := range skus {
		sku := &skus[i]
		summary.LockedStock += sku.LockedStock
		summary.Sales += sku.Sales
		if sku.Status != model.SKUStatusEnabled {
			continue
		}
		if !hasActive || sku.Price < summary.Price {
			summary.Price = sku.Price
			hasActive = true
		}
		summary.Stock += sku.Stock
	}
	return summary
}

// buildCreateSKUModels 创建商品时的 SKU 列表。
// 不传 skus 走旧接口：用商品 price/stock 生成一个默认 SKU。
func buildCreateSKUModels(inputs []dto.ProductSKUReq, legacyPrice string, legacyStock int) ([]model.ProductSKU, error) {
	if len(inputs) > 0 {
		return buildSKUList(nil, inputs, false)
	}
	if legacyStock < 0 {
		return nil, errs.New(errs.CodeStockInvalid, "")
	}
	price, err := utils.ParsePriceYuan(legacyPrice)
	if err != nil {
		return nil, errs.Wrap(err, errs.CodePriceInvalid, "")
	}
	return []model.ProductSKU{{
		SKUCode:   "DEFAULT",
		Spec:      "默认",
		Price:     price,
		Stock:     legacyStock,
		Status:    model.SKUStatusEnabled,
		IsDefault: true,
	}}, nil
}

// buildUpdatedSKUs 按后台提交的 SKU 列表合并已有 SKU；未提交的已有 SKU 保持原样。
func buildUpdatedSKUs(current []model.ProductSKU, inputs []dto.ProductSKUReq) ([]model.ProductSKU, error) {
	return buildSKUList(current, inputs, true)
}

// buildSKUList 合并并校验 SKU。allowExisting=false 时拒绝带 id 的入参，避免创建时覆盖别的商品 SKU。
func buildSKUList(
	current []model.ProductSKU,
	inputs []dto.ProductSKUReq,
	allowExisting bool,
) ([]model.ProductSKU, error) {
	final := make([]model.ProductSKU, len(current))
	copy(final, current)

	indexByID := make(map[uint64]int, len(final))
	for i := range final {
		indexByID[final[i].ID] = i
	}
	seenIDs := make(map[uint64]struct{}, len(inputs))
	incomingDefaultIdx := -1

	for i := range inputs {
		in := inputs[i]
		id := uint64(0)
		if in.ID != nil {
			id = *in.ID
		}

		idx := -1
		if id > 0 {
			if !allowExisting {
				return nil, errs.New(errs.CodeInvalidParam, "创建 SKU 时不能传 id")
			}
			if _, ok := seenIDs[id]; ok {
				return nil, errs.New(errs.CodeInvalidParam, "SKU id 重复")
			}
			seenIDs[id] = struct{}{}
			found, ok := indexByID[id]
			if !ok {
				return nil, errs.New(errs.CodeSKUNotFound, "")
			}
			idx = found
		} else {
			if len(final) >= maxSKUsPerProduct {
				return nil, errs.New(errs.CodeInvalidParam, "单个商品最多 20 个 SKU")
			}
			final = append(final, model.ProductSKU{Status: model.SKUStatusEnabled})
			idx = len(final) - 1
		}

		target := &final[idx]
		code := strings.TrimSpace(in.SKUCode)
		spec := strings.TrimSpace(in.Spec)
		if code == "" {
			return nil, errs.New(errs.CodeInvalidParam, "SKU 编码不能为空")
		}
		if spec == "" {
			return nil, errs.New(errs.CodeInvalidParam, "SKU 规格不能为空")
		}
		if utf8.RuneCountInString(code) > 64 {
			return nil, errs.New(errs.CodeInvalidParam, "SKU 编码不能超过 64 个字符")
		}
		if utf8.RuneCountInString(spec) > 100 {
			return nil, errs.New(errs.CodeInvalidParam, "SKU 规格不能超过 100 个字符")
		}
		if in.Stock < 0 {
			return nil, errs.New(errs.CodeStockInvalid, "")
		}
		price, err := utils.ParsePriceYuan(in.Price)
		if err != nil {
			return nil, errs.Wrap(err, errs.CodePriceInvalid, "")
		}
		if in.Status != nil && *in.Status != model.SKUStatusDisabled && *in.Status != model.SKUStatusEnabled {
			return nil, errs.New(errs.CodeInvalidParam, "SKU 状态非法")
		}

		target.SKUCode = code
		target.Spec = spec
		target.Price = price
		target.Stock = in.Stock
		if in.Status != nil {
			target.Status = *in.Status
		}
		if in.IsDefault != nil {
			target.IsDefault = *in.IsDefault
			if *in.IsDefault {
				if incomingDefaultIdx >= 0 {
					return nil, errs.New(errs.CodeInvalidParam, "只能有一个默认 SKU")
				}
				incomingDefaultIdx = idx
			}
		}
	}

	if len(final) > maxSKUsPerProduct {
		return nil, errs.New(errs.CodeInvalidParam, "单个商品最多 20 个 SKU")
	}

	active := 0
	for i := range final {
		if final[i].Status == model.SKUStatusEnabled {
			active++
		}
	}
	if active == 0 {
		return nil, errs.New(errs.CodeInvalidParam, "至少保留一个启用的 SKU")
	}

	if incomingDefaultIdx >= 0 {
		if final[incomingDefaultIdx].Status != model.SKUStatusEnabled {
			return nil, errs.New(errs.CodeInvalidParam, "默认 SKU 必须启用")
		}
		for i := range final {
			final[i].IsDefault = false
		}
		final[incomingDefaultIdx].IsDefault = true
	} else {
		defaultIdx := -1
		for i := range final {
			if !final[i].IsDefault {
				continue
			}
			if final[i].Status != model.SKUStatusEnabled {
				final[i].IsDefault = false
				continue
			}
			if defaultIdx >= 0 {
				final[i].IsDefault = false
				continue
			}
			defaultIdx = i
		}
		if defaultIdx < 0 {
			for i := range final {
				if final[i].Status == model.SKUStatusEnabled {
					final[i].IsDefault = true
					break
				}
			}
		}
	}

	codeSeen := make(map[string]struct{}, len(final))
	specSeen := make(map[string]struct{}, len(final))
	for i := range final {
		codeKey := strings.ToLower(final[i].SKUCode)
		if _, ok := codeSeen[codeKey]; ok {
			return nil, errs.New(errs.CodeSKUCodeExists, "")
		}
		codeSeen[codeKey] = struct{}{}

		specKey := strings.ToLower(final[i].Spec)
		if _, ok := specSeen[specKey]; ok {
			return nil, errs.New(errs.CodeSKUSpecExists, "")
		}
		specSeen[specKey] = struct{}{}
	}

	return final, nil
}

// applyLegacySKUUpdate 兼容旧接口：price/stock 只作用于唯一的启用 SKU。
func applyLegacySKUUpdate(
	current []model.ProductSKU,
	priceProvided bool,
	price int64,
	stock *int,
) ([]model.ProductSKU, error) {
	if stock != nil && *stock < 0 {
		return nil, errs.New(errs.CodeStockInvalid, "")
	}

	active := 0
	targetIdx := -1
	defaultIdx := -1
	for i := range current {
		if current[i].Status != model.SKUStatusEnabled {
			continue
		}
		active++
		if targetIdx < 0 {
			targetIdx = i
		}
		if current[i].IsDefault && defaultIdx < 0 {
			defaultIdx = i
		}
	}
	if active == 0 {
		return nil, errs.New(errs.CodeSKUOffShelf, "")
	}
	if active > 1 {
		return nil, errs.New(errs.CodeInvalidParam, "多 SKU 商品请通过 skus 更新价格和库存")
	}
	if defaultIdx >= 0 {
		targetIdx = defaultIdx
	}
	if priceProvided {
		current[targetIdx].Price = price
	}
	if stock != nil {
		current[targetIdx].Stock = *stock
	}
	return current, nil
}

// persistSKUs 落库最终 SKU 集合：id=0 新增，其余覆盖规格/价格/库存/状态/默认标记。
// locked_stock/sales 只能由订单链路修改，后台编辑不会覆盖它们。
func persistSKUs(
	ctx context.Context,
	skus repository.SKURepository,
	productID uint64,
	final []model.ProductSKU,
) error {
	for i := range final {
		sku := &final[i]
		if sku.ID == 0 {
			sku.ProductID = productID
			if err := skus.Create(ctx, sku); err != nil {
				return errs.Wrap(err, errs.CodeInternal, "创建 SKU 失败")
			}
			continue
		}
		if err := skus.UpdateByID(ctx, sku.ID, map[string]any{
			"sku_code":   sku.SKUCode,
			"spec":       sku.Spec,
			"price":      sku.Price,
			"stock":      sku.Stock,
			"status":     sku.Status,
			"is_default": sku.IsDefault,
		}); err != nil {
			return errs.Wrap(err, errs.CodeInternal, "更新 SKU 失败")
		}
	}
	return nil
}
