/**
 * 后端 HTTP 接口的数据结构约定。
 *
 * - 所有响应都包在 ApiEnvelope 中，request() 负责解包 data 并统一抛错；
 * - 金额统一使用「元」字符串，前端展示前通过 formatPrice 格式化、参与计算前统一解析；
 * - 状态枚举与后端 model 保持一致：商品 0 下架 / 1 上架，订单 0 待支付 / 1 已支付 / 2 已取消 / 3 已发货 / 4 已完成。
 */
export interface ApiEnvelope<T> {
  code: number
  message: string
  data: T
  request_id?: string
}

export interface PageResult<T> {
  list: T[]
  total: number
  page: number
  size: number
}

export type ProductStatus = 0 | 1
export type OrderStatus = 0 | 1 | 2 | 3 | 4

export interface User {
  id: number
  username: string
  nickname: string
  email?: string
  status: 0 | 1
  role: 0 | 1
  created_at: string
}

export interface LoginPayload {
  username: string
  password: string
}

export interface LoginResult {
  token: string
  expires_at: string
  user: User
}

export interface RegisterPayload {
  username: string
  password: string
  nickname?: string
  email?: string
}

export interface CategoryNode {
  id: number
  parent_id: number
  name: string
  sort: number
  status: 0 | 1
  children: CategoryNode[]
}

export interface ProductSKU {
  id: number
  sku_code: string
  spec: string
  price: string
  stock: number
  sales: number
  status: ProductStatus
  is_default: boolean
}

export interface Product {
  id: number
  category_id: number
  category_name: string
  name: string
  description: string
  price: string
  stock: number
  sales: number
  cover_url: string
  status: ProductStatus
  skus?: ProductSKU[]
  default_sku_id?: number
  created_at: string
}

export interface FavoriteItem {
  id: number
  product_id: number
  product: Product
  created_at: string
}

export interface FavoriteStatus {
  product_id: number
  favorited: boolean
}

export type ProductSort = 'created_at' | 'price' | 'sales'

export interface ProductQuery {
  page?: number
  size?: number
  keyword?: string
  category_id?: number
  min_price?: string
  max_price?: string
  sort?: ProductSort
  order?: 'asc' | 'desc'
}

export interface CartItem {
  id: number
  product_id: number
  sku_id: number
  sku_code: string
  sku_spec: string
  product_name: string
  price: string
  quantity: number
  amount: string
  stock: number
  status: ProductStatus
  sku_status: ProductStatus
  available: boolean
  created_at: string
}

export interface OrderItem {
  id: number
  product_id: number
  sku_id: number
  sku_code: string
  sku_spec: string
  product_name: string
  price: string
  quantity: number
  amount: string
}

export interface Order {
  id: number
  order_no: string
  user_id: number
  total_amount: string
  original_amount: string
  discount_amount: string
  coupon_title: string
  status: OrderStatus
  status_text: string
  receiver_name: string
  receiver_phone: string
  receiver_address: string
  remark: string
  paid_at?: string | null
  items?: OrderItem[]
  created_at: string
}

export interface OrderQuery {
  page?: number
  size?: number
  status?: OrderStatus
}

export interface CreateOrderPayload {
  cart_item_ids: number[]
  /** 传地址簿 ID 时由后端生成收货快照；receiver_* 仍会携带（后端会忽略）。 */
  address_id?: number
  /** 选中的用户优惠券 ID（非优惠券模板 ID）；不传表示不使用优惠券。 */
  user_coupon_id?: number
  receiver_name: string
  receiver_phone: string
  receiver_address: string
  remark: string
}

/** 收货地址。 */
export interface Address {
  id: number
  receiver_name: string
  receiver_phone: string
  province: string
  city: string
  district: string
  detail: string
  is_default: boolean
  created_at: string
  updated_at: string
}

/** 新增/编辑地址请求体。is_default 表示「设为默认」的意图。 */
export interface AddressPayload {
  receiver_name: string
  receiver_phone: string
  province: string
  city: string
  district: string
  detail: string
  is_default: boolean
}

/** 优惠券模板（领券中心）。claimed 表示当前用户是否已经领过。 */
export interface Coupon {
  id: number
  title: string
  amount: string
  min_order_amount: string
  total_stock: number
  issued_count: number
  start_at: string
  end_at: string
  status: 0 | 1
  claimed: boolean
  created_at: string
}

export type MyCouponState = 'available' | 'used' | 'expired'

/** 当前用户持有的优惠券。id 是用户券 ID，下单时传 user_coupon_id。 */
export interface MyCoupon {
  id: number
  coupon_id: number
  title: string
  amount: string
  min_order_amount: string
  start_at: string
  end_at: string
  status: 0 | 1
  state: MyCouponState
  order_id?: number
  claimed_at: string
  used_at?: string
}
