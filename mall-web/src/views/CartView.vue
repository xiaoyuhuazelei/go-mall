<script setup lang="ts">
/**
 * 购物车页：勾选、改数量、移除、清空，并把勾选项带到结算页。
 * 数量变更一次只处理一个条目；接口失败后强制回源，避免页面和服务端库存不一致。
 */
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { getErrorMessage } from '@/api/http'
import AppIcon from '@/components/AppIcon.vue'
import EmptyState from '@/components/EmptyState.vue'
import LoadingBlock from '@/components/LoadingBlock.vue'
import ProductArtwork from '@/components/ProductArtwork.vue'
import QuantityStepper from '@/components/QuantityStepper.vue'
import { useCartStore } from '@/stores/cart'
import { useToastStore } from '@/stores/toast'
import type { CartItem } from '@/types/api'
import { formatPrice } from '@/utils/format'

const router = useRouter()
const cart = useCartStore()
const toast = useToastStore()

const initializing = ref(true)
const updatingId = ref<number | null>(null)
const removingId = ref<number | null>(null)
const clearing = ref(false)

const hasUnavailableSelected = computed(
  () =>
    cart.items.some((item) => !item.available && cart.selectedIds.includes(item.id)),
)

function cartItemLabel(item: CartItem): string {
  return item.sku_spec ? `${item.product_name}（${item.sku_spec}）` : item.product_name
}

function cartItemStateText(item: CartItem): string {
  if (item.status !== 1) return '商品已下架'
  if (item.sku_status !== 1) return '规格已停用'
  if (item.stock < item.quantity) return `库存仅剩 ${item.stock} 件`
  return `库存 ${item.stock} 件`
}

// 首次进入以服务端为准；已经有加载中的请求时 cart store 会复用它。
async function initialize(): Promise<void> {
  await cart.load()
  initializing.value = false
}

function onToggleAll(event: Event): void {
  const target = event.target as HTMLInputElement
  cart.toggleAll(target.checked)
}

// 一次只允许改一个条目，避免并发更新和金额汇总互相覆盖；失败后强制回源。
async function changeQuantity(item: CartItem, quantity: number): Promise<void> {
  if (updatingId.value !== null) return
  updatingId.value = item.id
  try {
    await cart.updateQuantity(item.id, quantity)
  } catch (err) {
    toast.error(getErrorMessage(err))
    await cart.load(true)
  } finally {
    updatingId.value = null
  }
}

async function removeItem(item: CartItem): Promise<void> {
  if (!window.confirm(`确定从购物车移除「${cartItemLabel(item)}」吗？`)) return
  removingId.value = item.id
  try {
    await cart.remove(item.id)
    toast.success('已从购物车移除')
  } catch (err) {
    toast.error(getErrorMessage(err))
  } finally {
    removingId.value = null
  }
}

async function clearCart(): Promise<void> {
  if (!window.confirm('确定清空购物车吗？这个操作不会影响已经提交的订单。')) return
  clearing.value = true
  try {
    await cart.clear()
    toast.success('购物车已清空')
  } catch (err) {
    toast.error(getErrorMessage(err))
  } finally {
    clearing.value = false
  }
}

// 只结算已勾选且可售的商品；勾选 id 放进 query，刷新结算页也能恢复同一批商品。
function goCheckout(): void {
  const ids = cart.selectedItems.map((item) => item.id)
  if (ids.length === 0) {
    toast.info('先选择想结算的商品')
    return
  }
  void router.push({ name: 'checkout', query: { items: ids.join(',') } })
}

onMounted(() => {
  void initialize()
})
</script>

<template>
  <div class="cart-page page">
    <div class="container">
      <div class="page-head">
        <div>
          <span class="eyebrow">Your bag</span>
          <h1>购物车</h1>
          <p>把想带走的先放在这里，结算时再一起确认。</p>
        </div>
        <RouterLink v-if="cart.items.length > 0" :to="{ name: 'products' }" class="btn btn--ghost btn--sm">
          继续逛逛
          <AppIcon name="arrow-right" :size="15" />
        </RouterLink>
      </div>

      <div v-if="cart.error" class="notice notice--error cart-notice">
        <span>{{ cart.error }}</span>
        <button type="button" class="btn btn--text" @click="cart.load(true)">重新加载</button>
      </div>

      <div v-if="initializing || (cart.loading && cart.items.length === 0)" class="cart-loading surface">
        <LoadingBlock text="正在打开你的购物车…" />
      </div>

      <EmptyState
        v-else-if="cart.items.length === 0"
        title="购物车还是空的"
        description="去逛逛吧，遇到喜欢的就把它放进来。"
        icon="bag"
      >
        <RouterLink :to="{ name: 'products' }" class="btn btn--primary">
          去挑选好物
          <AppIcon name="arrow-right" :size="16" />
        </RouterLink>
      </EmptyState>

      <!-- 购物车主体：左侧商品列表，右侧/下方结算摘要 -->
      <div v-else class="cart-layout">
        <section class="cart-main">
          <div class="cart-toolbar">
            <label class="check-label">
              <input
                type="checkbox"
                :checked="cart.allSelected"
                :disabled="cart.availableItems.length === 0"
                @change="onToggleAll"
              />
              <span>全选可结算商品</span>
            </label>
            <button type="button" class="btn btn--text" :disabled="clearing" @click="clearCart">
              {{ clearing ? '清空中…' : '清空购物车' }}
            </button>
          </div>

          <!-- 每个条目独立勾选；不可售条目的勾选框和数量控件会自动禁用 -->
          <div class="cart-list">
            <article
              v-for="item in cart.items"
              :key="item.id"
              class="cart-item surface"
              :class="{ 'is-unavailable': !item.available }"
            >
              <input
                type="checkbox"
                class="cart-check"
                :checked="cart.selectedIds.includes(item.id)"
                :disabled="!item.available"
                :aria-label="`选择 ${cartItemLabel(item)}`"
                @change="cart.toggle(item.id)"
              />

              <RouterLink
                :to="{ name: 'product-detail', params: { id: item.product_id } }"
                class="cart-item__art"
              >
                <ProductArtwork
                  :name="item.product_name"
                  :product-id="item.product_id"
                  ratio="square"
                />
              </RouterLink>

              <div class="cart-item__info">
                <RouterLink
                  :to="{ name: 'product-detail', params: { id: item.product_id } }"
                  class="cart-item__name"
                >
                  {{ item.product_name }}
                </RouterLink>
                <p v-if="item.sku_spec" class="cart-item__spec">规格：{{ item.sku_spec }}</p>
                <p class="cart-item__meta">{{ cartItemStateText(item) }}</p>
                <span class="cart-item__unit">{{ formatPrice(item.price) }} / 件</span>
                <span v-if="!item.available" class="cart-item__warning">当前不可结算</span>
              </div>

              <div class="cart-item__controls">
                <QuantityStepper
                  :model-value="item.quantity"
                  :min="1"
                  :max="Math.max(1, Math.min(99, item.stock))"
                  :disabled="!item.available || updatingId !== null"
                  size="sm"
                  @change="(value) => changeQuantity(item, value)"
                />
                <span class="cart-item__amount">{{ formatPrice(item.amount) }}</span>
                <button
                  type="button"
                  class="cart-item__remove"
                  :disabled="removingId === item.id"
                  :aria-label="`移除 ${cartItemLabel(item)}`"
                  @click="removeItem(item)"
                >
                  <AppIcon name="trash" :size="16" />
                </button>
              </div>
            </article>
          </div>
        </section>

        <!-- 前端只做估算，提交订单时后端会再次校验价格、库存和金额 -->
        <aside class="summary surface">
          <div class="summary__head">
            <span class="eyebrow">Summary</span>
            <h2>结算清单</h2>
          </div>

          <div class="summary__rows">
            <div><span>已选商品</span><strong>{{ cart.selectedCount }} 件</strong></div>
            <div><span>商品小计</span><strong>{{ formatPrice(cart.selectedTotal) }}</strong></div>
          </div>

          <div class="summary__total">
            <span>合计</span>
            <strong>{{ formatPrice(cart.selectedTotal) }}</strong>
          </div>

          <button
            type="button"
            class="btn btn--primary btn--lg btn--block summary__checkout"
            :disabled="cart.selectedItems.length === 0"
            @click="goCheckout"
          >
            去结算
            <AppIcon name="arrow-right" :size="17" />
          </button>

          <p v-if="hasUnavailableSelected" class="summary__note summary__note--warn">
            部分已选商品当前不可用，已自动从结算中排除。
          </p>
          <p v-else class="summary__note">
            结算时会再次校验价格与库存，商品以提交订单时为准。
          </p>

          <div class="summary__perks">
            <span><AppIcon name="shield" :size="14" /> 真实库存</span>
            <span><AppIcon name="package" :size="14" /> 订单可查</span>
          </div>
        </aside>
      </div>
    </div>
  </div>
</template>

<style scoped>
.cart-notice {
  margin-bottom: 1rem;
}

.cart-loading {
  min-height: 18rem;
}

.cart-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 19rem;
  align-items: start;
  gap: 1.8rem;
}

.cart-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  padding: 0 0.2rem 0.9rem;
}

.check-label {
  display: inline-flex;
  align-items: center;
  gap: 0.55rem;
  color: var(--ink-2);
  font-size: 0.78rem;
  cursor: pointer;
}

.check-label input,
.cart-check {
  width: 1.05rem;
  height: 1.05rem;
  margin: 0;
  flex-shrink: 0;
  accent-color: var(--accent);
  cursor: pointer;
}

.check-label input:disabled,
.cart-check:disabled {
  cursor: not-allowed;
  opacity: 0.45;
}

.cart-list {
  display: grid;
  gap: 0.8rem;
}

.cart-item {
  display: grid;
  grid-template-columns: auto 5.5rem minmax(0, 1fr) auto;
  align-items: center;
  gap: 1rem;
  padding: 0.85rem;
  box-shadow: none;
  transition:
    box-shadow 0.25s ease,
    border-color 0.25s ease;
}

.cart-item:hover {
  border-color: var(--line-strong);
  box-shadow: var(--shadow);
}

.cart-item.is-unavailable {
  background: rgba(255, 253, 248, 0.55);
}

.cart-item.is-unavailable .cart-item__art,
.cart-item.is-unavailable .cart-item__info,
.cart-item.is-unavailable .cart-item__controls {
  opacity: 0.6;
}

.cart-item__art {
  display: block;
  overflow: hidden;
  border-radius: 1rem;
}

.cart-item__art :deep(.artwork) {
  border-radius: 1rem;
}

.cart-item__info {
  min-width: 0;
}

.cart-item__name {
  display: block;
  overflow: hidden;
  color: var(--ink);
  font-family: var(--font-display);
  font-size: 1.08rem;
  font-weight: 600;
  line-height: 1.35;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cart-item__name:hover {
  color: var(--accent);
}

.cart-item__spec {
  margin-top: 0.2rem;
  color: var(--ink-2);
  font-size: 0.72rem;
}

.cart-item__meta {
  margin-top: 0.25rem;
  color: var(--ink-3);
  font-size: 0.7rem;
}

.cart-item__unit {
  display: block;
  margin-top: 0.5rem;
  color: var(--ink-2);
  font-size: 0.76rem;
  font-variant-numeric: tabular-nums;
}

.cart-item__warning {
  display: inline-block;
  margin-top: 0.35rem;
  color: var(--danger);
  font-size: 0.68rem;
}

.cart-item__controls {
  display: flex;
  align-items: center;
  gap: 0.9rem;
}

.cart-item__amount {
  min-width: 5rem;
  color: var(--ink);
  font-size: 0.86rem;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
  text-align: right;
}

.cart-item__remove {
  display: grid;
  place-items: center;
  width: 2.2rem;
  height: 2.2rem;
  border: 0;
  border-radius: 50%;
  color: var(--ink-3);
  background: transparent;
  transition:
    color 0.2s ease,
    background 0.2s ease;
}

.cart-item__remove:hover:not(:disabled) {
  color: var(--danger);
  background: rgba(163, 59, 36, 0.08);
}

.cart-item__remove:disabled {
  opacity: 0.4;
}

.summary {
  position: sticky;
  top: 7.2rem;
  padding: 1.35rem;
}

.summary__head h2 {
  margin-top: 0.3rem;
  font-family: var(--font-display);
  font-size: 1.55rem;
  font-weight: 600;
}

.summary__rows {
  display: grid;
  gap: 0.65rem;
  margin-top: 1.2rem;
  padding-bottom: 1rem;
  border-bottom: 1px solid var(--line);
}

.summary__rows div,
.summary__total {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  color: var(--ink-2);
  font-size: 0.78rem;
}

.summary__rows strong {
  color: var(--ink);
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.summary__total {
  align-items: baseline;
  padding-top: 1rem;
}

.summary__total span {
  color: var(--ink);
  font-weight: 700;
}

.summary__total strong {
  color: var(--accent);
  font-family: var(--font-display);
  font-size: 1.7rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.summary__checkout {
  margin-top: 1.1rem;
}

.summary__note {
  margin-top: 0.85rem;
  color: var(--ink-3);
  font-size: 0.68rem;
  line-height: 1.65;
}

.summary__note--warn {
  color: var(--danger);
}

.summary__perks {
  display: flex;
  flex-wrap: wrap;
  gap: 0.7rem;
  margin-top: 1.2rem;
  padding-top: 1rem;
  border-top: 1px solid var(--line);
  color: var(--ink-3);
  font-size: 0.68rem;
}

.summary__perks span {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
}

@media (max-width: 1020px) {
  .cart-layout {
    grid-template-columns: 1fr;
  }

  .summary {
    position: static;
  }
}

@media (max-width: 800px) {
  .cart-item {
    grid-template-columns: auto 4.4rem minmax(0, 1fr);
    align-items: start;
    gap: 0.7rem;
  }

  .cart-item__controls {
    grid-column: 2 / -1;
    justify-content: space-between;
    flex-wrap: wrap;
    padding-top: 0.1rem;
  }

  .cart-item__amount {
    min-width: 0;
    margin-left: auto;
  }

  .cart-item__name {
    white-space: normal;
  }
}

@media (max-width: 520px) {
  .cart-toolbar {
    align-items: flex-start;
  }

  .cart-item {
    padding: 0.7rem;
  }

  .cart-item__controls {
    gap: 0.55rem;
  }

  .cart-item__unit {
    font-size: 0.7rem;
  }
}
</style>
