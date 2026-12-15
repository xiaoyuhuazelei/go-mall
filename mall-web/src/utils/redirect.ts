/**
 * 只接受站内路径，避免登录后的 redirect 参数被用来跳转到外部站点。
 */
export function safeRedirect(raw: unknown): string {
  const value = Array.isArray(raw) ? raw[0] : raw
  if (typeof value !== 'string') return '/'
  const target = value.trim()
  if (!target.startsWith('/') || target.startsWith('//')) return '/'
  if (target.includes('\\') || /[\u0000-\u001f]/.test(target)) return '/'
  return target
}

/**
 * 把 redirect 带到注册/登录链接上。没有有效目标时不生成多余参数。
 */
export function redirectLinkQuery(raw: unknown): Record<string, string> {
  const target = safeRedirect(raw)
  return target === '/' ? {} : { redirect: target }
}
