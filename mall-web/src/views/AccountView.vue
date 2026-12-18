<script setup lang="ts">
/**
 * 个人中心：展示用户资料、订单数量和最近订单，并提供购物车/退出入口。
 * 后端没有单独的统计接口，订单数用四次列表查询的 total 聚合；个人资料只读。
 */
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { getErrorMessage } from '@/api/http'
import { orderApi } from '@/api/orders'
import AppIcon from '@/components/AppIcon.vue'
import EmptyState from '@/components/EmptyState.vue'
import LoadingBlock from '@/components/LoadingBlock.vue'
import OrderStatusBadge from '@/components/OrderStatusBadge.vue'
import { useAuthStore } from '@/stores/auth'
import { useCartStore } from '@/stores/cart'
import { useToastStore } from '@/stores/toast'
import type { Order } from '@/types/api'
import { firstChar, formatDate, formatPrice } from '@/utils/format'

const router = useRouter()
const auth = useAuthStore()
const cart = useCartStore()
const toast = useToastStore()

const profileLoading = ref(true)
const profileError = ref('')
const summaryLoading = ref(true)
const summaryError = ref('')
const recentOrders = ref<Order[]>([])
const orderStats = reactive({
  pending: 0,
  paid: 0,
  canceled: 0,
  shipped: 0,
  completed: 0,
})

const avatarText = computed(() => firstChar(auth.displayName))
const memberSince = computed(() => formatDate(auth.user?.created_at, false))
const roleText = computed(() => (auth.user?.role === 1 ? '管理员' : '普通会员'))
const statusText = computed(() => (auth.user?.status === 1 ? '正常' : '已禁用'))

const stats = computed(() => [
  {
    label: '待支付',
    value: orderStats.pending,
    hint: '等你完成支付',
    to: { name: 'orders', query: { status: '0' } },
  },
  {
    label: '待发货',
    value: orderStats.paid,
    hint: '已支付，等商家发货',
    to: { name: 'orders', query: { status: '1' } },
  },
  {
    label: '已发货',
    value: orderStats.shipped,
    hint: '收货后记得确认',
    to: { name: 'orders', query: { status: '3' } },
  },
  {
    label: '已完成',
    value: orderStats.completed,
    hint: '确认收货的订单',
    to: { name: 'orders', query: { status: '4' } },
  },
  {
    label: '已取消',
    value: orderStats.canceled,
    hint: '已关闭的订单',
    to: { name: 'orders', query: { status: '2' } },
  },
  {
    label: '全部订单',
    value:
      orderStats.pending +
      orderStats.paid +
      orderStats.shipped +
      orderStats.completed +
      orderStats.canceled,
    hint: '每一笔都在这里',
    to: { name: 'orders' },
  },
])

async function loadProfile(): Promise<void> {
  profileLoading.value = true
  profileError.value = ''
  try {
    await auth.ensureProfile()
  } catch (err) {
    profileError.value = getErrorMessage(err)
  } finally {
    profileLoading.value = false
  }
}

// 后端没有「个人中心统计」接口：用 5 次 size=1 的列表请求拿状态数量，再取最近 3 单。
async function loadSummary(): Promise<void> {
  summaryLoading.value = true
  summaryError.value = ''
  try {
    const [pending, paid, canceled, shipped, completed, recent] = await Promise.all([
      orderApi.list({ page: 1, size: 1, status: 0 }),
      orderApi.list({ page: 1, size: 1, status: 1 }),
      orderApi.list({ page: 1, size: 1, status: 2 }),
      orderApi.list({ page: 1, size: 1, status: 3 }),
      orderApi.list({ page: 1, size: 1, status: 4 }),
      orderApi.list({ page: 1, size: 3 }),
    ])
    orderStats.pending = pending.total
    orderStats.paid = paid.total
    orderStats.canceled = canceled.total
    orderStats.shipped = shipped.total
    orderStats.completed = completed.total
    recentOrders.value = recent.list
  } catch (err) {
    summaryError.value = getErrorMessage(err)
  } finally {
    summaryLoading.value = false
  }
}

// 先确认再清会话/购物车，最后回首页；App.vue 的登录态 watcher 也会兜底清理一次。
function logout(): void {
  if (!window.confirm('确定退出当前账号吗？')) return
  auth.logout()
  cart.reset()
  toast.success('已退出登录')
  void router.replace({ name: 'home' })
}

// 资料和订单统计互不阻塞，两个区块分别显示自己的加载态/错误。
onMounted(() => {
  void loadProfile()
  void loadSummary()
})
</script>

<template>
  <div class="account-page page">
    <div class="container">
      <div v-if="profileLoading && !auth.user" class="account-loading surface">
        <LoadingBlock text="正在打开你的账户…" />
      </div>

      <EmptyState
        v-else-if="!auth.user"
        title="暂时无法读取账户信息"
        :description="profileError || '请稍后再试，或者重新登录一次。'"
        icon="user"
      >
        <button type="button" class="btn btn--primary" @click="loadProfile">重新加载</button>
        <RouterLink :to="{ name: 'home' }" class="btn btn--ghost">回到首页</RouterLink>
      </EmptyState>

      <template v-else>
        <!-- 账户头图：头像取昵称/用户名首字母，操作只有继续购物和退出 -->
        <section class="account-hero">
          <div class="account-hero__main">
            <span class="account-avatar">{{ avatarText }}</span>
            <div class="account-hero__copy">
              <span class="eyebrow">My account</span>
              <h1>{{ auth.displayName }}</h1>
              <p>@{{ auth.user?.username }} · {{ roleText }} · 加入于 {{ memberSince }}</p>
            </div>
          </div>
          <div class="account-hero__actions">
            <RouterLink :to="{ name: 'products' }" class="btn btn--primary">
              继续逛逛
              <AppIcon name="arrow-right" :size="16" />
            </RouterLink>
            <RouterLink :to="{ name: 'favorites' }" class="btn btn--ghost btn--sm">
              <AppIcon name="heart" :size="15" />
              我的收藏
            </RouterLink>
            <RouterLink :to="{ name: 'addresses' }" class="btn btn--ghost btn--sm">
              <AppIcon name="map-pin" :size="15" />
              收货地址
            </RouterLink>
            <RouterLink :to="{ name: 'coupons' }" class="btn btn--ghost btn--sm">
              <AppIcon name="coupon" :size="15" />
              优惠券
            </RouterLink>
            <button type="button" class="account-logout" @click="logout">
              <AppIcon name="logout" :size="16" />
              退出登录
            </button>
          </div>
        </section>

        <div v-if="profileError" class="notice notice--error account-notice">
          <span>{{ profileError }}</span>
          <button type="button" class="btn btn--text" @click="loadProfile">重新加载资料</button>
        </div>

        <!-- 订单概览：卡片上的数字来自 /orders?status=x 的 total，点击可跳到对应筛选 -->
        <section class="account-stats" aria-label="订单概览">
          <RouterLink
            v-for="stat in stats"
            :key="stat.label"
            :to="stat.to"
            class="account-stat"
          >
            <span>{{ stat.label }}</span>
            <strong>{{ summaryLoading ? '…' : stat.value }}</strong>
            <small>{{ stat.hint }} <AppIcon name="arrow-right" :size="13" /></small>
          </RouterLink>
        </section>

        <div v-if="summaryError" class="notice notice--error account-notice">
          <span>{{ summaryError }}</span>
          <button type="button" class="btn btn--text" @click="loadSummary">重新加载订单</button>
        </div>

        <div class="account-layout">
          <!-- 最近订单只展示摘要，完整明细在订单详情页 -->
          <section class="account-orders surface">
            <div class="account-section-head">
              <div>
                <span class="eyebrow">Recent orders</span>
                <h2>最近订单</h2>
              </div>
              <RouterLink :to="{ name: 'orders' }" class="btn btn--ghost btn--sm">
                查看全部
                <AppIcon name="arrow-right" :size="14" />
              </RouterLink>
            </div>

            <div v-if="summaryLoading" class="recent-loading">
              <LoadingBlock text="正在整理订单…" />
            </div>

            <div v-else-if="recentOrders.length > 0" class="recent-list">
              <RouterLink
                v-for="order in recentOrders"
                :key="order.id"
                :to="{ name: 'order-detail', params: { id: order.id } }"
                class="recent-order"
              >
                <div class="recent-order__main">
                  <span class="eyebrow">Order</span>
                  <strong>{{ order.order_no }}</strong>
                  <small>{{ formatDate(order.created_at) }}</small>
                </div>
                <div class="recent-order__side">
                  <OrderStatusBadge :status="order.status" :text="order.status_text" />
                  <strong>{{ formatPrice(order.total_amount) }}</strong>
                </div>
              </RouterLink>
            </div>

            <div v-else class="recent-empty">
              <span class="recent-empty__icon"><AppIcon name="package" :size="24" /></span>
              <p>还没有订单记录。</p>
              <RouterLink :to="{ name: 'products' }" class="btn btn--soft btn--sm">
                去挑选好物
              </RouterLink>
            </div>
          </section>

          <!-- 侧栏：只读账户信息与购物车入口；当前版本不支持修改资料 -->
          <aside class="account-side">
            <section class="account-card surface">
              <div class="account-section-head">
                <div>
                  <span class="eyebrow">Profile</span>
                  <h2>账户信息</h2>
                </div>
              </div>
              <dl class="account-fields">
                <div><dt>用户名</dt><dd>{{ auth.user?.username }}</dd></div>
                <div><dt>昵称</dt><dd>{{ auth.user?.nickname || '未填写' }}</dd></div>
                <div><dt>邮箱</dt><dd>{{ auth.user?.email || '未填写' }}</dd></div>
                <div><dt>用户编号</dt><dd>#{{ auth.user?.id }}</dd></div>
                <div><dt>注册时间</dt><dd>{{ memberSince }}</dd></div>
                <div><dt>账号身份</dt><dd>{{ roleText }} · {{ statusText }}</dd></div>
              </dl>
            </section>

            <RouterLink :to="{ name: 'cart' }" class="account-bag">
              <span class="account-bag__icon"><AppIcon name="bag" :size="20" /></span>
              <span class="account-bag__copy">
                <strong>购物车</strong>
                <small>{{ cart.loading ? '正在同步…' : `已有 ${cart.count} 件商品` }}</small>
              </span>
              <AppIcon name="arrow-right" :size="17" />
            </RouterLink>
          </aside>
        </div>
      </template>
    </div>
  </div>
</template>

<style scoped>
.account-loading {
  min-height: 24rem;
}

.account-notice {
  margin-top: 1rem;
}

.account-hero {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 2rem;
  padding: 2rem 2.2rem;
  overflow: hidden;
  border-radius: 2rem;
  color: var(--paper);
  background:
    radial-gradient(circle at 92% 8%, rgba(227, 161, 43, 0.32), transparent 17rem),
    radial-gradient(circle at 8% 100%, rgba(217, 72, 15, 0.2), transparent 18rem),
    var(--ink);
  box-shadow: 0 22px 55px rgba(32, 28, 24, 0.16);
}

.account-hero__main {
  display: flex;
  align-items: center;
  gap: 1.2rem;
  min-width: 0;
}

.account-avatar {
  display: grid;
  place-items: center;
  width: 5.2rem;
  height: 5.2rem;
  flex-shrink: 0;
  border: 1px solid rgba(255, 253, 248, 0.32);
  border-radius: 50%;
  color: var(--paper);
  background: linear-gradient(145deg, #f08a51, #c64310);
  font-family: var(--font-display);
  font-size: 2rem;
  font-weight: 600;
  box-shadow: 0 12px 28px rgba(0, 0, 0, 0.2);
}

.account-hero__copy {
  min-width: 0;
}

.account-hero__copy .eyebrow {
  color: var(--amber);
}

.account-hero__copy h1 {
  margin-top: 0.35rem;
  overflow: hidden;
  font-family: var(--font-display);
  font-size: clamp(2rem, 3.4vw, 2.8rem);
  font-weight: 600;
  line-height: 1.15;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.account-hero__copy p {
  margin-top: 0.45rem;
  color: rgba(255, 248, 236, 0.58);
  font-size: 0.76rem;
}

.account-hero__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 0.7rem;
  flex-shrink: 0;
}

.account-logout {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  min-height: 2.9rem;
  padding: 0 1rem;
  border: 1px solid rgba(255, 248, 236, 0.24);
  border-radius: 999px;
  color: rgba(255, 248, 236, 0.76);
  background: transparent;
  font-size: 0.8rem;
  font-weight: 700;
  transition:
    color 0.2s ease,
    background 0.2s ease,
    border-color 0.2s ease;
}

.account-logout:hover {
  color: var(--paper);
  border-color: rgba(255, 248, 236, 0.5);
  background: rgba(255, 248, 236, 0.08);
}

.account-stats {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 0.85rem;
  margin-top: 1.1rem;
}

.account-stat {
  display: flex;
  flex-direction: column;
  padding: 1.15rem 1.2rem;
  border: 1px solid var(--line);
  border-radius: 1.35rem;
  background: rgba(255, 253, 248, 0.72);
  transition:
    transform 0.25s ease,
    box-shadow 0.25s ease,
    border-color 0.25s ease;
}

.account-stat:hover {
  border-color: var(--line-strong);
  box-shadow: var(--shadow);
  transform: translateY(-2px);
}

.account-stat > span {
  color: var(--ink-2);
  font-size: 0.74rem;
  font-weight: 700;
}

.account-stat > strong {
  margin-top: 0.45rem;
  color: var(--ink);
  font-family: var(--font-display);
  font-size: 2rem;
  font-weight: 600;
  line-height: 1;
}

.account-stat > small {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  margin-top: 0.55rem;
  color: var(--ink-3);
  font-size: 0.65rem;
}

.account-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 20rem;
  align-items: start;
  gap: 1.2rem;
  margin-top: 1.2rem;
}

.account-orders,
.account-card {
  padding: 1.35rem;
}

.account-section-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 1rem;
  margin-bottom: 0.8rem;
}

.account-section-head h2 {
  margin-top: 0.3rem;
  font-family: var(--font-display);
  font-size: 1.45rem;
  font-weight: 600;
}

.recent-loading {
  min-height: 12rem;
}

.recent-list {
  display: grid;
}

.recent-order {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1.2rem;
  padding: 0.95rem 0.3rem;
  border-top: 1px solid var(--line);
  transition: background 0.2s ease;
}

.recent-order:hover {
  background: rgba(217, 72, 15, 0.025);
}

.recent-order__main {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.3rem 0.6rem;
  min-width: 0;
}

.recent-order__main strong {
  color: var(--ink);
  font-size: 0.78rem;
  letter-spacing: 0.02em;
}

.recent-order__main small {
  color: var(--ink-3);
  font-size: 0.65rem;
}

.recent-order__side {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  flex-shrink: 0;
}

.recent-order__side > strong {
  color: var(--accent);
  font-family: var(--font-display);
  font-size: 1.1rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.recent-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.65rem;
  padding: 2.2rem 1rem;
  color: var(--ink-2);
  font-size: 0.78rem;
  text-align: center;
}

.recent-empty__icon {
  display: grid;
  place-items: center;
  width: 3.3rem;
  height: 3.3rem;
  border-radius: 50%;
  color: var(--ink-3);
  background: rgba(32, 28, 24, 0.05);
}

.account-side {
  display: grid;
  gap: 1rem;
}

.account-fields {
  display: grid;
  gap: 0.55rem;
  margin: 0.8rem 0 0;
  padding-top: 0.8rem;
  border-top: 1px solid var(--line);
}

.account-fields div {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 1rem;
  font-size: 0.72rem;
}

.account-fields dt {
  flex-shrink: 0;
  color: var(--ink-3);
}

.account-fields dd {
  margin: 0;
  overflow-wrap: anywhere;
  color: var(--ink-2);
  text-align: right;
}

.account-bag {
  display: flex;
  align-items: center;
  gap: 0.75rem;
  padding: 1rem 1.1rem;
  border: 1px solid rgba(217, 72, 15, 0.14);
  border-radius: 1.3rem;
  color: var(--ink);
  background: var(--accent-soft);
  transition:
    transform 0.2s ease,
    box-shadow 0.2s ease;
}

.account-bag:hover {
  box-shadow: var(--shadow);
  transform: translateY(-2px);
}

.account-bag__icon {
  display: grid;
  place-items: center;
  width: 2.6rem;
  height: 2.6rem;
  flex-shrink: 0;
  border-radius: 0.85rem;
  color: var(--paper);
  background: var(--accent);
}

.account-bag__copy {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 0.15rem;
  min-width: 0;
}

.account-bag__copy strong {
  font-size: 0.82rem;
}

.account-bag__copy small {
  color: var(--ink-2);
  font-size: 0.68rem;
}

@media (max-width: 1020px) {
  .account-layout {
    grid-template-columns: 1fr;
  }

  .account-side {
    grid-template-columns: 1fr 1fr;
    align-items: start;
  }
}

@media (max-width: 820px) {
  .account-hero {
    align-items: flex-start;
    flex-direction: column;
    gap: 1.2rem;
    padding: 1.6rem;
  }

  .account-hero__actions {
    justify-content: flex-start;
  }

  .account-stats {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 640px) {
  .account-avatar {
    width: 4.1rem;
    height: 4.1rem;
    font-size: 1.5rem;
  }

  .account-hero {
    gap: 1rem;
    padding: 1.3rem;
    border-radius: 1.6rem;
  }

  .account-hero__copy h1 {
    white-space: normal;
  }

  .account-stats {
    gap: 0.6rem;
  }

  .account-stat {
    padding: 0.95rem;
  }

  .account-stat > strong {
    font-size: 1.65rem;
  }

  .account-orders,
  .account-card {
    padding: 1.05rem;
  }

  .account-side {
    grid-template-columns: 1fr;
  }

  .recent-order {
    align-items: flex-start;
    flex-direction: column;
    gap: 0.55rem;
  }

  .recent-order__side {
    width: 100%;
    justify-content: space-between;
  }
}
</style>
