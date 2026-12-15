/**
 * 优惠券接口：领券中心、我的优惠券与领取。
 * 领取结果只返回成功/失败，页面领取后重新拉取列表以展示最新 claimed 与库存。
 */
import type { Coupon, MyCoupon } from '@/types/api'
import { request } from './http'

export const couponApi = {
  list() {
    return request<Coupon[]>({ url: '/coupons', method: 'get' })
  },
  mine() {
    return request<MyCoupon[]>({ url: '/coupons/mine', method: 'get' })
  },
  claim(id: number) {
    return request<null>({ url: `/coupons/${id}/claim`, method: 'post' })
  },
}
