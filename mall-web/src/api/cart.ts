/**
 * 购物车接口：全部要求登录，由 http 拦截器自动携带 token。
 */
import type { CartItem } from '@/types/api'
import { request } from './http'

export const cartApi = {
  list() {
    return request<CartItem[]>({ url: '/cart', method: 'get' })
  },
  add(productId: number, quantity: number) {
    return request<CartItem>({
      url: '/cart/items',
      method: 'post',
      data: { product_id: productId, quantity },
    })
  },
  updateQuantity(id: number, quantity: number) {
    return request<null>({
      url: `/cart/items/${id}`,
      method: 'put',
      data: { quantity },
    })
  },
  remove(id: number) {
    return request<null>({ url: `/cart/items/${id}`, method: 'delete' })
  },
  clear() {
    return request<null>({ url: '/cart', method: 'delete' })
  },
}
