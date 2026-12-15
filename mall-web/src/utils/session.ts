/**
 * 登录会话在 localStorage 中的读写封装。
 * 存储不可用时降级为内存会话；401 通过 UNAUTHORIZED_EVENT 通知 main.ts 清理并回到登录页。
 */
import type { User } from '@/types/api'

const TOKEN_KEY = 'mall_web_token'
const USER_KEY = 'mall_web_user'

export const UNAUTHORIZED_EVENT = 'mall-web:unauthorized'

export function getStoredToken(): string {
  try {
    return localStorage.getItem(TOKEN_KEY) || ''
  } catch {
    return ''
  }
}

export function getStoredUser(): User | null {
  try {
    const raw = localStorage.getItem(USER_KEY)
    return raw ? (JSON.parse(raw) as User) : null
  } catch {
    return null
  }
}

export function setStoredSession(token: string, user: User): void {
  try {
    localStorage.setItem(TOKEN_KEY, token)
    localStorage.setItem(USER_KEY, JSON.stringify(user))
  } catch {
    // localStorage 不可用时本次会话仍可使用，只是刷新后需要重新登录。
  }
}

export function setStoredUser(user: User): void {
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
