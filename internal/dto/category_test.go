package dto_test

import (
	"testing"
	"time"

	"mall/internal/dto"
	"mall/internal/model"
)

func TestNewCategoryTree(t *testing.T) {
	list := []model.Category{
		{ID: 1, ParentID: 0, Name: "服装", Sort: 1},
		{ID: 2, ParentID: 0, Name: "数码", Sort: 2},
		{ID: 4, ParentID: 1, Name: "上衣", Sort: 1},
		{ID: 3, ParentID: 1, Name: "裤装", Sort: 2},
		{ID: 5, ParentID: 4, Name: "T恤", Sort: 1},
		{ID: 6, ParentID: 99, Name: "孤儿节点", Sort: 9}, // 父节点不存在
	}

	tree := dto.NewCategoryTree(list)
	if len(tree) != 3 {
		t.Fatalf("根节点数 = %d, want 3（含孤儿提升为根）", len(tree))
	}
	if tree[0].ID != 1 || tree[1].ID != 2 {
		t.Fatalf("根顺序 = [%d, %d], want [1, 2]（sort 升序）", tree[0].ID, tree[1].ID)
	}
	if len(tree[0].Children) != 2 {
		t.Fatalf("服装子节点数 = %d, want 2", len(tree[0].Children))
	}
	// 输入顺序是 id 4 → 3，应保持 sort 升序：4(上衣) 在 3(裤装) 前
	if tree[0].Children[0].ID != 4 || tree[0].Children[1].ID != 3 {
		t.Fatalf("子节点顺序 = [%d, %d], want [4, 3]", tree[0].Children[0].ID, tree[0].Children[1].ID)
	}
	if len(tree[0].Children[0].Children) != 1 || tree[0].Children[0].Children[0].ID != 5 {
		t.Fatalf("T恤 应挂在 上衣 下：%+v", tree[0].Children[0].Children)
	}
	if tree[2].ID != 6 {
		t.Fatalf("孤儿节点应提升为根，got id=%d", tree[2].ID)
	}
}

// TestNewCategoryTreeCycle 脏数据成环时不能无限递归。
func TestNewCategoryTreeCycle(t *testing.T) {
	list := []model.Category{
		{ID: 1, ParentID: 2, Name: "A"},
		{ID: 2, ParentID: 1, Name: "B"},
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		dto.NewCategoryTree(list)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("分类数据成环时 NewCategoryTree 发生死循环")
	}
}

func TestNewCategoryTreeEmpty(t *testing.T) {
	if tree := dto.NewCategoryTree(nil); tree == nil || len(tree) != 0 {
		t.Fatalf("空列表应返回空切片而不是 nil：%v", tree)
	}
}
