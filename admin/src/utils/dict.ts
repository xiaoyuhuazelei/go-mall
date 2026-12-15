import type { CouponStatus, OrderStatus, ProductStatus, UserRole, UserStatus } from '@/types/api'

export type TagType = 'primary' | 'success' | 'info' | 'warning' | 'danger'

interface StatusMeta {
  label: string
  tag: TagType
}

export const PRODUCT_STATUS_META: Record<ProductStatus, StatusMeta> = {
  0: { label: '已下架', tag: 'info' },
  1: { label: '在售', tag: 'success' },
}

export const ORDER_STATUS_META: Record<OrderStatus, StatusMeta> = {
  0: { label: '待支付', tag: 'warning' },
  1: { label: '已支付', tag: 'success' },
  2: { label: '已取消', tag: 'info' },
  3: { label: '已发货', tag: 'primary' },
  4: { label: '已完成', tag: 'success' },
}

export const USER_STATUS_META: Record<UserStatus, StatusMeta> = {
  0: { label: '已禁用', tag: 'danger' },
  1: { label: '正常', tag: 'success' },
}

export const USER_ROLE_META: Record<UserRole, StatusMeta> = {
  0: { label: '普通用户', tag: 'info' },
  1: { label: '管理员', tag: 'primary' },
}

export const COUPON_STATUS_META: Record<CouponStatus, StatusMeta> = {
  0: { label: '已停发', tag: 'info' },
  1: { label: '发放中', tag: 'success' },
}
