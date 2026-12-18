<script setup lang="ts">
/**
 * 我的订单页：按状态筛选、分页，并支持演示支付/取消。
 * 状态筛选条件放在 URL query，支持刷新和从个人中心带参跳转。
 */
import { ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { getErrorMessage } from '@/api/http'
import { orderApi } from '@/api/orders'
import AppIcon from '@/components/AppIcon.vue'
import AppPagination from '@/components/AppPagination.vue'
import EmptyState from '@/components/EmptyState.vue'
import LoadingBlock from '@/components/LoadingBlock.vue'
import OrderStatusBadge from '@/components/OrderStatusBadge.vue'
import { useToastStore } from '@/stores/toast'
import type { Order, OrderQuery, OrderStatus } from '@/types/api'
import { formatDate, formatPrice } from '@/utils/format'

const PAGE_SIZE = 6
const mockPayEnabled = import.meta.env.VITE_MOCK_PAY_ENABLED !== 'false'

const route = useRoute()
const router = useRouter()
const toast = useToastStore()

const orders = ref<Order[]>([])
const total = ref(0)
const loading = ref(true)
const error = ref('')
const status = ref<OrderStatus | null>(null)
const page = ref(1)
const payingId = ref<number | null>(null)
const cancelingId = ref<number | null>(null)
const confirmingId = ref<number | null>(null)
// 切 tab / 翻页可能连续发请求，用序号保证只接收最后一次响应。
let requestSequence = 0

const tabs: { label: string; value: OrderStatus | null }[] = [
  { label: '全部订单', value: null },
  { label: '待支付', value: 0 },
  { label: '已支付', value: 1 },
  { label: '已发货', value: 3 },
  { label: '已完成', value: 4 },
  { label: '已取消', value: 2 },
]

function queryString(value: unknown): string {
  if (typeof value === 'string') return value
  if (Array.isArray(value) && typeof value[0] === 'string') return value[0]
  return ''
}

function parseStatus(): OrderStatus | null {
  const value = Number(queryString(route.query.status))
  if (Number.isInteger(value) && value >= 0 && value <= 4) {
    return value as OrderStatus
  }
  return null
}

function parsePage(): number {
  const value = Number(queryString(route.query.page))
  return Number.isInteger(value) && value > 0 ? value : 1
}

function pushQuery(nextStatus: OrderStatus | null, nextPage = 1): void {
  const query: Record<string, string> = {}
  if (nextStatus !== null) query.status = String(nextStatus)
  if (nextPage > 1) query.page = String(nextPage)
  void router.push({ name: 'orders', query })
}

function syncFromQuery(): void {
  status.value = parseStatus()
  page.value = parsePage()
}

async function loadOrders(): Promise<void> {
  const currentSequence = ++requestSequence
  loading.value = true
  error.value = ''

  const params: OrderQuery = {
    page: page.value,
    size: PAGE_SIZE,
  }
  if (status.value !== null) params.status = status.value

  try {
    const result = await orderApi.list(params)
    if (currentSequence !== requestSequence) return
    orders.value = result.list
    total.value = result.total
  } catch (err) {
    if (currentSequence !== requestSequence) return
    orders.value = []
    total.value = 0
    error.value = getErrorMessage(err)
  } finally {
    if (currentSequence === requestSequence) loading.value = false
  }
}

// 切状态时回到第一页，避免停留在旧筛选不存在的页码。
function changeTab(nextStatus: OrderStatus | null): void {
  pushQuery(nextStatus, 1)
}

// 支付/取消都先二次确认；操作成功后重新加载当前筛选下的列表。
async function payOrder(order: Order): Promise<void> {
  if (!mockPayEnabled) return
  if (!window.confirm(`确认支付 ${formatPrice(order.total_amount)} 吗？当前为演示支付，不会产生真实扣款。`)) {
    return
  }
  payingId.value = order.id
  try {
    await orderApi.pay(order.id)
    toast.success('支付成功，订单已完成支付')
    await loadOrders()
  } catch (err) {
    toast.error(getErrorMessage(err))
  } finally {
    payingId.value = null
  }
}

async function cancelOrder(order: Order): Promise<void> {
  if (!window.confirm('确认取消这笔订单吗？取消后无法恢复。')) return
  cancelingId.value = order.id
  try {
    await orderApi.cancel(order.id)
    toast.success('订单已取消')
    await loadOrders()
  } catch (err) {
    toast.error(getErrorMessage(err))
  } finally {
    cancelingId.value = null
  }
}

async function confirmReceipt(order: Order): Promise<void> {
  if (!window.confirm('确认已经收到商品了吗？确认后订单将完成。')) return
  confirmingId.value = order.id
  try {
    await orderApi.confirm(order.id)
    toast.success('已确认收货，订单完成')
    await loadOrders()
  } catch (err) {
    toast.error(getErrorMessage(err))
  } finally {
    confirmingId.value = null
  }
}

// 地址栏 query 是筛选状态的唯一来源；前进/后退和外部带参跳转都靠它触发表格刷新。
watch(
  () => route.query,
  () => {
    syncFromQuery()
    void loadOrders()
  },
  { immediate: true },
)
</script>

<template>
  <div class="orders-page page">
    <div class="container">
      <div class="page-head">
        <div>
          <span class="eyebrow">Your orders</span>
          <h1>我的订单</h1>
          <p>每一笔下单都会留在这里。待支付的订单记得回来完成支付。</p>
        </div>
        <RouterLink :to="{ name: 'products' }" class="btn btn--ghost btn--sm">
          继续逛逛
          <AppIcon name="arrow-right" :size="15" />
        </RouterLink>
      </div>

      <!-- 状态 tab 写入 URL query，刷新或从个人中心跳转都能落到同一筛选 -->
      <div class="order-tabs" role="tablist" aria-label="订单状态筛选">
        <button
          v-for="tab in tabs"
          :key="String(tab.value)"
          type="button"
          role="tab"
          class="order-tab"
          :class="{ 'is-active': status === tab.value }"
          :aria-selected="status === tab.value"
          @click="changeTab(tab.value)"
        >
          {{ tab.label }}
        </button>
      </div>

      <div v-if="error" class="notice notice--error orders-notice">
        <span>{{ error }}</span>
        <button type="button" class="btn btn--text" @click="loadOrders">重新加载</button>
      </div>

      <div v-if="loading" class="orders-loading surface">
        <LoadingBlock text="正在翻看你的订单…" />
      </div>

      <EmptyState
        v-else-if="orders.length === 0"
        title="这里还没有订单"
        description="去挑选一件喜欢的东西，下一笔订单也许就快来了。"
        icon="package"
      >
        <RouterLink :to="{ name: 'products' }" class="btn btn--primary">
          去逛逛
          <AppIcon name="arrow-right" :size="16" />
        </RouterLink>
      </EmptyState>

      <template v-else>
        <!-- 订单列表接口不返回商品明细，这里展示订单摘要；明细在详情页查看 -->
        <div class="order-list">
          <article v-for="order in orders" :key="order.id" class="order-card surface">
            <header class="order-card__head">
              <div class="order-card__meta">
                <span class="eyebrow">Order</span>
                <strong>{{ order.order_no }}</strong>
                <span>{{ formatDate(order.created_at) }}</span>
              </div>
              <OrderStatusBadge :status="order.status" :text="order.status_text" />
            </header>

            <div class="order-card__body">
              <div class="order-card__receiver">
                <span><AppIcon name="map-pin" :size="15" /> 收货信息</span>
                <p>{{ order.receiver_name }} · {{ order.receiver_phone }}</p>
                <p class="order-card__address">{{ order.receiver_address }}</p>
              </div>
              <div class="order-card__amount">
                <span>实付金额</span>
                <strong>{{ formatPrice(order.total_amount) }}</strong>
                <small v-if="Number(order.discount_amount) > 0">
                  商品合计 {{ formatPrice(order.original_amount) }} · 已优惠
                  {{ formatPrice(order.discount_amount) }}
                </small>
              </div>
            </div>

            <footer class="order-card__actions">
              <RouterLink
                :to="{ name: 'order-detail', params: { id: order.id } }"
                class="btn btn--soft btn--sm"
              >
                查看详情
              </RouterLink>
              <template v-if="order.status === 0">
                <button
                  type="button"
                  class="btn btn--ghost btn--sm"
                  :disabled="cancelingId === order.id || payingId === order.id"
                  @click="cancelOrder(order)"
                >
                  {{ cancelingId === order.id ? '取消中…' : '取消订单' }}
                </button>
                <button
                  v-if="mockPayEnabled"
                  type="button"
                  class="btn btn--primary btn--sm"
                  :disabled="payingId === order.id || cancelingId === order.id"
                  @click="payOrder(order)"
                >
                  {{ payingId === order.id ? '支付中…' : '模拟支付' }}
                </button>
              </template>
              <button
                v-if="order.status === 3"
                type="button"
                class="btn btn--primary btn--sm"
                :disabled="confirmingId === order.id"
                @click="confirmReceipt(order)"
              >
                {{ confirmingId === order.id ? '处理中…' : '确认收货' }}
              </button>
            </footer>
          </article>
        </div>

        <AppPagination :page="page" :total="total" :size="PAGE_SIZE" @change="(next) => pushQuery(status, next)" />
      </template>
    </div>
  </div>
</template>

<style scoped>
.order-tabs {
  display: flex;
  flex-wrap: wrap;
  gap: 0.35rem;
  width: fit-content;
  max-width: 100%;
  margin-bottom: 1.4rem;
  padding: 0.3rem;
  border: 1px solid var(--line);
  border-radius: 999px;
  background: rgba(255, 253, 248, 0.62);
}

.order-tab {
  padding: 0.55rem 1rem;
  border: 0;
  border-radius: 999px;
  color: var(--ink-2);
  background: transparent;
  font-size: 0.78rem;
  font-weight: 600;
  white-space: nowrap;
  transition:
    background 0.2s ease,
    color 0.2s ease;
}

.order-tab:hover {
  color: var(--ink);
  background: rgba(32, 28, 24, 0.04);
}

.order-tab.is-active {
  color: var(--paper);
  background: var(--ink);
}

.orders-notice {
  margin-bottom: 1rem;
}

.orders-loading {
  min-height: 18rem;
}

.order-list {
  display: grid;
  gap: 1rem;
}

.order-card {
  padding: 1.3rem 1.4rem;
  box-shadow: none;
  transition:
    box-shadow 0.25s ease,
    border-color 0.25s ease;
}

.order-card:hover {
  border-color: var(--line-strong);
  box-shadow: var(--shadow);
}

.order-card__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 1rem;
  padding-bottom: 1rem;
  border-bottom: 1px solid var(--line);
}

.order-card__meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.45rem 0.7rem;
}

.order-card__meta strong {
  color: var(--ink);
  font-size: 0.82rem;
  font-weight: 700;
  letter-spacing: 0.02em;
}

.order-card__meta > span:last-child {
  color: var(--ink-3);
  font-size: 0.7rem;
}

.order-card__body {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 2rem;
  padding: 1rem 0 0.9rem;
}

.order-card__receiver {
  min-width: 0;
  color: var(--ink-2);
}

.order-card__receiver > span {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  color: var(--ink-3);
  font-size: 0.68rem;
}

.order-card__receiver p {
  margin-top: 0.35rem;
  font-size: 0.8rem;
}

.order-card__address {
  color: var(--ink-3);
  font-size: 0.74rem !important;
  line-height: 1.6;
  word-break: break-word;
}

.order-card__amount {
  text-align: right;
  flex-shrink: 0;
}

.order-card__amount span {
  display: block;
  color: var(--ink-3);
  font-size: 0.68rem;
}

.order-card__amount strong {
  display: block;
  margin-top: 0.2rem;
  color: var(--accent);
  font-family: var(--font-display);
  font-size: 1.45rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.order-card__amount small {
  display: block;
  margin-top: 0.2rem;
  color: var(--ink-3);
  font-size: 0.62rem;
  line-height: 1.5;
  white-space: normal;
}

.order-card__actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 0.55rem;
  padding-top: 0.9rem;
  border-top: 1px solid var(--line);
}

@media (max-width: 640px) {
  .order-tabs {
    border-radius: 1.2rem;
  }

  .order-tab {
    padding: 0.48rem 0.72rem;
    font-size: 0.72rem;
  }

  .order-card {
    padding: 1rem;
  }

  .order-card__body {
    flex-direction: column;
    gap: 0.9rem;
  }

  .order-card__amount {
    text-align: left;
  }

  .order-card__actions {
    justify-content: flex-start;
  }
}
</style>
