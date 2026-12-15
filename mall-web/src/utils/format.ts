/**
 * 展示层格式化：金额、日期、用户/商品首字母与订单状态色。
 * 接口金额统一是「元」字符串，这里统一解析与展示，避免各页面重复处理。
 */
import type { OrderStatus } from '@/types/api'

export function parsePrice(value: string | number | null | undefined): number {
  if (typeof value === 'number') return Number.isFinite(value) ? value : 0
  const parsed = Number(value)
  return Number.isFinite(parsed) ? parsed : 0
}

export function formatPrice(value: string | number | null | undefined): string {
  return `¥${parsePrice(value).toLocaleString('zh-CN', {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })}`
}

export function formatDate(value?: string | null, withTime = true): string {
  if (!value) return '—'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value

  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  if (!withTime) return `${year}.${month}.${day}`

  const hours = String(date.getHours()).padStart(2, '0')
  const minutes = String(date.getMinutes()).padStart(2, '0')
  return `${year}.${month}.${day} ${hours}:${minutes}`
}

export function firstChar(value: string | null | undefined): string {
  const trimmed = (value || '').trim()
  return trimmed ? trimmed.slice(0, 1).toUpperCase() : 'M'
}

export type OrderTone = 'pending' | 'paid' | 'canceled' | 'shipped' | 'completed'

export function orderTone(status: OrderStatus): OrderTone {
  if (status === 1) return 'paid'
  if (status === 2) return 'canceled'
  if (status === 3) return 'shipped'
  if (status === 4) return 'completed'
  return 'pending'
}

export function formatSales(value: number): string {
  if (value >= 10000) return `${(value / 10000).toFixed(1)} 万`
  return String(value)
}
