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

export type UserStatus = 0 | 1
export type UserRole = 0 | 1
export type ProductStatus = 0 | 1
export type OrderStatus = 0 | 1 | 2 | 3 | 4
export type CouponStatus = 0 | 1

export interface LoginPayload {
  username: string
  password: string
}

export interface AdminUser {
  id: number
  username: string
  nickname: string
  email?: string
  status: UserStatus
  role: UserRole
  created_at: string
}

export interface LoginResult {
  token: string
  expires_at: string
  user: AdminUser
}

export interface CategoryNode {
  id: number
  parent_id: number
  name: string
  sort: number
  status: 0 | 1
  children: CategoryNode[]
}

export interface Category {
  id: number
  parent_id: number
  name: string
  sort: number
  status: 0 | 1
  created_at: string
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

export interface ProductSKUPayload {
  id?: number
  sku_code: string
  spec: string
  price: string
  stock: number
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

export interface ProductPayload {
  category_id: number
  name: string
  description: string
  price?: string
  stock?: number
  skus?: ProductSKUPayload[]
  cover_url: string
}

export type ProductUpdatePayload = Partial<ProductPayload>

export interface ProductQuery {
  page?: number
  size?: number
  keyword?: string
  category_id?: number
  status?: ProductStatus
  min_price?: string
  max_price?: string
  sort?: string
  order?: 'asc' | 'desc'
}

export interface CategoryPayload {
  parent_id?: number
  name?: string
  sort?: number
  status?: 0 | 1
}

export interface UserQuery {
  page?: number
  size?: number
  keyword?: string
  status?: UserStatus
  role?: UserRole
}

export interface OrderItem {
  id?: number
  product_id: number
  sku_id?: number
  sku_code?: string
  sku_spec?: string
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
  keyword?: string
  user_id?: number
}

export interface Coupon {
  id: number
  title: string
  amount: string
  min_order_amount: string
  total_stock: number
  issued_count: number
  start_at: string
  end_at: string
  status: CouponStatus
  claimed: boolean
  created_at: string
}

export interface CouponQuery {
  page?: number
  size?: number
  keyword?: string
  status?: CouponStatus
}

export interface CouponCreatePayload {
  title: string
  amount: string
  min_order_amount: string
  total_stock: number
  start_at: string
  end_at: string
}

export interface DashboardOverview {
  user_total: number
  user_active: number
  user_admins: number
  product_total: number
  product_on_shelf: number
  product_off_shelf: number
  order_total: number
  order_pending: number
  order_paid: number
  order_canceled: number
  order_shipped: number
  order_completed: number
  sales_amount: string
  today_order_total: number
  today_sales_amount: string
  recent_orders: Order[]
  generated_at: string
}
