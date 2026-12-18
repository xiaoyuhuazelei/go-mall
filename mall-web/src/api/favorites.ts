/**
 * 用户收藏接口：收藏列表、商品详情页收藏状态与幂等收藏/取消。
 */
import type { FavoriteItem, FavoriteStatus, PageResult } from '@/types/api'
import { request } from './http'

export const favoriteApi = {
  list(params: { page?: number; size?: number } = {}) {
    return request<PageResult<FavoriteItem>>({ url: '/favorites', method: 'get', params })
  },
  status(productId: number) {
    return request<FavoriteStatus>({
      url: `/favorites/${productId}/status`,
      method: 'get',
    })
  },
  add(productId: number) {
    return request<FavoriteStatus>({
      url: '/favorites',
      method: 'post',
      data: { product_id: productId },
    })
  },
  remove(productId: number) {
    return request<FavoriteStatus>({
      url: `/favorites/${productId}`,
      method: 'delete',
    })
  },
}
