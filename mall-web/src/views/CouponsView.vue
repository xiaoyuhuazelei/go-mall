<script setup lang="ts">
/**
 * 优惠券页：领券中心 + 我的优惠券。
 * 领取条件、库存、有效期与可用状态全部以后端为准，前端只负责展示与即时反馈。
 */
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { getErrorMessage } from '@/api/http'
import { couponApi } from '@/api/coupons'
import AppIcon from '@/components/AppIcon.vue'
import EmptyState from '@/components/EmptyState.vue'
import LoadingBlock from '@/components/LoadingBlock.vue'
import { useToastStore } from '@/stores/toast'
import type { Coupon, MyCoupon, MyCouponState } from '@/types/api'
import { formatDate, formatPrice } from '@/utils/format'

type CouponTab = 'claim' | 'mine'

interface ClaimAction {
  label: string
  disabled: boolean
  primary: boolean
}

const route = useRoute()
const router = useRouter()
const toast = useToastStore()

const activeTab = ref<CouponTab>(route.query.tab === 'mine' ? 'mine' : 'claim')
const claimable = ref<Coupon[]>([])
const mine = ref<MyCoupon[]>([])
const loading = ref(true)
const error = ref('')
const claimingId = ref<number | null>(null)

const availableCount = computed(
  () => mine.value.filter((coupon) => coupon.state === 'available').length,
)

const statePriority: Record<MyCouponState, number> = {
  available: 0,
  used: 1,
  expired: 2,
}

const sortedMine = computed(() =>
  [...mine.value].sort(
    (a, b) => statePriority[a.state] - statePriority[b.state] || b.id - a.id,
  ),
)

function switchTab(tab: CouponTab): void {
  if (activeTab.value === tab) return
  activeTab.value = tab
  void router.replace({ name: 'coupons', query: tab === 'mine' ? { tab: 'mine' } : {} })
}

watch(
  () => route.query.tab,
  (value) => {
    activeTab.value = value === 'mine' ? 'mine' : 'claim'
  },
)

async function loadData(): Promise<void> {
  loading.value = true
  error.value = ''
  try {
    const [claimableList, mineList] = await Promise.all([couponApi.list(), couponApi.mine()])
    claimable.value = claimableList
    mine.value = mineList
  } catch (err) {
    error.value = getErrorMessage(err)
    claimable.value = []
    mine.value = []
  } finally {
    loading.value = false
  }
}

function remaining(coupon: Coupon): number {
  return Math.max(0, coupon.total_stock - coupon.issued_count)
}

function stockPercent(coupon: Coupon): number {
  if (!coupon.total_stock) return 0
  return Math.min(100, Math.round((coupon.issued_count / coupon.total_stock) * 100))
}

function stockStyle(coupon: Coupon): Record<string, string> {
  return { width: `${stockPercent(coupon)}%` }
}

function isNotStarted(coupon: Coupon): boolean {
  return Date.now() < new Date(coupon.start_at).getTime()
}

function isEnded(coupon: Coupon): boolean {
  return Date.now() > new Date(coupon.end_at).getTime()
}

function claimAction(coupon: Coupon): ClaimAction {
  if (coupon.claimed) return { label: '已领取', disabled: true, primary: false }
  if (isNotStarted(coupon)) return { label: '未开始', disabled: true, primary: false }
  if (isEnded(coupon)) return { label: '已过期', disabled: true, primary: false }
  if (coupon.issued_count >= coupon.total_stock) {
    return { label: '已领完', disabled: true, primary: false }
  }
  return { label: '立即领取', disabled: false, primary: true }
}

function claimHint(coupon: Coupon): string {
  if (coupon.claimed) return '已领取，可在「我的优惠券」中查看'
  if (isNotStarted(coupon)) return `开抢时间 ${formatDate(coupon.start_at)}`
  if (coupon.issued_count >= coupon.total_stock) return '手慢了，这张券已经领完'
  if (isEnded(coupon)) return '这张券已经过期'
  return '每人限领 1 张，结算时可选择使用'
}

function stateText(state: MyCouponState): string {
  if (state === 'available') return '可使用'
  if (state === 'used') return '已使用'
  return '已过期'
}

function mineHint(coupon: MyCoupon): string {
  if (coupon.state === 'available') return '结算时可选择使用'
  if (coupon.state === 'used') return coupon.order_id ? `已用于订单 #${coupon.order_id}` : '已使用'
  return '已过期，不再可用'
}

async function claim(coupon: Coupon): Promise<void> {
  if (claimAction(coupon).disabled || claimingId.value !== null) return
  claimingId.value = coupon.id
  try {
    await couponApi.claim(coupon.id)
    toast.success(`已领取「${coupon.title}」`)
  } catch (err) {
    toast.error(getErrorMessage(err))
  } finally {
    claimingId.value = null
    await loadData()
  }
}

onMounted(() => {
  void loadData()
})
</script>

<template>
  <div class="coupons-page page">
    <div class="container">
      <div class="page-head">
        <div>
          <span class="eyebrow">Coupons</span>
          <h1>优惠券</h1>
          <p>领一张合适的券，把喜欢的日常带回家；结算时可以选择使用。</p>
        </div>
        <RouterLink :to="{ name: 'products' }" class="btn btn--ghost btn--sm">
          继续逛逛
          <AppIcon name="arrow-right" :size="15" />
        </RouterLink>
      </div>

      <div class="coupon-tabs" role="tablist" aria-label="优惠券分类">
        <button
          type="button"
          role="tab"
          class="coupon-tab"
          :class="{ 'is-active': activeTab === 'claim' }"
          :aria-selected="activeTab === 'claim'"
          @click="switchTab('claim')"
        >
          领券中心
        </button>
        <button
          type="button"
          role="tab"
          class="coupon-tab"
          :class="{ 'is-active': activeTab === 'mine' }"
          :aria-selected="activeTab === 'mine'"
          @click="switchTab('mine')"
        >
          我的优惠券
          <span v-if="availableCount > 0" class="coupon-tab__count">{{ availableCount }}</span>
        </button>
      </div>

      <div v-if="error" class="notice notice--error coupons-notice">
        <span>{{ error }}</span>
        <button type="button" class="btn btn--text" @click="loadData">重新加载</button>
      </div>

      <div v-if="loading" class="coupons-loading surface">
        <LoadingBlock text="正在整理你的优惠券…" />
      </div>

      <template v-else-if="!error">
        <template v-if="activeTab === 'claim'">
          <EmptyState
            v-if="claimable.length === 0"
            title="暂时没有可领取的优惠券"
            description="新的优惠券正在路上，先去逛逛商品吧。"
            icon="coupon"
          >
            <RouterLink :to="{ name: 'products' }" class="btn btn--primary">去逛逛</RouterLink>
          </EmptyState>

          <div v-else class="coupon-grid">
            <article v-for="coupon in claimable" :key="coupon.id" class="coupon-card surface">
              <div class="coupon-card__value">
                <strong class="coupon-card__amount">{{ formatPrice(coupon.amount) }}</strong>
                <span class="coupon-card__rule">满 {{ formatPrice(coupon.min_order_amount) }} 可用</span>
              </div>
              <div class="coupon-card__body">
                <div class="coupon-card__head">
                  <h2>{{ coupon.title }}</h2>
                  <span class="coupon-card__type">满减券</span>
                </div>
                <p class="coupon-card__date">
                  有效期 {{ formatDate(coupon.start_at) }} — {{ formatDate(coupon.end_at) }}
                </p>
                <div class="coupon-card__stock">
                  <span>剩余 {{ remaining(coupon) }} 张</span>
                  <div class="coupon-progress">
                    <span :style="stockStyle(coupon)" />
                  </div>
                </div>
                <div class="coupon-card__foot">
                  <span class="coupon-card__hint">{{ claimHint(coupon) }}</span>
                  <button
                    type="button"
                    class="btn btn--sm"
                    :class="claimAction(coupon).primary ? 'btn--primary' : 'btn--ghost'"
                    :disabled="claimAction(coupon).disabled || claimingId !== null"
                    @click="claim(coupon)"
                  >
                    {{ claimingId === coupon.id ? '领取中…' : claimAction(coupon).label }}
                  </button>
                </div>
              </div>
            </article>
          </div>
        </template>

        <template v-else>
          <EmptyState
            v-if="sortedMine.length === 0"
            title="还没有优惠券"
            description="去领券中心挑一张，下一次结算也许就能省一点。"
            icon="coupon"
          >
            <button type="button" class="btn btn--primary" @click="switchTab('claim')">去领券</button>
          </EmptyState>

          <div v-else class="coupon-grid">
            <article
              v-for="coupon in sortedMine"
              :key="coupon.id"
              class="coupon-card surface"
              :class="{ 'is-inactive': coupon.state !== 'available' }"
            >
              <div class="coupon-card__value">
                <strong class="coupon-card__amount">{{ formatPrice(coupon.amount) }}</strong>
                <span class="coupon-card__rule">满 {{ formatPrice(coupon.min_order_amount) }} 可用</span>
              </div>
              <div class="coupon-card__body">
                <div class="coupon-card__head">
                  <h2>{{ coupon.title }}</h2>
                  <span class="coupon-state" :class="`coupon-state--${coupon.state}`">
                    {{ stateText(coupon.state) }}
                  </span>
                </div>
                <p class="coupon-card__date">
                  有效期 {{ formatDate(coupon.start_at) }} — {{ formatDate(coupon.end_at) }}
                </p>
                <div class="coupon-card__foot">
                  <span class="coupon-card__hint">{{ mineHint(coupon) }}</span>
                  <RouterLink
                    v-if="coupon.state === 'available'"
                    :to="{ name: 'products' }"
                    class="btn btn--primary btn--sm"
                  >
                    去使用
                  </RouterLink>
                  <RouterLink
                    v-else-if="coupon.state === 'used' && coupon.order_id"
                    :to="{ name: 'order-detail', params: { id: coupon.order_id } }"
                    class="btn btn--ghost btn--sm"
                  >
                    查看订单
                  </RouterLink>
                </div>
              </div>
            </article>
          </div>
        </template>
      </template>
    </div>
  </div>
</template>

<style scoped>
.coupons-loading {
  min-height: 18rem;
}

.coupons-notice {
  margin-bottom: 1rem;
}

.coupon-tabs {
  display: inline-flex;
  gap: 0.25rem;
  margin-bottom: 1.2rem;
  padding: 0.3rem;
  border: 1px solid var(--line);
  border-radius: 999px;
  background: rgba(255, 253, 248, 0.7);
}

.coupon-tab {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  padding: 0.58rem 1.1rem;
  border: 0;
  border-radius: 999px;
  color: var(--ink-2);
  background: transparent;
  font-size: 0.78rem;
  font-weight: 600;
  transition:
    color 0.18s ease,
    background 0.18s ease,
    box-shadow 0.18s ease;
}

.coupon-tab.is-active {
  color: #fff;
  background: var(--accent);
  box-shadow: 0 8px 18px rgba(217, 72, 15, 0.2);
}

.coupon-tab__count {
  display: grid;
  min-width: 1.2rem;
  height: 1.2rem;
  padding: 0 0.3rem;
  place-items: center;
  border-radius: 999px;
  color: var(--accent);
  background: var(--accent-soft);
  font-size: 0.63rem;
  font-weight: 700;
  line-height: 1;
}

.coupon-tab.is-active .coupon-tab__count {
  color: #fff;
  background: rgba(255, 255, 255, 0.24);
}

.coupon-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(21rem, 1fr));
  gap: 1rem;
}

.coupon-card {
  display: grid;
  min-width: 0;
  grid-template-columns: 7rem minmax(0, 1fr);
  overflow: hidden;
  transition:
    transform 0.18s ease,
    box-shadow 0.18s ease;
}

.coupon-card:hover {
  transform: translateY(-2px);
  box-shadow: var(--shadow-lg);
}

.coupon-card.is-inactive {
  opacity: 0.76;
}

.coupon-card.is-inactive:hover {
  transform: none;
  box-shadow: var(--shadow);
}

.coupon-card__value {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.4rem;
  padding: 1.2rem 0.6rem;
  color: #fff;
  text-align: center;
  background:
    radial-gradient(circle at 85% 15%, rgba(255, 255, 255, 0.22), transparent 3.5rem),
    linear-gradient(150deg, var(--accent), var(--amber));
}

.coupon-card.is-inactive .coupon-card__value {
  background: linear-gradient(150deg, #9a8c7b, #b4a797);
}

.coupon-card__amount {
  font-family: var(--font-display);
  font-size: 1.45rem;
  font-weight: 700;
  line-height: 1;
  white-space: nowrap;
}

.coupon-card__rule {
  color: rgba(255, 255, 255, 0.88);
  font-size: 0.62rem;
  line-height: 1.4;
}

.coupon-card__body {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 0.5rem;
  padding: 0.95rem 1.05rem;
}

.coupon-card__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 0.6rem;
}

.coupon-card__head h2 {
  overflow: hidden;
  color: var(--ink);
  font-family: var(--font-display);
  font-size: 1.02rem;
  font-weight: 600;
  line-height: 1.35;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.coupon-card__type {
  flex: none;
  padding: 0.14rem 0.45rem;
  border-radius: 999px;
  color: var(--accent);
  background: var(--accent-soft);
  font-size: 0.6rem;
  font-weight: 700;
  line-height: 1.5;
}

.coupon-state {
  flex: none;
  padding: 0.14rem 0.5rem;
  border-radius: 999px;
  font-size: 0.6rem;
  font-weight: 700;
  line-height: 1.5;
  white-space: nowrap;
}

.coupon-state--available {
  color: var(--green);
  background: rgba(47, 107, 86, 0.1);
}

.coupon-state--used,
.coupon-state--expired {
  color: var(--ink-3);
  background: var(--bg-soft);
}

.coupon-card__date {
  color: var(--ink-3);
  font-size: 0.66rem;
  line-height: 1.55;
}

.coupon-card__stock {
  display: flex;
  align-items: center;
  gap: 0.55rem;
  color: var(--ink-3);
  font-size: 0.64rem;
}

.coupon-progress {
  height: 0.26rem;
  flex: 1;
  overflow: hidden;
  border-radius: 999px;
  background: var(--bg-soft);
}

.coupon-progress span {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: var(--accent);
}

.coupon-card__foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.6rem;
  margin-top: auto;
  padding-top: 0.15rem;
}

.coupon-card__hint {
  color: var(--ink-3);
  font-size: 0.65rem;
  line-height: 1.5;
}

.coupon-card__foot .btn {
  min-height: 2.3rem;
  padding: 0 0.95rem;
  font-size: 0.75rem;
}

.coupon-card__foot .btn:disabled {
  color: var(--ink-3);
  background: var(--bg-soft);
}

@media (max-width: 640px) {
  .coupon-tabs {
    display: flex;
    width: 100%;
  }

  .coupon-tab {
    flex: 1;
    justify-content: center;
  }

  .coupon-grid {
    grid-template-columns: 1fr;
  }

  .coupon-card {
    grid-template-columns: 6.2rem minmax(0, 1fr);
  }
}
</style>
