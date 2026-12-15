<script setup lang="ts">
import { computed, onMounted, ref, type Component } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  ArrowRight,
  Goods,
  Grid,
  Refresh,
  ShoppingCart,
  Tickets,
  TrendCharts,
  User,
  Wallet,
} from '@element-plus/icons-vue'
import PageHeader from '@/components/PageHeader.vue'
import { fetchDashboard } from '@/api/dashboard'
import type { DashboardOverview, Order, OrderStatus } from '@/types/api'
import {
  errorMessage,
  formatDateTime,
  formatNumber,
  formatPrice,
  percent,
} from '@/utils/format'
import { ORDER_STATUS_META } from '@/utils/dict'

const router = useRouter()
const overview = ref<DashboardOverview | null>(null)
const loading = ref(false)

interface KpiCard {
  label: string
  value: string
  sub: string
  icon: Component
  tone: string
}

const kpis = computed<KpiCard[]>(() => {
  const data = overview.value
  if (!data) return []
  return [
    {
      label: '用户总数',
      value: formatNumber(data.user_total),
      sub: `活跃 ${formatNumber(data.user_active)} · 管理员 ${formatNumber(data.user_admins)}`,
      icon: User,
      tone: 'blue',
    },
    {
      label: '商品总数',
      value: formatNumber(data.product_total),
      sub: `在售 ${formatNumber(data.product_on_shelf)} · 下架 ${formatNumber(data.product_off_shelf)}`,
      icon: Goods,
      tone: 'violet',
    },
    {
      label: '订单总数',
      value: formatNumber(data.order_total),
      sub: `待支付 ${formatNumber(data.order_pending)} · 待发货 ${formatNumber(data.order_paid)} · 已发货 ${formatNumber(data.order_shipped)} · 已完成 ${formatNumber(data.order_completed)}`,
      icon: Tickets,
      tone: 'amber',
    },
    {
      label: '已支付销售额',
      value: formatPrice(data.sales_amount),
      sub: '累计已支付订单金额',
      icon: Wallet,
      tone: 'green',
    },
    {
      label: '今日订单',
      value: formatNumber(data.today_order_total),
      sub: '今日新增订单',
      icon: ShoppingCart,
      tone: 'cyan',
    },
    {
      label: '今日销售额',
      value: formatPrice(data.today_sales_amount),
      sub: '今日已支付金额',
      icon: TrendCharts,
      tone: 'rose',
    },
  ]
})

const orderTotal = computed(() => overview.value?.order_total ?? 0)

const orderSegments = computed(() => {
  const data = overview.value
  if (!data) return []
  return [
    { key: 'pending', label: '待支付', value: data.order_pending, color: '#f59e0b' },
    { key: 'paid', label: '待发货', value: data.order_paid, color: '#10b981' },
    { key: 'shipped', label: '已发货', value: data.order_shipped, color: '#3b82f6' },
    { key: 'completed', label: '已完成', value: data.order_completed, color: '#8b5cf6' },
    { key: 'canceled', label: '已取消', value: data.order_canceled, color: '#94a3b8' },
  ]
})

const donutStyle = computed(() => {
  const total = orderTotal.value
  if (!total) return { background: '#e9eef6' }
  let cursor = 0
  const stops = orderSegments.value.map((item) => {
    const start = cursor
    cursor += (item.value / total) * 100
    return `${item.color} ${start}% ${cursor}%`
  })
  return { background: `conic-gradient(${stops.join(', ')})` }
})

const onShelfPercent = computed(() =>
  percent(overview.value?.product_on_shelf ?? 0, overview.value?.product_total ?? 0),
)
const offShelfPercent = computed(() =>
  percent(overview.value?.product_off_shelf ?? 0, overview.value?.product_total ?? 0),
)

function statusMeta(status: OrderStatus) {
  return ORDER_STATUS_META[status]
}

async function load() {
  if (loading.value) return
  loading.value = true
  try {
    overview.value = await fetchDashboard()
  } catch (error) {
    if (overview.value) {
      ElMessage.error(errorMessage(error, '刷新数据失败'))
    } else {
      ElMessage.error(errorMessage(error, '加载概览数据失败'))
    }
  } finally {
    loading.value = false
  }
}

function openOrder(order: Order) {
  void router.push({ path: '/orders', query: { keyword: order.order_no } })
}

function go(path: string, query?: Record<string, string>) {
  void router.push({ path, query })
}

onMounted(load)
</script>

<template>
  <div class="dashboard">
    <PageHeader
      eyebrow="OPERATIONS OVERVIEW"
      title="数据概览"
      description="从商品、订单到用户，快速掌握商城当前的运营状态。"
    >
      <template #actions>
        <div class="updated">
          <span>最近更新</span>
          <strong>{{ formatDateTime(overview?.generated_at) }}</strong>
        </div>
        <el-button :icon="Refresh" :loading="loading" @click="load">刷新数据</el-button>
      </template>
    </PageHeader>

    <template v-if="overview">
      <section class="kpi-grid">
        <article v-for="item in kpis" :key="item.label" class="kpi-card">
          <div class="kpi-card__top">
            <span class="kpi-icon" :class="`tone-${item.tone}`">
              <el-icon :size="20"><component :is="item.icon" /></el-icon>
            </span>
            <span class="kpi-label">{{ item.label }}</span>
          </div>
          <div class="kpi-value">{{ item.value }}</div>
          <div class="kpi-sub">{{ item.sub }}</div>
        </article>
      </section>

      <section class="insight-grid">
        <article class="panel order-panel">
          <div class="panel-head">
            <div>
              <h3 class="panel-title">订单状态分布</h3>
              <p class="panel-sub">按当前全部订单统计</p>
            </div>
            <span class="panel-badge">共 {{ formatNumber(orderTotal) }} 单</span>
          </div>

          <div class="order-chart">
            <div class="donut" :style="donutStyle">
              <div class="donut-hole">
                <strong>{{ formatNumber(orderTotal) }}</strong>
                <span>全部订单</span>
              </div>
            </div>

            <ul class="legend">
              <li v-for="item in orderSegments" :key="item.key" class="legend-row">
                <span class="legend-name">
                  <i :style="{ background: item.color }" />
                  {{ item.label }}
                </span>
                <span class="legend-numbers">
                  <strong>{{ formatNumber(item.value) }}</strong>
                  <small>{{ percent(item.value, orderTotal) }}%</small>
                </span>
              </li>
            </ul>
          </div>
        </article>

        <article class="panel product-panel">
          <div class="panel-head">
            <div>
              <h3 class="panel-title">商品状态</h3>
              <p class="panel-sub">在售与下架商品占比</p>
            </div>
            <el-icon class="panel-watermark"><Goods /></el-icon>
          </div>

          <div class="shelf-summary">
            <div>
              <strong>{{ formatNumber(overview.product_total) }}</strong>
              <span>件商品</span>
            </div>
            <div class="shelf-rate">{{ onShelfPercent }}%<small>在售</small></div>
          </div>

          <div class="shelf-bars">
            <div class="shelf-line">
              <div class="shelf-line__copy">
                <span><i class="dot dot--green" />在售</span>
                <strong>{{ formatNumber(overview.product_on_shelf) }}</strong>
              </div>
              <div class="bar"><span :style="{ width: `${onShelfPercent}%` }" /></div>
            </div>
            <div class="shelf-line">
              <div class="shelf-line__copy">
                <span><i class="dot dot--gray" />下架</span>
                <strong>{{ formatNumber(overview.product_off_shelf) }}</strong>
              </div>
              <div class="bar bar--gray"><span :style="{ width: `${offShelfPercent}%` }" /></div>
            </div>
          </div>
        </article>

        <article class="panel quick-panel">
          <div class="panel-head">
            <div>
              <h3 class="panel-title">快捷操作</h3>
              <p class="panel-sub">进入常用管理入口</p>
            </div>
          </div>

          <div class="quick-list">
            <button type="button" class="quick-item" @click="go('/products', { create: '1' })">
              <span class="quick-icon tone-blue"><el-icon><Goods /></el-icon></span>
              <span class="quick-copy">
                <strong>新增商品</strong>
                <small>录入价格与库存</small>
              </span>
              <el-icon class="quick-arrow"><ArrowRight /></el-icon>
            </button>
            <button type="button" class="quick-item" @click="go('/orders')">
              <span class="quick-icon tone-amber"><el-icon><Tickets /></el-icon></span>
              <span class="quick-copy">
                <strong>查看订单</strong>
                <small>跟踪交易状态</small>
              </span>
              <el-icon class="quick-arrow"><ArrowRight /></el-icon>
            </button>
            <button type="button" class="quick-item" @click="go('/categories')">
              <span class="quick-icon tone-violet"><el-icon><Grid /></el-icon></span>
              <span class="quick-copy">
                <strong>管理分类</strong>
                <small>维护分类树结构</small>
              </span>
              <el-icon class="quick-arrow"><ArrowRight /></el-icon>
            </button>
          </div>
        </article>
      </section>

      <section class="panel recent-panel">
        <div class="panel-head">
          <div>
            <h3 class="panel-title">最近订单</h3>
            <p class="panel-sub">最新创建的 5 笔订单</p>
          </div>
          <el-button link type="primary" @click="go('/orders')">
            查看全部
            <el-icon class="el-icon--right"><ArrowRight /></el-icon>
          </el-button>
        </div>

        <el-table
          :data="overview.recent_orders"
          class="recent-table"
          empty-text="暂无订单数据"
          @row-click="openOrder"
        >
          <el-table-column label="订单号" min-width="210">
            <template #default="{ row }">
              <span class="order-no">{{ row.order_no }}</span>
            </template>
          </el-table-column>
          <el-table-column label="用户" width="100">
            <template #default="{ row }">
              <span class="user-id">#{{ row.user_id }}</span>
            </template>
          </el-table-column>
          <el-table-column label="订单金额" width="130">
            <template #default="{ row }">
              <span class="mall-money">{{ formatPrice(row.total_amount) }}</span>
            </template>
          </el-table-column>
          <el-table-column label="状态" width="110">
            <template #default="{ row }">
              <el-tag :type="statusMeta(row.status).tag" effect="light" size="small">
                {{ statusMeta(row.status).label }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="下单时间" width="170">
            <template #default="{ row }">
              <span class="mall-muted">{{ formatDateTime(row.created_at) }}</span>
            </template>
          </el-table-column>
        </el-table>
      </section>
    </template>

    <div v-else class="panel first-load">
      <el-skeleton :rows="9" animated />
    </div>
  </div>
</template>

<style scoped>
.dashboard {
  min-width: 0;
}

.updated {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding-right: 6px;
  text-align: right;
}

.updated span {
  color: var(--mall-muted);
  font-size: 10.5px;
}

.updated strong {
  color: #475569;
  font-size: 11.5px;
  font-weight: 600;
}

.kpi-grid {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 15px;
  margin-bottom: 18px;
}

.kpi-card {
  position: relative;
  min-width: 0;
  padding: 18px 18px 17px;
  overflow: hidden;
  border: 1px solid var(--mall-border);
  border-radius: 17px;
  background: #fff;
  box-shadow: 0 8px 22px rgba(20, 39, 72, 0.035);
  transition:
    transform 0.18s ease,
    box-shadow 0.18s ease;
}

.kpi-card:hover {
  transform: translateY(-2px);
  box-shadow: var(--mall-card-shadow);
}

.kpi-card__top {
  display: flex;
  align-items: center;
  gap: 9px;
}

.kpi-icon {
  display: grid;
  width: 35px;
  height: 35px;
  flex: none;
  place-items: center;
  border-radius: 11px;
}

.kpi-label {
  overflow: hidden;
  color: #6f7d92;
  font-size: 12px;
  font-weight: 500;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.kpi-value {
  margin-top: 15px;
  overflow: hidden;
  color: var(--mall-ink);
  font-size: 25px;
  font-weight: 760;
  letter-spacing: -0.035em;
  line-height: 1.1;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.kpi-sub {
  margin-top: 7px;
  overflow: hidden;
  color: #9aa6b8;
  font-size: 10.5px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.tone-blue {
  color: #2563eb;
  background: #eaf1ff;
}

.tone-violet {
  color: #7c3aed;
  background: #f1ecff;
}

.tone-amber {
  color: #d97706;
  background: #fff4e5;
}

.tone-green {
  color: #059669;
  background: #e7f8f1;
}

.tone-cyan {
  color: #0891b2;
  background: #e6f7fb;
}

.tone-rose {
  color: #e11d48;
  background: #ffedf2;
}

.insight-grid {
  display: grid;
  grid-template-columns: 1.3fr 0.86fr 0.8fr;
  gap: 16px;
  align-items: stretch;
  margin-bottom: 18px;
}

.panel {
  min-width: 0;
  padding: 19px 21px 20px;
  border: 1px solid var(--mall-border);
  border-radius: 18px;
  background: #fff;
  box-shadow: 0 10px 28px rgba(20, 39, 72, 0.045);
}

.panel-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 15px;
}

.panel-title {
  color: var(--mall-ink);
  font-size: 14.5px;
  font-weight: 720;
  letter-spacing: -0.015em;
}

.panel-sub {
  margin-top: 4px;
  color: var(--mall-muted);
  font-size: 10.5px;
}

.panel-badge {
  flex: none;
  padding: 4px 9px;
  border: 1px solid #e7eef9;
  border-radius: 999px;
  color: #6d7f97;
  background: #f8fafd;
  font-size: 10.5px;
  font-weight: 600;
}

.panel-watermark {
  color: #e8eef8;
  font-size: 30px;
}

.order-chart {
  display: flex;
  align-items: center;
  gap: 25px;
  padding-top: 5px;
}

.donut {
  display: grid;
  width: 146px;
  height: 146px;
  flex: none;
  place-items: center;
  border-radius: 50%;
}

.donut-hole {
  display: flex;
  width: 102px;
  height: 102px;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
  background: #fff;
  box-shadow: inset 0 0 0 1px #f0f4fa;
}

.donut-hole strong {
  color: var(--mall-ink);
  font-size: 24px;
  font-weight: 760;
  letter-spacing: -0.03em;
}

.donut-hole span {
  margin-top: 2px;
  color: var(--mall-muted);
  font-size: 10px;
}

.legend {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 8px;
}

.legend-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 10px;
  border-radius: 10px;
  background: #f8fafd;
}

.legend-name {
  display: flex;
  align-items: center;
  gap: 7px;
  color: #58677d;
  font-size: 11.5px;
  white-space: nowrap;
}

.legend-name i {
  width: 7px;
  height: 7px;
  flex: none;
  border-radius: 50%;
}

.legend-numbers {
  display: flex;
  align-items: baseline;
  gap: 8px;
}

.legend-numbers strong {
  color: #2b384d;
  font-size: 13px;
  font-variant-numeric: tabular-nums;
}

.legend-numbers small {
  color: #9ba8bb;
  font-size: 10px;
}

.shelf-summary {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 18px;
}

.shelf-summary > div:first-child {
  display: flex;
  align-items: baseline;
  gap: 5px;
}

.shelf-summary strong {
  color: var(--mall-ink);
  font-size: 30px;
  font-weight: 760;
  letter-spacing: -0.04em;
  line-height: 1;
}

.shelf-summary span {
  color: var(--mall-muted);
  font-size: 10.5px;
}

.shelf-rate {
  color: #10b981;
  font-size: 20px;
  font-weight: 750;
  line-height: 1;
}

.shelf-rate small {
  margin-left: 3px;
  color: #93a0b2;
  font-size: 9.5px;
  font-weight: 500;
}

.shelf-bars {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.shelf-line__copy {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 7px;
  color: #65748a;
  font-size: 11px;
}

.shelf-line__copy span {
  display: flex;
  align-items: center;
  gap: 6px;
}

.shelf-line__copy strong {
  color: #435168;
  font-size: 11.5px;
}

.dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
}

.dot--green {
  background: #10b981;
}

.dot--gray {
  background: #94a3b8;
}

.bar {
  height: 7px;
  overflow: hidden;
  border-radius: 999px;
  background: #eef3f9;
}

.bar span {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: linear-gradient(90deg, #22c58b, #14b8a6);
}

.bar--gray span {
  background: linear-gradient(90deg, #a8b4c5, #94a3b8);
}

.quick-list {
  display: flex;
  flex-direction: column;
  gap: 9px;
}

.quick-item {
  display: flex;
  width: 100%;
  align-items: center;
  gap: 11px;
  padding: 10px;
  border: 1px solid #edf2f8;
  border-radius: 12px;
  color: inherit;
  background: #fbfdff;
  cursor: pointer;
  text-align: left;
  transition:
    border-color 0.18s ease,
    background 0.18s ease,
    transform 0.18s ease;
}

.quick-item:hover {
  border-color: #cfdff8;
  background: #f7faff;
  transform: translateX(2px);
}

.quick-icon {
  display: grid;
  width: 33px;
  height: 33px;
  flex: none;
  place-items: center;
  border-radius: 10px;
}

.quick-copy {
  display: flex;
  min-width: 0;
  flex: 1;
  flex-direction: column;
  gap: 3px;
}

.quick-copy strong {
  color: #344157;
  font-size: 12px;
  font-weight: 650;
}

.quick-copy small {
  color: #97a4b6;
  font-size: 10px;
}

.quick-arrow {
  color: #b3bfce;
  font-size: 13px;
}

.recent-panel {
  padding-bottom: 14px;
}

.recent-table {
  width: 100%;
  cursor: pointer;
}

.order-no {
  color: #2a3850;
  font-size: 12px;
  font-weight: 650;
  font-variant-numeric: tabular-nums;
}

.user-id {
  color: #6b7b93;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}

.first-load {
  min-height: 380px;
}

@media (max-width: 1320px) {
  .kpi-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }

  .insight-grid {
    grid-template-columns: 1.15fr 0.85fr;
  }

  .quick-panel {
    grid-column: 1 / -1;
  }

  .quick-list {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (max-width: 900px) {
  .insight-grid {
    grid-template-columns: 1fr;
  }

  .quick-panel {
    grid-column: auto;
  }
}

@media (max-width: 760px) {
  .updated {
    display: none;
  }

  .kpi-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 11px;
  }

  .kpi-card {
    padding: 15px;
  }

  .kpi-value {
    font-size: 22px;
  }

  .order-chart {
    gap: 16px;
  }

  .donut {
    width: 124px;
    height: 124px;
  }

  .donut-hole {
    width: 86px;
    height: 86px;
  }

  .donut-hole strong {
    font-size: 20px;
  }

  .quick-list {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 500px) {
  .kpi-grid {
    grid-template-columns: 1fr;
  }

  .order-chart {
    align-items: stretch;
    flex-direction: column;
  }

  .donut {
    margin: 0 auto;
  }
}
</style>
