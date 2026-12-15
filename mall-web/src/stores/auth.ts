/**
 * 会话状态：token、当前用户和登录/注册动作。
 * token 是是否已登录的唯一依据；localStorage 只负责跨刷新持久化。
 */
import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { authApi } from '@/api/auth'
import type { LoginPayload, LoginResult, RegisterPayload, User } from '@/types/api'
import {
  clearStoredSession,
  getStoredToken,
  getStoredUser,
  setStoredSession,
  setStoredUser,
} from '@/utils/session'

export const useAuthStore = defineStore('auth', () => {
  const token = ref(getStoredToken())
  const user = ref<User | null>(getStoredUser())
  const profileLoaded = ref(Boolean(user.value))

  const isAuthenticated = computed(() => Boolean(token.value))
  const displayName = computed(() => user.value?.nickname || user.value?.username || '访客')

  function applyLogin(result: LoginResult): void {
    token.value = result.token
    user.value = result.user
    profileLoaded.value = true
    setStoredSession(result.token, result.user)
  }

  /** 登录并持久化 token/用户；成功后 App.vue 的登录态 watcher 会预加载购物车。 */
  async function login(payload: LoginPayload): Promise<LoginResult> {
    const result = await authApi.login(payload)
    applyLogin(result)
    return result
  }

  /** 注册只创建账号；是否自动登录由注册页决定，便于单独处理「注册成功但登录失败」。 */
  async function register(payload: RegisterPayload): Promise<User> {
    return authApi.register(payload)
  }

  async function fetchProfile(): Promise<User> {
    const profile = await authApi.profile()
    user.value = profile
    profileLoaded.value = true
    setStoredUser(profile)
    return profile
  }

  /** 有 token 但缺用户信息时补拉 profile；401 会由 http 层统一清理会话。 */
  async function ensureProfile(): Promise<User | null> {
    if (profileLoaded.value && user.value) return user.value
    if (!token.value) return null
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
    displayName,
    profileLoaded,
    login,
    register,
    fetchProfile,
    ensureProfile,
    logout,
  }
})
