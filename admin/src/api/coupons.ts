import type {
  Coupon,
  CouponCreatePayload,
  CouponQuery,
  CouponStatus,
  PageResult,
} from '@/types/api'
import { request } from './http'

export function fetchCoupons(params: CouponQuery = {}) {
  return request<PageResult<Coupon>>({ url: '/admin/coupons', method: 'get', params })
}

export function createCoupon(payload: CouponCreatePayload) {
  return request<Coupon>({ url: '/admin/coupons', method: 'post', data: payload })
}

export function updateCouponStatus(id: number, status: CouponStatus) {
  return request<void>({
    url: `/admin/coupons/${id}/status`,
    method: 'patch',
    data: { status },
  })
}
