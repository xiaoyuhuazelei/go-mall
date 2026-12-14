package utils

import (
	"fmt"
	"strconv"
	"strings"
)

// ParsePriceYuan 把「元」字符串转成「分」，最多两位小数。
func ParsePriceYuan(raw string) (int64, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return 0, fmt.Errorf("utils: 价格不能为空")
	}

	parts := strings.Split(value, ".")
	if len(parts) > 2 {
		return 0, fmt.Errorf("utils: 价格格式不正确")
	}

	yuan, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || yuan < 0 {
		return 0, fmt.Errorf("utils: 价格格式不正确")
	}

	var cents int64
	if len(parts) == 2 {
		fraction := parts[1]
		if len(fraction) == 0 || len(fraction) > 2 {
			return 0, fmt.Errorf("utils: 价格最多两位小数")
		}
		for len(fraction) < 2 {
			fraction += "0"
		}
		cents, err = strconv.ParseInt(fraction, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("utils: 价格格式不正确")
		}
	}
	return yuan*100 + cents, nil
}

// FormatPrice 把「分」格式化成两位小数的「元」字符串。
func FormatPrice(cents int64) string {
	if cents < 0 {
		cents = 0
	}
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}
