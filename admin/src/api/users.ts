import type {
  AdminUser,
  PageResult,
  UserQuery,
  UserRole,
  UserStatus,
} from '@/types/api'
import { request } from './http'

export function fetchUsers(params: UserQuery = {}) {
  return request<PageResult<AdminUser>>({ url: '/users', method: 'get', params })
}

export function fetchUser(id: number) {
  return request<AdminUser>({ url: `/users/${id}`, method: 'get' })
}

export function updateUserStatus(id: number, status: UserStatus) {
  return request<void>({
    url: `/users/${id}/status`,
    method: 'patch',
    data: { status },
  })
}

export function updateUserRole(id: number, role: UserRole) {
  return request<void>({
    url: `/users/${id}/role`,
    method: 'patch',
    data: { role },
  })
}
