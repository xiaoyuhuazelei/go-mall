package service

import (
	"reflect"
	"testing"

	"mall/internal/model"
)

func TestExpandCategoryIDs(t *testing.T) {
	// 数码(1) → 手机(2) → 安卓(3)
	//         → 电脑(4)
	// 服装(5)（无关分类）
	all := []model.Category{
		{ID: 1, ParentID: 0},
		{ID: 2, ParentID: 1},
		{ID: 3, ParentID: 2},
		{ID: 4, ParentID: 1},
		{ID: 5, ParentID: 0},
	}

	cases := []struct {
		name   string
		root   uint64
		expect []uint64
	}{
		{"父分类包含所有子孙", 1, []uint64{1, 2, 3, 4}},
		{"中间层只包含自己这一支", 2, []uint64{2, 3}},
		{"叶子只返回自己", 3, []uint64{3}},
		{"不存在的分类返回自身", 99, []uint64{99}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := expandCategoryIDs(all, c.root)
			if !reflect.DeepEqual(got, c.expect) {
				t.Fatalf("expandCategoryIDs(%d) = %v, want %v", c.root, got, c.expect)
			}
		})
	}
}

// TestExpandCategoryIDsCycle 脏数据成环时不能死循环。
func TestExpandCategoryIDsCycle(t *testing.T) {
	all := []model.Category{
		{ID: 1, ParentID: 2},
		{ID: 2, ParentID: 1},
	}

	got := expandCategoryIDs(all, 1)
	if len(got) != 2 {
		t.Fatalf("成环数据应只展开一次，got %v", got)
	}
}
