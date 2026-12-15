/**
 * 结算幂等键。
 * 优先使用 crypto.randomUUID，并临时保存到 sessionStorage，保证同一标签页刷新后重试仍复用同一个键。
 */
const IDEMPOTENCY_KEY = 'mall_web_checkout_idempotency'

export function newIdempotencyKey(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return `web-${Date.now()}-${Math.random().toString(36).slice(2, 12)}`
}

/**
 * 同一标签页内刷新结算页时复用同一个键，避免网络丢包后重复建单。
 * 订单创建成功后由调用方清除。
 */
export function getOrCreateIdempotencyKey(): string {
  try {
    const existing = sessionStorage.getItem(IDEMPOTENCY_KEY)
    if (existing) return existing
    const key = newIdempotencyKey()
    sessionStorage.setItem(IDEMPOTENCY_KEY, key)
    return key
  } catch {
    return newIdempotencyKey()
  }
}

export function clearIdempotencyKey(): void {
  try {
    sessionStorage.removeItem(IDEMPOTENCY_KEY)
  } catch {
    // sessionStorage 不可用时只影响跨刷新复用。
  }
}
