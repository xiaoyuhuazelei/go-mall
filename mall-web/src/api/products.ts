/**
 * 公开商品接口：列表检索、筛选排序与商品详情。
 */
import type { PageResult, Product, ProductQuery } from '@/types/api'
import { request } from './http'

export function fetchProducts(params: ProductQuery = {}) {
  return request<PageResult<Product>>({ url: '/products', method: 'get', params })
}

export function fetchProduct(id: number) {
  return request<Product>({ url: `/products/${id}`, method: 'get' })
}
