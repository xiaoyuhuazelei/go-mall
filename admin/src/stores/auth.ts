import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { authApi } from '@/api/auth'
import type { AdminUser, LoginPayload, LoginResult } from '@/types/api'
import {
  clearStoredSession,
  getStoredToken,
  getStoredUser,
  setStoredSession,
  setStoredUser,
} from '@/utils/session'

export const useAuthStore = defineStore('auth', () => {
  const token = ref(getStoredToken())
  const user = ref<AdminUser | null>(getStoredUser())
  const profileLoaded = ref(false)

  const isAuthenticated = computed(() => Boolean(token.value))
  const isAdmin = computed(() => user.value?.role === 1)
  const displayName = computed(() => user.value?.nickname || user.value?.username || '管理员')

  function applyLogin(result: LoginResult): void {
    token.value = result.token
    user.value = result.user
    profileLoaded.value = true
    setStoredSession(result.token, result.user)
  }

  async function login(payload: LoginPayload): Promise<LoginResult> {
    const result = await authApi.login(payload)
    if (result.user.role !== 1) {
      throw new Error('该账号没有管理员权限')
    }
    applyLogin(result)
    return result
  }

  async function fetchProfile(): Promise<AdminUser> {
    const profile = await authApi.profile()
    if (profile.role !== 1) {
      logout()
      throw new Error('该账号没有管理员权限')
    }
    user.value = profile
    profileLoaded.value = true
    setStoredUser(profile)
    return profile
  }

  /** 页面刷新后校验一次 token 与最新角色，避免旧 token 继续停留在后台。 */
  async function ensureProfile(): Promise<AdminUser> {
    if (profileLoaded.value && user.value) return user.value
    return fetchProfile()
  }

  function logout(): void {
    token.value = ''
    user.value = null
    profileLoaded.value = false
    clearStoredSession()
  }

  return {
    token,
    user,
    isAuthenticated,
    isAdmin,
    displayName,
    login,
    fetchProfile,
    ensureProfile,
    logout,
  }
})
