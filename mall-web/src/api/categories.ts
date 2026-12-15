/**
 * 分类接口：公开分类树，首页分类入口与商品筛选共用。
 */
import type { CategoryNode } from '@/types/api'
import { request } from './http'

export function fetchCategoryTree() {
  return request<CategoryNode[]>({ url: '/categories/tree', method: 'get' })
}
