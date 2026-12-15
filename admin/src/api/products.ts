import type {
  PageResult,
  Product,
  ProductPayload,
  ProductQuery,
  ProductStatus,
  ProductUpdatePayload,
} from '@/types/api'
import { request } from './http'

export function fetchProducts(params: ProductQuery = {}) {
  return request<PageResult<Product>>({ url: '/admin/products', method: 'get', params })
}

export function createProduct(payload: ProductPayload) {
  return request<Product>({ url: '/products', method: 'post', data: payload })
}

export function updateProduct(id: number, payload: ProductUpdatePayload) {
  return request<void>({ url: `/products/${id}`, method: 'put', data: payload })
}

export function updateProductStatus(id: number, status: ProductStatus) {
  return request<void>({
    url: `/products/${id}/status`,
    method: 'patch',
    data: { status },
  })
}

export function deleteProduct(id: number) {
  return request<void>({ url: `/products/${id}`, method: 'delete' })
}
