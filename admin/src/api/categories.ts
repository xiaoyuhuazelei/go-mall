import type { CategoryNode, CategoryPayload } from '@/types/api'
import { request } from './http'

export function fetchCategoryTree() {
  return request<CategoryNode[]>({ url: '/categories/tree', method: 'get' })
}

export function createCategory(payload: CategoryPayload) {
  return request<unknown>({ url: '/categories', method: 'post', data: payload })
}

export function updateCategory(id: number, payload: CategoryPayload) {
  return request<void>({ url: `/categories/${id}`, method: 'put', data: payload })
}

export function deleteCategory(id: number) {
  return request<void>({ url: `/categories/${id}`, method: 'delete' })
}
