<script setup lang="ts">
/**
 * 订单详情页：展示商品明细、收货信息、支付/取消入口和状态时间线。
 * created=1 表示刚下单成功，展示成功提示；支付、取消后重新拉取订单状态。
 */
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { getErrorMessage } from '@/api/http'
import { orderApi } from '@/api/orders'
import AppIcon from '@/components/AppIcon.vue'
import EmptyState from '@/components/EmptyState.vue'
import LoadingBlock from '@/components/LoadingBlock.vue'
import OrderStatusBadge from '@/components/OrderStatusBadge.vue'
import ProductArtwork from '@/components/ProductArtwork.vue'
import { useToastStore } from '@/stores/toast'
import type { Order } from '@/types/api'
import { formatDate, formatPrice } from '@/utils/format'

const route = useRoute()
const toast = useToastStore()
const mockPayEnabled = import.meta.env.VITE_MOCK_PAY_ENABLED !== 'false'

const order = ref<Order | null>(null)
const loading = ref(true)
const error = ref('')
const notFound = ref(false)
const paying = ref(false)
const canceling = ref(false)
const confirming = ref(false)

// 下单成功后结算页会带 created=1 跳转过来，用于展示一次性的成功提示。
const created = computed(() => route.query.created === '1')
const itemCount = computed(() =>
  (order.value?.items || []).reduce((total, item) => total + item.quantity, 0),
)
const headline = computed(() => {
  switch (order.value?.status) {
    case 0:
      return '等待你来支付'
    case 1:
      return '已经支付成功'
    case 2:
      return '这笔订单已取消'
    case 3:
      return '包裹已发出'
    case 4:
      return '订单已完成'
    default:
      return ''
  }
})

async function load(): Promise<void> {
  const id = Number(route.params.id)
  loading.value = true
  error.value = ''
  notFound.value = false
  order.value = null

  if (!Number.isInteger(id) || id <= 0) {
    notFound.value = true
    loading.value = false
    return
  }

  try {
    order.value = await orderApi.get(id)
  } catch (err) {
    // 订单不属于当前用户或已删除时，后端同样以业务错误返回；这里按「不存在」展示空状态。
    const message = getErrorMessage(err)
    if (message.includes('不存在')) {
      notFound.value = true
    } else {
      error.value = message
    }
  } finally {
    loading.value = false
  }
}

async function payOrder(): Promise<void> {
  if (!mockPayEnabled || !order.value) return
  if (!window.confirm(`确认支付 ${formatPrice(order.value.total_amount)} 吗？当前为演示支付，不会产生真实扣款。`)) {
    return
  }
  paying.value = true
  try {
    await orderApi.pay(order.value.id)
    toast.success('支付成功，订单已完成支付')
    await load()
  } catch (err) {
    toast.error(getErrorMessage(err))
  } finally {
    paying.value = false
  }
}

async function cancelOrder(): Promise<void> {
  if (!order.value) return
  if (!window.confirm('确认取消这笔订单吗？取消后无法恢复。')) return
  canceling.value = true
  try {
    await orderApi.cancel(order.value.id)
    toast.success('订单已取消')
    await load()
  } catch (err) {
    toast.error(getErrorMessage(err))
  } finally {
    canceling.value = false
  }
}

async function confirmReceipt(): Promise<void> {
  if (!order.value) return
  if (!window.confirm('确认已经收到商品了吗？确认后订单将完成。')) return
  confirming.value = true
  try {
    await orderApi.confirm(order.value.id)
    toast.success('已确认收货，订单完成')
    await load()
  } catch (err) {
    toast.error(getErrorMessage(err))
  } finally {
    confirming.value = false
  }
}

// 订单号和路由 id 绑定；immediate 保证直接打开订单详情链接也会请求。
watch(
  () => route.params.id,
  () => {
    void load()
  },
  { immediate: true },
)
</script>

<template>
  <div class="order-detail-page page">
    <div class="container">
      <div class="page-head">
        <div>
          <span class="eyebrow">Order detail</span>
          <h1>订单详情</h1>
          <p>订单的收货信息、商品明细与支付状态都在这里。</p>
        </div>
        <RouterLink :to="{ name: 'orders' }" class="btn btn--ghost btn--sm">
          <AppIcon name="arrow-left" :size="15" />
          返回订单列表
        </RouterLink>
      </div>

      <div v-if="loading" class="detail-loading surface">
        <LoadingBlock text="正在查看订单详情…" />
      </div>

      <EmptyState
        v-else-if="notFound"
        title="没有找到这笔订单"
        description="订单可能不存在，或者不属于当前账号。"
        icon="package"
      >
        <RouterLink :to="{ name: 'orders' }" class="btn btn--primary">回到我的订单</RouterLink>
      </EmptyState>

      <EmptyState
        v-else-if="error"
        title="订单加载失败"
        :description="error"
        icon="package"
      >
        <button type="button" class="btn btn--primary" @click="load">重新加载</button>
      </EmptyState>

      <template v-else-if="order">
        <!-- 刚下单成功的一次性提示；若订单已经支付/取消，则不再显示 -->
        <div v-if="created && order.status === 0" class="notice notice--success created-notice">
          <AppIcon name="check" :size="16" />
          <span>{{ mockPayEnabled ? '订单已经提交成功。你可以在下面继续完成模拟支付。' : '订单已经提交成功，请等待支付渠道完成支付。' }}</span>
          <button
            v-if="mockPayEnabled"
            type="button"
            class="btn btn--text created-notice__link"
            :disabled="paying"
            @click="payOrder"
          >
            立即支付
          </button>
        </div>

        <div class="order-detail-layout">
          <div class="order-main">
            <!-- 订单概览：状态、金额和可执行的支付/取消操作 -->
            <section class="order-overview surface">
              <div class="order-overview__top">
                <div>
                  <OrderStatusBadge :status="order.status" :text="order.status_text" />
                  <h2>{{ headline }}</h2>
                  <p>
                    订单号 {{ order.order_no }} · 下单于 {{ formatDate(order.created_at) }}
                  </p>
                </div>
                <div class="order-overview__amount">
                  <span>实付金额</span>
                  <strong>{{ formatPrice(order.total_amount) }}</strong>
                </div>
              </div>

              <div v-if="order.status === 0" class="order-overview__actions">
                <button
                  v-if="mockPayEnabled"
                  type="button"
                  class="btn btn--primary btn--lg"
                  :disabled="paying || canceling"
                  @click="payOrder"
                >
                  {{ paying ? '模拟支付中…' : '模拟支付' }}
                </button>
                <button
                  type="button"
                  class="btn btn--ghost btn--lg"
                  :disabled="paying || canceling"
                  @click="cancelOrder"
                >
                  {{ canceling ? '取消中…' : '取消订单' }}
                </button>
              </div>
              <div v-else-if="order.status === 3" class="order-overview__actions">
                <button
                  type="button"
                  class="btn btn--primary btn--lg"
                  :disabled="confirming"
                  @click="confirmReceipt"
                >
                  {{ confirming ? '处理中…' : '确认收货' }}
                </button>
              </div>
              <p
                v-if="order.status === 1 || order.status === 3 || order.status === 4"
                class="order-overview__paid"
              >
                <AppIcon name="check" :size="15" /> 支付时间：{{ formatDate(order.paid_at) }}
              </p>
            </section>

            <!-- 商品明细：详情接口会预加载 items，列表接口不会 -->
            <section class="order-items surface">
              <div class="order-section-head">
                <div>
                  <span class="eyebrow">Items</span>
                  <h2>商品明细</h2>
                </div>
                <span>{{ itemCount }} 件</span>
              </div>

              <div class="order-items__list">
                <article
                  v-for="item in order.items || []"
                  :key="`${item.sku_id}-${item.id}`"
                  class="order-item"
                >
                  <RouterLink
                    :to="{ name: 'product-detail', params: { id: item.product_id } }"
                    class="order-item__art"
                  >
                    <ProductArtwork :name="item.product_name" :product-id="item.product_id" ratio="square" />
                  </RouterLink>
                  <div class="order-item__info">
                    <RouterLink
                      :to="{ name: 'product-detail', params: { id: item.product_id } }"
                      class="order-item__name"
                    >
                      {{ item.product_name }}
                    </RouterLink>
                    <p v-if="item.sku_spec" class="order-item__sku">
                      规格：{{ item.sku_spec }}<template v-if="item.sku_code"> · {{ item.sku_code }}</template>
                    </p>
                    <p>{{ formatPrice(item.price) }} × {{ item.quantity }}</p>
                  </div>
                  <strong>{{ formatPrice(item.amount) }}</strong>
                </article>
              </div>

              <div class="order-items__total">
                <span>共 {{ itemCount }} 件商品</span>
                <div class="order-total">
                  <div class="order-total__row">
                    <span>商品合计</span>
                    <span>{{ formatPrice(order.original_amount) }}</span>
                  </div>
                  <div v-if="Number(order.discount_amount) > 0" class="order-total__row">
                    <span>优惠券{{ order.coupon_title ? ' · ' + order.coupon_title : '' }}</span>
                    <span class="order-total__discount">-{{ formatPrice(order.discount_amount) }}</span>
                  </div>
                  <div class="order-total__row order-total__row--final">
                    <span>实付</span>
                    <strong>{{ formatPrice(order.total_amount) }}</strong>
                  </div>
                </div>
              </div>
            </section>
          </div>

          <!-- 右侧补充信息：收货信息、订单记录与继续购物入口 -->
          <aside class="order-side">
            <section class="order-info surface">
              <div class="order-section-head">
                <div>
                  <span class="eyebrow">Delivery</span>
                  <h2>收货信息</h2>
                </div>
              </div>
              <div class="order-info__block">
                <p class="order-info__primary">{{ order.receiver_name }} · {{ order.receiver_phone }}</p>
                <p>{{ order.receiver_address }}</p>
              </div>
              <div class="order-info__block">
                <span>订单备注</span>
                <p>{{ order.remark || '没有备注' }}</p>
              </div>
            </section>

            <section class="order-info surface">
              <div class="order-section-head">
                <div>
                  <span class="eyebrow">Record</span>
                  <h2>订单记录</h2>
                </div>
              </div>
              <dl class="order-record">
                <div><dt>订单号</dt><dd>{{ order.order_no }}</dd></div>
                <div><dt>下单时间</dt><dd>{{ formatDate(order.created_at) }}</dd></div>
                <div><dt>支付时间</dt><dd>{{ order.paid_at ? formatDate(order.paid_at) : '尚未支付' }}</dd></div>
                <div><dt>当前状态</dt><dd><OrderStatusBadge :status="order.status" :text="order.status_text" /></dd></div>
              </dl>
            </section>

            <RouterLink :to="{ name: 'products' }" class="order-side__continue btn btn--ghost btn--block">
              继续逛逛
              <AppIcon name="arrow-right" :size="16" />
            </RouterLink>
          </aside>
        </div>
      </template>
    </div>
  </div>
</template>

<style scoped>
.detail-loading {
  min-height: 22rem;
}

.created-notice {
  align-items: center;
  margin-bottom: 1rem;
}

.created-notice__link {
  margin-left: auto;
  flex-shrink: 0;
}

.order-detail-layout {
  display: grid;
  grid-template-columns: minmax(0, 1.25fr) minmax(17rem, 0.75fr);
  align-items: start;
  gap: 1.5rem;
}

.order-main {
  display: grid;
  gap: 1rem;
}

.order-overview,
.order-items,
.order-info {
  padding: 1.4rem;
}

.order-overview__top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 2rem;
}

.order-overview h2 {
  margin-top: 0.5rem;
  font-family: var(--font-display);
  font-size: clamp(1.6rem, 2.8vw, 2.1rem);
  font-weight: 600;
}

.order-overview__top p {
  margin-top: 0.45rem;
  color: var(--ink-3);
  font-size: 0.73rem;
}

.order-overview__amount {
  text-align: right;
  flex-shrink: 0;
}

.order-overview__amount span {
  display: block;
  color: var(--ink-3);
  font-size: 0.68rem;
}

.order-overview__amount strong {
  display: block;
  margin-top: 0.25rem;
  color: var(--accent);
  font-family: var(--font-display);
  font-size: 1.8rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.order-overview__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 0.65rem;
  margin-top: 1.3rem;
  padding-top: 1.2rem;
  border-top: 1px solid var(--line);
}

.order-overview__paid {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  margin-top: 1.2rem;
  padding-top: 1rem;
  border-top: 1px solid var(--line);
  color: var(--green);
  font-size: 0.75rem;
}

.order-section-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 1rem;
  margin-bottom: 1rem;
}

.order-section-head h2 {
  margin-top: 0.3rem;
  font-family: var(--font-display);
  font-size: 1.45rem;
  font-weight: 600;
}

.order-section-head > span {
  color: var(--ink-3);
  font-size: 0.72rem;
}

.order-items__list {
  display: grid;
  gap: 0.75rem;
}

.order-item {
  display: grid;
  grid-template-columns: 4.2rem minmax(0, 1fr) auto;
  align-items: center;
  gap: 0.85rem;
  padding: 0.65rem;
  border: 1px solid var(--line);
  border-radius: 1rem;
  background: rgba(255, 253, 248, 0.55);
}

.order-item__art {
  display: block;
  overflow: hidden;
  border-radius: 0.8rem;
}

.order-item__art :deep(.artwork) {
  border-radius: 0.8rem;
}

.order-item__name {
  display: block;
  overflow: hidden;
  color: var(--ink);
  font-family: var(--font-display);
  font-size: 0.95rem;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.order-item__name:hover {
  color: var(--accent);
}

.order-item__info p {
  margin-top: 0.2rem;
  color: var(--ink-3);
  font-size: 0.7rem;
}

.order-item__info .order-item__sku {
  color: var(--ink-2);
}

.order-item > strong {
  color: var(--ink);
  font-size: 0.78rem;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.order-items__total {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 1rem;
  margin-top: 1rem;
  padding-top: 1rem;
  border-top: 1px solid var(--line);
  color: var(--ink-3);
  font-size: 0.72rem;
}

.order-total {
  display: grid;
  min-width: 13rem;
  gap: 0.35rem;
}

.order-total__row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 1rem;
  color: var(--ink-2);
  font-variant-numeric: tabular-nums;
}

.order-total__row > span:last-child {
  white-space: nowrap;
}

.order-total__discount {
  color: var(--green);
}

.order-total__row--final {
  align-items: baseline;
  margin-top: 0.25rem;
  padding-top: 0.5rem;
  border-top: 1px dashed var(--line);
  color: var(--ink);
  font-weight: 700;
}

.order-total__row--final strong {
  color: var(--accent);
  font-family: var(--font-display);
  font-size: 1.4rem;
  font-weight: 600;
}

.order-side {
  display: grid;
  gap: 1rem;
}

.order-info__block {
  padding-top: 0.8rem;
  border-top: 1px solid var(--line);
  color: var(--ink-2);
  font-size: 0.77rem;
  line-height: 1.75;
}

.order-info__block:first-of-type {
  padding-top: 0;
  border-top: 0;
}

.order-info__block > span {
  display: block;
  margin-bottom: 0.2rem;
  color: var(--ink-3);
  font-size: 0.68rem;
}

.order-info__primary {
  color: var(--ink);
  font-weight: 700;
}

.order-record {
  display: grid;
  gap: 0.6rem;
  margin: 0.75rem 0 0;
  padding-top: 0.8rem;
  border-top: 1px solid var(--line);
}

.order-record div {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  font-size: 0.72rem;
}

.order-record dt {
  color: var(--ink-3);
}

.order-record dd {
  margin: 0;
  color: var(--ink-2);
  text-align: right;
  word-break: break-all;
}

.order-side__continue {
  margin-top: 0.2rem;
}

@media (max-width: 960px) {
  .order-detail-layout {
    grid-template-columns: 1fr;
  }

  .order-side {
    grid-template-columns: 1fr 1fr;
    align-items: start;
  }

  .order-side__continue {
    grid-column: 1 / -1;
  }
}

@media (max-width: 640px) {
  .order-overview,
  .order-items,
  .order-info {
    padding: 1.1rem;
  }

  .order-overview__top {
    flex-direction: column;
    gap: 1rem;
  }

  .order-overview__amount {
    text-align: left;
  }

  .order-side {
    grid-template-columns: 1fr;
  }

  .order-side__continue {
    grid-column: auto;
  }

  .order-item {
    grid-template-columns: 3.6rem minmax(0, 1fr) auto;
    gap: 0.65rem;
  }

  .order-item__name {
    white-space: normal;
  }

  .created-notice {
    align-items: flex-start;
    flex-wrap: wrap;
  }

  .created-notice__link {
    margin-left: 1.6rem;
  }
}
</style>
