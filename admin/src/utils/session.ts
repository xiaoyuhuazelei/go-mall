import type { AdminUser } from '@/types/api'

const TOKEN_KEY = 'mall_admin_token'
const USER_KEY = 'mall_admin_user'

export const UNAUTHORIZED_EVENT = 'mall-admin:unauthorized'

export function getStoredToken(): string {
  try {
    return localStorage.getItem(TOKEN_KEY) || ''
  } catch {
    return ''
  }
}

export function getStoredUser(): AdminUser | null {
  try {
    const raw = localStorage.getItem(USER_KEY)
    return raw ? (JSON.parse(raw) as AdminUser) : null
  } catch {
    return null
  }
}

export function setStoredSession(token: string, user: AdminUser): void {
  try {
    localStorage.setItem(TOKEN_KEY, token)
    localStorage.setItem(USER_KEY, JSON.stringify(user))
  } catch {
    // localStorage 不可用时本次会话仍可正常使用，只是刷新后需要重新登录。
  }
}

export function setStoredUser(user: AdminUser): void {
  try {
    localStorage.setItem(USER_KEY, JSON.stringify(user))
  } catch {
    // 同上，忽略存储异常。
  }
}

export function clearStoredSession(): void {
  try {
    localStorage.removeItem(TOKEN_KEY)
    localStorage.removeItem(USER_KEY)
  } catch {
    // 忽略存储异常。
  }
}
