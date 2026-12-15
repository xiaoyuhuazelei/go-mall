/**
 * 账号接口：登录、注册、当前用户资料。
 * 登录成功后由 auth store 负责持久化 token 与用户信息。
 */
import type { LoginPayload, LoginResult, RegisterPayload, User } from '@/types/api'
import { request } from './http'

export const authApi = {
  login(payload: LoginPayload) {
    return request<LoginResult>({ url: '/auth/login', method: 'post', data: payload })
  },
  register(payload: RegisterPayload) {
    return request<User>({ url: '/users', method: 'post', data: payload })
  },
  profile() {
    return request<User>({ url: '/profile', method: 'get' })
  },
}
