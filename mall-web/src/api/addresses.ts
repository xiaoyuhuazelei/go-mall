/**
 * 收货地址接口：全部按当前登录用户隔离。
 * 默认地址切换、删除默认地址后的默认提升都以后端事务为准。
 */
import type { Address, AddressPayload } from '@/types/api'
import { request } from './http'

export const addressApi = {
  list() {
    return request<Address[]>({ url: '/addresses', method: 'get' })
  },
  create(payload: AddressPayload) {
    return request<Address>({ url: '/addresses', method: 'post', data: payload })
  },
  update(id: number, payload: AddressPayload) {
    return request<null>({ url: `/addresses/${id}`, method: 'put', data: payload })
  },
  remove(id: number) {
    return request<null>({ url: `/addresses/${id}`, method: 'delete' })
  },
  setDefault(id: number) {
    return request<null>({ url: `/addresses/${id}/default`, method: 'patch' })
  },
}
