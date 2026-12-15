/**
 * 订单接口：列表、详情、创建、模拟支付与取消。
 * create 额外携带 Idempotency-Key，避免网络重试产生重复订单。
 */
import type { CreateOrderPayload, Order, OrderQuery, PageResult } from '@/types/api'
import { request } from './http'

export const orderApi = {
  list(params: OrderQuery = {}) {
    return request<PageResult<Order>>({ url: '/orders', method: 'get', params })
  },
  get(id: number) {
    return request<Order>({ url: `/orders/${id}`, method: 'get' })
  },
  /** 创建订单；同一个 idempotencyKey 重试时后端返回同一笔订单。 */
  create(payload: CreateOrderPayload, idempotencyKey: string) {
    return request<Order>({
      url: '/orders',
      method: 'post',
      data: payload,
      headers: { 'Idempotency-Key': idempotencyKey },
    })
  },
  pay(id: number) {
    return request<null>({ url: `/orders/${id}/pay`, method: 'post' })
  },
  cancel(id: number) {
    return request<null>({ url: `/orders/${id}/cancel`, method: 'post' })
  },
  /** 确认收货：已发货 → 已完成。 */
  confirm(id: number) {
    return request<null>({ url: `/orders/${id}/confirm`, method: 'post' })
  },
}
