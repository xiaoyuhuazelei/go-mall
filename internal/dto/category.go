package dto

import (
	"time"

	"mall/internal/model"
)

// CreateCategoryReq 创建分类。
type CreateCategoryReq struct {
	ParentID uint64 `json:"parent_id"`
	Name     string `json:"name" binding:"required,max=32"`
	Sort     int    `json:"sort"`
}

// UpdateCategoryReq 更新分类，指针字段区分「未传」与「传零值」。
type UpdateCategoryReq struct {
	ParentID *uint64 `json:"parent_id"` // 传 0 表示移到顶级
	Name     *string `json:"name" binding:"omitempty,max=32"`
	Sort     *int    `json:"sort"`
	Status   *int8   `json:"status" binding:"omitempty,oneof=0 1"`
}

// CategoryTreeResp 分类树节点。
type CategoryTreeResp struct {
	ID       uint64             `json:"id"`
	ParentID uint64             `json:"parent_id"`
	Name     string             `json:"name"`
	Sort     int                `json:"sort"`
	Status   int8               `json:"status"`
	Children []CategoryTreeResp `json:"children"`
}

// NewCategoryTree 把扁平分类列表组装成树。
//
// 输入已按 sort, id 升序，子节点顺序因此与列表一致；
// 父节点缺失的「孤儿」会被提升为根，避免整棵子树凭空消失；
// 数据若被外部改出环，visited 兜底避免无限递归。
func NewCategoryTree(list []model.Category) []CategoryTreeResp {
	if len(list) == 0 {
		return []CategoryTreeResp{}
	}

	byID := make(map[uint64]*model.Category, len(list))
	children := make(map[uint64][]uint64, len(list))
	roots := make([]uint64, 0, len(list))

	for i := range list {
		byID[list[i].ID] = &list[i]
	}
	for i := range list {
		c := &list[i]
		if c.ParentID != 0 {
			if _, ok := byID[c.ParentID]; ok {
				children[c.ParentID] = append(children[c.ParentID], c.ID)
				continue
			}
		}
		roots = append(roots, c.ID)
	}

	var build func(id uint64, visited map[uint64]bool) CategoryTreeResp
	build = func(id uint64, visited map[uint64]bool) CategoryTreeResp {
		c := byID[id]
		node := CategoryTreeResp{
			ID:       c.ID,
			ParentID: c.ParentID,
			Name:     c.Name,
			Sort:     c.Sort,
			Status:   c.Status,
			Children: make([]CategoryTreeResp, 0, len(children[id])),
		}
		visited[id] = true
		for _, childID := range children[id] {
			if visited[childID] {
				continue
			}
			node.Children = append(node.Children, build(childID, visited))
		}
		delete(visited, id)
		return node
	}

	out := make([]CategoryTreeResp, 0, len(roots))
	for _, id := range roots {
		out = append(out, build(id, make(map[uint64]bool)))
	}
	return out
}

// CategoryResp 分类响应。
type CategoryResp struct {
	ID        uint64    `json:"id"`
	ParentID  uint64    `json:"parent_id"`
	Name      string    `json:"name"`
	Sort      int       `json:"sort"`
	Status    int8      `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

func NewCategoryResp(category *model.Category) CategoryResp {
	if category == nil {
		return CategoryResp{}
	}
	return CategoryResp{
		ID:        category.ID,
		ParentID:  category.ParentID,
		Name:      category.Name,
		Sort:      category.Sort,
		Status:    category.Status,
		CreatedAt: category.CreatedAt,
	}
}

func NewCategoryRespList(list []model.Category) []CategoryResp {
	out := make([]CategoryResp, 0, len(list))
	for i := range list {
		out = append(out, NewCategoryResp(&list[i]))
	}
	return out
}
