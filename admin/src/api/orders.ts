import type { Order, OrderQuery, PageResult } from '@/types/api'
import { request } from './http'

export function fetchOrders(params: OrderQuery = {}) {
  return request<PageResult<Order>>({ url: '/admin/orders', method: 'get', params })
}

export function fetchOrder(id: number) {
  return request<Order>({ url: `/admin/orders/${id}`, method: 'get' })
}

/** 发货：只有已支付订单可以发货，重复发货后端返回状态冲突。 */
export function shipOrder(id: number) {
  return request<null>({ url: `/admin/orders/${id}/ship`, method: 'post' })
}
