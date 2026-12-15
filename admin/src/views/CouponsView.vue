<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import PageHeader from '@/components/PageHeader.vue'
import { createCoupon, fetchCoupons, updateCouponStatus } from '@/api/coupons'
import type { Coupon, CouponCreatePayload, CouponQuery, CouponStatus } from '@/types/api'
import { COUPON_STATUS_META } from '@/utils/dict'
import { errorMessage, formatDateTime, formatNumber } from '@/utils/format'

const loading = ref(false)
const coupons = ref<Coupon[]>([])
const total = ref(0)
const dialogVisible = ref(false)
const submitting = ref(false)

const query = reactive({
  page: 1,
  size: 10,
  keyword: '',
  status: -1,
})

interface CouponForm {
  title: string
  amount: string
  min_order_amount: string
  total_stock: number
  start_at: string
  end_at: string
}

const form = reactive<CouponForm>({
  title: '',
  amount: '',
  min_order_amount: '',
  total_stock: 100,
  start_at: '',
  end_at: '',
})

function pad(value: number): string {
  return String(value).padStart(2, '0')
}

function toLocalDateTime(value: Date): string {
  return `${value.getFullYear()}-${pad(value.getMonth() + 1)}-${pad(value.getDate())}T${pad(
    value.getHours(),
  )}:${pad(value.getMinutes())}:${pad(value.getSeconds())}`
}

function resetForm() {
  const now = new Date()
  form.title = ''
  form.amount = ''
  form.min_order_amount = ''
  form.total_stock = 100
  form.start_at = toLocalDateTime(now)
  form.end_at = toLocalDateTime(new Date(now.getTime() + 7 * 24 * 60 * 60 * 1000))
}

function buildParams(): CouponQuery {
  const params: CouponQuery = { page: query.page, size: query.size }
  const keyword = query.keyword.trim()
  if (keyword) params.keyword = keyword
  if (query.status === 0 || query.status === 1) {
    params.status = query.status as CouponStatus
  }
  return params
}

async function loadCoupons() {
  loading.value = true
  try {
    const result = await fetchCoupons(buildParams())
    coupons.value = result.list
    total.value = result.total
  } catch (error) {
    ElMessage.error(errorMessage(error, '加载优惠券失败'))
  } finally {
    loading.value = false
  }
}

function search() {
  query.page = 1
  void loadCoupons()
}

function reset() {
  query.keyword = ''
  query.status = -1
  query.page = 1
  void loadCoupons()
}

function handlePageChange(page: number) {
  query.page = page
  void loadCoupons()
}

function handleSizeChange(size: number) {
  query.size = size
  query.page = 1
  void loadCoupons()
}

function statusMeta(status: CouponStatus) {
  return COUPON_STATUS_META[status]
}

function stockPercent(coupon: Coupon): number {
  if (!coupon.total_stock) return 0
  return Math.min(100, Math.round((coupon.issued_count / coupon.total_stock) * 100))
}

function openCreate() {
  resetForm()
  dialogVisible.value = true
}

async function submit() {
  const title = form.title.trim()
  if (!title) {
    ElMessage.warning('请填写优惠券名称')
    return
  }

  const moneyPattern = /^\d+(\.\d{1,2})?$/
  const amountText = form.amount.trim()
  const minOrderText = form.min_order_amount.trim()
  if (!moneyPattern.test(amountText) || Number(amountText) <= 0) {
    ElMessage.warning('优惠金额必须是大于 0 的金额，最多两位小数')
    return
  }
  if (!moneyPattern.test(minOrderText)) {
    ElMessage.warning('使用门槛金额格式不正确')
    return
  }
  if (Number(minOrderText) <= Number(amountText)) {
    ElMessage.warning('使用门槛必须大于优惠金额')
    return
  }
  if (!Number.isInteger(form.total_stock) || form.total_stock < 1) {
    ElMessage.warning('发放总量必须是大于 0 的整数')
    return
  }

  const startAt = new Date(form.start_at)
  const endAt = new Date(form.end_at)
  if (Number.isNaN(startAt.getTime()) || Number.isNaN(endAt.getTime())) {
    ElMessage.warning('请选择开始时间和结束时间')
    return
  }
  if (endAt.getTime() <= startAt.getTime()) {
    ElMessage.warning('结束时间必须晚于开始时间')
    return
  }
  if (endAt.getTime() <= Date.now()) {
    ElMessage.warning('结束时间必须晚于当前时间')
    return
  }

  const payload: CouponCreatePayload = {
    title,
    amount: amountText,
    min_order_amount: minOrderText,
    total_stock: form.total_stock,
    start_at: startAt.toISOString(),
    end_at: endAt.toISOString(),
  }

  submitting.value = true
  try {
    await createCoupon(payload)
    ElMessage.success('优惠券已创建')
    dialogVisible.value = false
    query.page = 1
    await loadCoupons()
  } catch (error) {
    ElMessage.error(errorMessage(error, '创建优惠券失败'))
  } finally {
    submitting.value = false
  }
}

function isCancel(error: unknown): boolean {
  return error === 'cancel' || error === 'close'
}

async function toggleStatus(coupon: Coupon) {
  const nextStatus: CouponStatus = coupon.status === 1 ? 0 : 1
  const action = nextStatus === 1 ? '恢复发放' : '停发'
  const warning =
    nextStatus === 1
      ? `恢复发放后，在有效期内且仍有库存时用户可以继续领取「${coupon.title}」。`
      : `停发后用户不能再领取「${coupon.title}」，但已经领取的券在有效期内仍然可以使用。`
  try {
    await ElMessageBox.confirm(warning, `${action}优惠券`, {
      type: 'warning',
      confirmButtonText: `确认${action}`,
      cancelButtonText: '取消',
    })
  } catch (error) {
    if (isCancel(error)) return
    throw error
  }

  try {
    await updateCouponStatus(coupon.id, nextStatus)
    ElMessage.success(nextStatus === 1 ? '优惠券已恢复发放' : '优惠券已停发')
    void loadCoupons()
  } catch (error) {
    ElMessage.error(errorMessage(error, `${action}失败`))
  }
}

onMounted(loadCoupons)
</script>

<template>
  <div class="coupons-page">
    <PageHeader
      eyebrow="PROMOTIONS"
      title="优惠券管理"
      description="创建满减券并控制发放。停发只阻止新领取，已领取未使用的券在有效期内仍可用；优惠券不支持修改面额、门槛或删除。"
    >
      <template #actions>
        <el-button type="primary" :icon="Plus" @click="openCreate">新建优惠券</el-button>
        <el-button :icon="Refresh" @click="loadCoupons">刷新</el-button>
      </template>
    </PageHeader>

    <section class="filter-card">
      <el-form :model="query" class="filter-form" @submit.prevent="search">
        <el-form-item label="券名称">
          <el-input
            v-model="query.keyword"
            placeholder="输入优惠券名称"
            :prefix-icon="Search"
            clearable
            maxlength="64"
            style="width: 250px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="发放状态">
          <el-select v-model="query.status" style="width: 132px">
            <el-option label="全部状态" :value="-1" />
            <el-option label="发放中" :value="1" />
            <el-option label="已停发" :value="0" />
          </el-select>
        </el-form-item>
        <el-form-item class="filter-actions">
          <el-button type="primary" :icon="Search" native-type="submit">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </section>

    <section class="table-card">
      <el-table v-loading="loading" :data="coupons" row-key="id" empty-text="暂无优惠券">
        <el-table-column label="优惠券" min-width="260">
          <template #default="{ row }">
            <div class="coupon-cell">
              <span class="coupon-badge">¥{{ row.amount }}</span>
              <div class="coupon-copy">
                <strong class="mall-ellipsis">{{ row.title }}</strong>
                <span>满 ¥{{ row.min_order_amount }} 可用 · ID #{{ row.id }}</span>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="发放进度" min-width="170">
          <template #default="{ row }">
            <div class="stock-cell">
              <div class="stock-copy">
                <span>已领 {{ formatNumber(row.issued_count) }}</span>
                <span>/ 总量 {{ formatNumber(row.total_stock) }}</span>
              </div>
              <el-progress
                :percentage="stockPercent(row)"
                :stroke-width="6"
                :show-text="false"
                :color="row.issued_count >= row.total_stock ? '#f59e0b' : '#3b82f6'"
              />
            </div>
          </template>
        </el-table-column>

        <el-table-column label="有效期" width="232">
          <template #default="{ row }">
            <div class="date-range">
              <span>{{ formatDateTime(row.start_at) }}</span>
              <span>至 {{ formatDateTime(row.end_at) }}</span>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="statusMeta(row.status).tag" effect="light" size="small">
              {{ statusMeta(row.status).label }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="创建时间" width="165">
          <template #default="{ row }">
            <span class="mall-muted">{{ formatDateTime(row.created_at) }}</span>
          </template>
        </el-table-column>

        <el-table-column label="操作" width="110" fixed="right">
          <template #default="{ row }">
            <el-button
              link
              :type="row.status === 1 ? 'warning' : 'success'"
              @click="toggleStatus(row)"
            >
              {{ row.status === 1 ? '停发' : '恢复发放' }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="table-foot">
        <span class="table-count">共 {{ formatNumber(total) }} 张优惠券</span>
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

    <el-dialog
      v-model="dialogVisible"
      title="新建优惠券"
      width="540px"
      :close-on-click-modal="false"
      append-to-body
    >
      <el-form :model="form" label-width="112px">
        <el-form-item label="券名称">
          <el-input
            v-model="form.title"
            maxlength="64"
            show-word-limit
            placeholder="例如：满 20 减 5"
          />
        </el-form-item>
        <el-form-item label="优惠金额（元）">
          <el-input v-model="form.amount" placeholder="例如 5.00" maxlength="16" />
        </el-form-item>
        <el-form-item label="使用门槛（元）">
          <el-input v-model="form.min_order_amount" placeholder="例如 20.00" maxlength="16" />
        </el-form-item>
        <el-form-item label="发放总量">
          <el-input-number
            v-model="form.total_stock"
            :min="1"
            :max="1000000"
            :precision="0"
            :step="1"
            controls-position="right"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item label="开始时间">
          <el-date-picker
            v-model="form.start_at"
            type="datetime"
            value-format="YYYY-MM-DDTHH:mm:ss"
            placeholder="选择开始时间"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item label="结束时间">
          <el-date-picker
            v-model="form.end_at"
            type="datetime"
            value-format="YYYY-MM-DDTHH:mm:ss"
            placeholder="选择结束时间"
            style="width: 100%"
          />
        </el-form-item>
      </el-form>
      <p class="form-hint">
        优惠金额必须大于 0 且小于使用门槛，金额最多两位小数。领取和使用共用同一有效期；优惠券创建后不可修改或删除。
      </p>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submit">创建优惠券</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.coupons-page {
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

.coupon-cell {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 11px;
}

.coupon-badge {
  display: grid;
  width: 60px;
  height: 40px;
  flex: none;
  place-items: center;
  border: 1px solid #f6d8bd;
  border-radius: 11px;
  color: #d96b1c;
  background: linear-gradient(135deg, #fff4e6, #fffaf4);
  font-size: 13px;
  font-weight: 750;
}

.coupon-copy {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 4px;
}

.coupon-copy strong {
  max-width: 210px;
  color: #2d3b52;
  font-size: 12.5px;
  font-weight: 650;
}

.coupon-copy span {
  color: #98a5b7;
  font-size: 10.5px;
}

.stock-cell {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.stock-copy {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  color: #7c899c;
  font-size: 11px;
  white-space: nowrap;
}

.date-range {
  display: flex;
  flex-direction: column;
  gap: 4px;
  color: #5c6c84;
  font-size: 11.5px;
  line-height: 1.4;
  white-space: nowrap;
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

.form-hint {
  margin: 0 0 4px 112px;
  color: #8b98aa;
  font-size: 11.5px;
  line-height: 1.6;
}

@media (max-width: 900px) {
  .filter-form {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 0 12px;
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
    grid-column: 1 / -1;
    margin-left: 0;
  }
}

@media (max-width: 700px) {
  .filter-form {
    grid-template-columns: 1fr;
  }

  .table-foot {
    align-items: flex-start;
    flex-direction: column;
  }

  .table-foot :deep(.el-pagination) {
    justify-content: flex-start;
  }

  .form-hint {
    margin-left: 0;
  }
}
</style>
