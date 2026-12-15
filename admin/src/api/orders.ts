import type { Order, OrderQuery, PageResult } from '@/types/api'
import { request } from './http'

export function fetchOrders(params: OrderQuery = {}) {
  return request<PageResult<Order>>({ url: '/admin/orders', method: 'get', params })
}

export function fetchOrder(id: number) {
  return request<Order>({ url: `/admin/orders/${id}`, method: 'get' })
}
