<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh, Search, Tickets, View } from '@element-plus/icons-vue'
import PageHeader from '@/components/PageHeader.vue'
import { fetchOrder, fetchOrders, shipOrder } from '@/api/orders'
import type { Order, OrderQuery, OrderStatus, PageResult } from '@/types/api'
import { ORDER_STATUS_META } from '@/utils/dict'
import { errorMessage, formatDateTime, formatNumber, formatPrice } from '@/utils/format'

const route = useRoute()

const loading = ref(false)
const orders = ref<Order[]>([])
const total = ref(0)
const drawerVisible = ref(false)
const detailLoading = ref(false)
const detail = ref<Order | null>(null)
const shippingId = ref<number | null>(null)

const query = reactive({
  page: 1,
  size: 10,
  keyword: '',
  status: -1,
})

const itemCount = computed(
  () => detail.value?.items?.reduce((sum, item) => sum + item.quantity, 0) ?? 0,
)

function orderMeta(status: OrderStatus) {
  return ORDER_STATUS_META[status]
}

function buildParams(): OrderQuery {
  const params: OrderQuery = { page: query.page, size: query.size }
  const keyword = query.keyword.trim()
  if (keyword) params.keyword = keyword
  if (query.status >= 0 && query.status <= 4) {
    params.status = query.status as OrderStatus
  }
  return params
}

async function loadOrders() {
  loading.value = true
  try {
    const result: PageResult<Order> = await fetchOrders(buildParams())
    orders.value = result.list
    total.value = result.total
  } catch (error) {
    ElMessage.error(errorMessage(error, '加载订单失败'))
  } finally {
    loading.value = false
  }
}

function search() {
  query.page = 1
  void loadOrders()
}

function reset() {
  query.keyword = ''
  query.status = -1
  query.page = 1
  void loadOrders()
}

function handlePageChange(page: number) {
  query.page = page
  void loadOrders()
}

function handleSizeChange(size: number) {
  query.size = size
  query.page = 1
  void loadOrders()
}

async function openDetail(order: Order) {
  drawerVisible.value = true
  detail.value = null
  detailLoading.value = true
  try {
    detail.value = await fetchOrder(order.id)
  } catch (error) {
    ElMessage.error(errorMessage(error, '加载订单详情失败'))
  } finally {
    detailLoading.value = false
  }
}

// 发货：只有已支付订单可操作；确认后刷新列表与已打开的详情抽屉。
async function handleShip(order: Order) {
  try {
    await ElMessageBox.confirm(`确认把订单 ${order.order_no} 标记为已发货吗？`, '发货确认', {
      type: 'warning',
      confirmButtonText: '确认发货',
      cancelButtonText: '取消',
    })
  } catch {
    return
  }
  shippingId.value = order.id
  try {
    await shipOrder(order.id)
    ElMessage.success('订单已发货')
    await loadOrders()
    if (drawerVisible.value && detail.value && detail.value.id === order.id) {
      detail.value = await fetchOrder(order.id)
    }
  } catch (error) {
    ElMessage.error(errorMessage(error, '发货失败'))
  } finally {
    shippingId.value = null
  }
}

watch(
  () => route.query.keyword,
  (value) => {
    if (typeof value === 'string' && value && value !== query.keyword) {
      query.keyword = value
      query.page = 1
      void loadOrders()
    }
  },
)

onMounted(() => {
  const keyword = route.query.keyword
  if (typeof keyword === 'string') query.keyword = keyword
  void loadOrders()
})
</script>

<template>
  <div class="orders-page">
    <PageHeader
      eyebrow="TRANSACTIONS"
      title="订单管理"
      description="查看全部用户的订单与商品快照明细，支持按订单号、收货人、手机号和状态快速检索。"
    >
      <template #actions>
        <el-button :icon="Refresh" @click="loadOrders">刷新</el-button>
      </template>
    </PageHeader>

    <section class="filter-card">
      <el-form :model="query" class="filter-form" @submit.prevent="search">
        <el-form-item label="关键字">
          <el-input
            v-model="query.keyword"
            placeholder="订单号 / 收货人 / 手机号"
            :prefix-icon="Search"
            clearable
            maxlength="32"
            style="width: 260px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="订单状态">
          <el-select v-model="query.status" style="width: 142px">
            <el-option label="全部状态" :value="-1" />
            <el-option label="待支付" :value="0" />
            <el-option label="已支付" :value="1" />
            <el-option label="已发货" :value="3" />
            <el-option label="已完成" :value="4" />
            <el-option label="已取消" :value="2" />
          </el-select>
        </el-form-item>
        <el-form-item class="filter-actions">
          <el-button type="primary" :icon="Search" native-type="submit">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </section>

    <section class="table-card">
      <el-table v-loading="loading" :data="orders" row-key="id" empty-text="暂无符合条件的订单">
        <el-table-column label="订单号" min-width="205">
          <template #default="{ row }">
            <span class="order-no">{{ row.order_no }}</span>
          </template>
        </el-table-column>

        <el-table-column label="下单用户" width="105">
          <template #default="{ row }">
            <span class="user-badge">#{{ row.user_id }}</span>
          </template>
        </el-table-column>

        <el-table-column label="收货信息" min-width="190">
          <template #default="{ row }">
            <div class="receiver">
              <strong>{{ row.receiver_name }}</strong>
              <span>{{ row.receiver_phone }}</span>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="实付金额" width="125">
          <template #default="{ row }">
            <span class="mall-money">{{ formatPrice(row.total_amount) }}</span>
          </template>
        </el-table-column>

        <el-table-column label="状态" width="105">
          <template #default="{ row }">
            <el-tag :type="orderMeta(row.status).tag" effect="light" size="small">
              {{ orderMeta(row.status).label }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="下单时间" width="170">
          <template #default="{ row }">
            <span class="mall-muted">{{ formatDateTime(row.created_at) }}</span>
          </template>
        </el-table-column>

        <el-table-column label="操作" width="150" fixed="right">
          <template #default="{ row }">
            <el-button
              v-if="row.status === 1"
              link
              type="primary"
              :loading="shippingId === row.id"
              @click="handleShip(row)"
            >
              发货
            </el-button>
            <el-button link type="primary" :icon="View" @click="openDetail(row)">详情</el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="table-foot">
        <span class="table-count">共 {{ formatNumber(total) }} 笔订单</span>
        <el-pagination
          v-model:current-page="query.page"
          v-model:page-size="query.size"
          :total="total"
          :page-sizes="[10, 20, 50]"
          layout="sizes, prev, pager, next, jumper"
          background
          @current-change="handlePageChange"
          @size-change="handleSizeChange"
        />
      </div>
    </section>

    <el-drawer v-model="drawerVisible" title="订单详情" size="540px">
      <div v-loading="detailLoading" class="detail-wrap">
        <template v-if="detail">
          <div class="detail-head">
            <div>
              <span>订单号</span>
              <strong>{{ detail.order_no }}</strong>
            </div>
            <el-tag :type="orderMeta(detail.status).tag" effect="light">
              {{ orderMeta(detail.status).label }}
            </el-tag>
          </div>

          <div class="amount-card">
            <span>实付金额</span>
            <strong>{{ formatPrice(detail.total_amount) }}</strong>
            <small>
              共 {{ itemCount }} 件商品<template v-if="Number(detail.discount_amount) > 0">
                · 商品合计 {{ formatPrice(detail.original_amount) }} · 优惠券
                -{{ formatPrice(detail.discount_amount) }}{{ detail.coupon_title ? '（' + detail.coupon_title + '）' : '' }}
              </template>
            </small>
          </div>

          <el-descriptions :column="1" border size="small" class="detail-desc">
            <el-descriptions-item label="下单用户">#{{ detail.user_id }}</el-descriptions-item>
            <el-descriptions-item label="收货人">{{ detail.receiver_name }}</el-descriptions-item>
            <el-descriptions-item label="联系电话">{{ detail.receiver_phone }}</el-descriptions-item>
            <el-descriptions-item label="收货地址">{{ detail.receiver_address }}</el-descriptions-item>
            <el-descriptions-item label="买家备注">{{ detail.remark || '无' }}</el-descriptions-item>
            <el-descriptions-item v-if="detail.coupon_title" label="使用优惠券">
              {{ detail.coupon_title }}（-{{ formatPrice(detail.discount_amount) }}）
            </el-descriptions-item>
            <el-descriptions-item label="下单时间">
              {{ formatDateTime(detail.created_at) }}
            </el-descriptions-item>
            <el-descriptions-item v-if="detail.paid_at" label="支付时间">
              {{ formatDateTime(detail.paid_at) }}
            </el-descriptions-item>
          </el-descriptions>

          <div class="items-head">
            <strong>商品明细</strong>
            <span>下单时快照，含 SKU 规格/编码，不受后续商品改名调价影响</span>
          </div>

          <el-table :data="detail.items || []" size="small" border empty-text="暂无商品明细">
            <el-table-column label="商品" min-width="165">
              <template #default="{ row }">
                <div class="item-product">
                  <strong>{{ row.product_name }}</strong>
                  <span v-if="row.sku_spec" class="item-sku">规格：{{ row.sku_spec }}</span>
                  <span>
                    商品 #{{ row.product_id }}
                    <template v-if="row.sku_id"> · SKU #{{ row.sku_id }}</template>
                    <template v-if="row.sku_code">（{{ row.sku_code }}）</template>
                  </span>
                </div>
              </template>
            </el-table-column>
            <el-table-column label="单价" width="86" align="right">
              <template #default="{ row }">{{ formatPrice(row.price) }}</template>
            </el-table-column>
            <el-table-column label="数量" width="62" align="center" prop="quantity" />
            <el-table-column label="小计" width="92" align="right">
              <template #default="{ row }">
                <span class="mall-money">{{ formatPrice(row.amount) }}</span>
              </template>
            </el-table-column>
          </el-table>

          <div class="detail-total">
            <span>实付合计</span>
            <strong>{{ formatPrice(detail.total_amount) }}</strong>
          </div>

          <div v-if="detail.status === 1" class="detail-actions">
            <el-button type="primary" :loading="shippingId === detail.id" @click="handleShip(detail)">
              标记发货
            </el-button>
          </div>
        </template>

        <el-empty v-else-if="!detailLoading" description="未找到订单详情">
          <template #image>
            <el-icon class="empty-icon"><Tickets /></el-icon>
          </template>
        </el-empty>
      </div>
    </el-drawer>
  </div>
</template>

<style scoped>
.orders-page {
  min-width: 0;
}

.filter-card {
  margin-bottom: 16px;
  padding: 17px 20px 2px;
  border: 1px solid var(--mall-border);
  border-radius: 17px;
  background: #fff;
  box-shadow: 0 8px 24px rgba(20, 39, 72, 0.035);
}

.filter-form {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 0 6px;
}

.filter-form :deep(.el-form-item) {
  margin-right: 14px;
  margin-bottom: 15px;
}

.filter-form :deep(.el-form-item__label) {
  color: #69778c;
  font-size: 12px;
}

.filter-actions {
  margin-left: auto;
}

.table-card {
  overflow: hidden;
  border: 1px solid var(--mall-border);
  border-radius: 17px;
  background: #fff;
  box-shadow: 0 10px 28px rgba(20, 39, 72, 0.045);
}

.table-card :deep(.el-table::before) {
  display: none;
}

.order-no {
  color: #2b3a51;
  font-size: 12px;
  font-weight: 650;
  font-variant-numeric: tabular-nums;
}

.user-badge {
  display: inline-flex;
  padding: 3px 8px;
  border-radius: 7px;
  color: #5c6f89;
  background: #f2f6fb;
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}

.receiver {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.receiver strong {
  color: #36445b;
  font-size: 12px;
  font-weight: 600;
}

.receiver span {
  color: #97a4b6;
  font-size: 10.5px;
  font-variant-numeric: tabular-nums;
}

.table-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 15px 18px;
  border-top: 1px solid #eff3f9;
}

.table-count {
  color: #8b98aa;
  font-size: 11.5px;
  white-space: nowrap;
}

.table-foot :deep(.el-pagination) {
  flex-wrap: wrap;
  justify-content: flex-end;
  row-gap: 6px;
}

.detail-wrap {
  min-height: 260px;
}

.detail-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
  margin-bottom: 16px;
}

.detail-head > div {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 5px;
}

.detail-head span {
  color: #93a0b2;
  font-size: 10.5px;
}

.detail-head strong {
  overflow: hidden;
  color: var(--mall-ink);
  font-size: 14px;
  font-weight: 720;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}

.amount-card {
  display: flex;
  align-items: baseline;
  gap: 8px;
  margin-bottom: 18px;
  padding: 16px 18px;
  border-radius: 13px;
  background:
    radial-gradient(circle at 100% 0%, rgba(37, 99, 235, 0.14), transparent 14rem),
    linear-gradient(135deg, #f3f8ff, #f8fbff);
}

.amount-card span {
  color: #7d8ca2;
  font-size: 11px;
}

.amount-card strong {
  color: #1d3559;
  font-size: 25px;
  font-weight: 760;
  letter-spacing: -0.03em;
  font-variant-numeric: tabular-nums;
}

.amount-card small {
  margin-left: auto;
  color: #93a1b4;
  font-size: 10.5px;
}

.detail-desc {
  margin-bottom: 20px;
}

.detail-desc :deep(.el-descriptions__label) {
  width: 88px;
  color: #7d8ca2;
  font-size: 11px;
}

.detail-desc :deep(.el-descriptions__content) {
  color: #37465d;
  font-size: 12px;
  line-height: 1.6;
}

.items-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 10px;
}

.items-head strong {
  color: #344157;
  font-size: 12.5px;
  font-weight: 650;
}

.items-head span {
  color: #a0acbd;
  font-size: 10px;
  text-align: right;
}

.item-product {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.item-product strong {
  color: #344157;
  font-size: 11.5px;
  font-weight: 600;
  line-height: 1.4;
}

.item-product span {
  color: #a2aebe;
  font-size: 9.5px;
}

.item-product .item-sku {
  color: #687b94;
  font-size: 10.5px;
}

.detail-total {
  display: flex;
  align-items: baseline;
  justify-content: flex-end;
  gap: 14px;
  margin-top: 14px;
  padding-top: 14px;
  border-top: 1px dashed #dce6f3;
}

.detail-total span {
  color: #8895a8;
  font-size: 11px;
}

.detail-total strong {
  color: var(--mall-ink);
  font-size: 20px;
  font-weight: 760;
  letter-spacing: -0.02em;
  font-variant-numeric: tabular-nums;
}

.empty-icon {
  color: #c3cfde;
  font-size: 54px;
}

.detail-actions {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}

@media (max-width: 900px) {
  .filter-form {
    display: grid;
    grid-template-columns: 1fr;
    gap: 0;
  }

  .filter-form :deep(.el-form-item) {
    margin-right: 0;
  }

  .filter-form :deep(.el-form-item__content),
  .filter-form :deep(.el-input),
  .filter-form :deep(.el-select) {
    width: 100% !important;
  }

  .filter-actions {
    margin-left: 0;
  }
}

@media (max-width: 700px) {
  .table-foot {
    align-items: flex-start;
    flex-direction: column;
  }

  .table-foot :deep(.el-pagination) {
    justify-content: flex-start;
  }
}
</style>
