import axios, { type AxiosRequestConfig } from 'axios'
import type { ApiEnvelope } from '@/types/api'
import { clearStoredSession, getStoredToken, UNAUTHORIZED_EVENT } from '@/utils/session'

export class ApiError extends Error {
  readonly code?: number
  readonly status?: number

  constructor(message: string, code?: number, status?: number) {
    super(message)
    this.name = 'ApiError'
    this.code = code
    this.status = status
  }
}

const http = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL || '/api/v1',
  timeout: 15000,
  headers: { 'Content-Type': 'application/json' },
})

http.interceptors.request.use((config) => {
  const token = getStoredToken()
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

function statusMessage(status?: number): string {
  switch (status) {
    case 400:
      return '请求参数有误'
    case 401:
      return '登录已过期，请重新登录'
    case 403:
      return '没有权限执行该操作'
    case 404:
      return '请求的资源不存在'
    case 409:
      return '请求冲突，请刷新后重试'
    case 429:
      return '请求过于频繁，请稍后再试'
    default:
      return status && status >= 500 ? '服务器内部错误' : '网络异常，请稍后重试'
  }
}

function notifyUnauthorized(): void {
  clearStoredSession()
  window.dispatchEvent(new Event(UNAUTHORIZED_EVENT))
}

/** 统一请求封装：自动携带 token，解包 { code, message, data }，并归一化错误。 */
export async function request<T>(config: AxiosRequestConfig): Promise<T> {
  try {
    const response = await http.request<ApiEnvelope<T>>(config)
    const body = response.data
    if (body && body.code !== 0) {
      throw new ApiError(body.message || '请求失败', body.code, response.status)
    }
    return body.data
  } catch (error) {
    if (error instanceof ApiError) throw error

    if (axios.isAxiosError(error)) {
      const status = error.response?.status
      const body = error.response?.data as ApiEnvelope<unknown> | undefined
      if (status === 401 && getStoredToken()) {
        notifyUnauthorized()
      }
      throw new ApiError(body?.message || statusMessage(status), body?.code, status)
    }

    throw new ApiError('请求失败，请稍后重试')
  }
}

export default http
