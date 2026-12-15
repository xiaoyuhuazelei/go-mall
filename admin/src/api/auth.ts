import type { AdminUser, LoginPayload, LoginResult } from '@/types/api'
import { request } from './http'

export const authApi = {
  login(payload: LoginPayload) {
    return request<LoginResult>({ url: '/auth/login', method: 'post', data: payload })
  },
  profile() {
    return request<AdminUser>({ url: '/profile', method: 'get' })
  },
}
