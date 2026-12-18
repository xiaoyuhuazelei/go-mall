<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  Delete,
  Edit,
  Picture,
  Plus,
  Refresh,
  Search,
} from '@element-plus/icons-vue'
import PageHeader from '@/components/PageHeader.vue'
import ProductFormDialog from '@/components/ProductFormDialog.vue'
import { fetchCategoryTree } from '@/api/categories'
import {
  deleteProduct,
  fetchProducts,
  updateProductStatus,
} from '@/api/products'
import type {
  CategoryNode,
  Product,
  ProductQuery,
  ProductStatus,
} from '@/types/api'
import { PRODUCT_STATUS_META } from '@/utils/dict'
import { errorMessage, formatDateTime, formatPrice } from '@/utils/format'

interface CategoryOption {
  value: number
  label: string
  children?: CategoryOption[]
}

const route = useRoute()
const router = useRouter()

const loading = ref(false)
const products = ref<Product[]>([])
const categories = ref<CategoryNode[]>([])
const total = ref(0)
const dialogVisible = ref(false)
const editingProduct = ref<Product | null>(null)

const query = reactive({
  page: 1,
  size: 10,
  keyword: '',
  category_id: undefined as number | undefined,
  status: -1,
})

function toCategoryOptions(nodes: CategoryNode[]): CategoryOption[] {
  return nodes.map((node) => ({
    value: node.id,
    label: node.name,
    children: node.children.length ? toCategoryOptions(node.children) : undefined,
  }))
}

const categoryOptions = computed(() => toCategoryOptions(categories.value))

function productStatusMeta(status: ProductStatus) {
  return PRODUCT_STATUS_META[status]
}

function skuSummary(product: Product): string {
  const skus = product.skus ?? []
  if (skus.length === 0) return '—'
  const active = skus.filter((sku) => sku.status === 1)
  const preferred =
    active.find((sku) => sku.is_default) ??
    active[0] ??
    skus.find((sku) => sku.is_default) ??
    skus[0]
  if (!preferred) return '—'
  return skus.length > 1 ? `${preferred.spec} 等 ${skus.length} 个` : preferred.spec
}

function buildParams(): ProductQuery {
  const params: ProductQuery = { page: query.page, size: query.size }
  const keyword = query.keyword.trim()
  if (keyword) params.keyword = keyword
  if (query.category_id) params.category_id = query.category_id
  if (query.status === 0 || query.status === 1) {
    params.status = query.status as ProductStatus
  }
  return params
}

async function loadProducts() {
  loading.value = true
  try {
    const result = await fetchProducts(buildParams())
    products.value = result.list
    total.value = result.total
  } catch (error) {
    ElMessage.error(errorMessage(error, '加载商品失败'))
  } finally {
    loading.value = false
  }
}

async function loadCategories() {
  try {
    categories.value = await fetchCategoryTree()
  } catch (error) {
    ElMessage.error(errorMessage(error, '加载分类失败'))
  }
}

function search() {
  query.page = 1
  void loadProducts()
}

function reset() {
  query.keyword = ''
  query.category_id = undefined
  query.status = -1
  query.page = 1
  void loadProducts()
}

function handlePageChange(page: number) {
  query.page = page
  void loadProducts()
}

function handleSizeChange(size: number) {
  query.size = size
  query.page = 1
  void loadProducts()
}

function openCreate() {
  editingProduct.value = null
  dialogVisible.value = true
}

function openEdit(product: Product) {
  editingProduct.value = product
  dialogVisible.value = true
}

function handleSaved() {
  void loadProducts()
}

function isCancel(error: unknown): boolean {
  return error === 'cancel' || error === 'close'
}

async function toggleStatus(product: Product) {
  const nextStatus: ProductStatus = product.status === 1 ? 0 : 1
  if (nextStatus === 1 && product.stock <= 0) {
    ElMessage.warning('库存为 0 的商品无法上架')
    return
  }
  const action = nextStatus === 1 ? '上架' : '下架'
  try {
    await ElMessageBox.confirm(
      nextStatus === 1
        ? `确认上架「${product.name}」？上架后用户即可在商城中看到并购买。`
        : `确认下架「${product.name}」？下架后用户将无法购买该商品。`,
      `商品${action}`,
      {
        type: 'warning',
        confirmButtonText: `确认${action}`,
        cancelButtonText: '取消',
      },
    )
  } catch (error) {
    if (isCancel(error)) return
    throw error
  }

  try {
    await updateProductStatus(product.id, nextStatus)
    ElMessage.success(`商品已${action}`)
    void loadProducts()
  } catch (error) {
    ElMessage.error(errorMessage(error, `商品${action}失败`))
  }
}

async function removeProduct(product: Product) {
  try {
    await ElMessageBox.confirm(
      `删除后「${product.name}」将不再展示，且不可恢复。`,
      '删除商品',
      {
        type: 'warning',
        confirmButtonText: '确认删除',
        cancelButtonText: '取消',
      },
    )
  } catch (error) {
    if (isCancel(error)) return
    throw error
  }

  try {
    await deleteProduct(product.id)
    ElMessage.success('商品已删除')
    if (products.value.length === 1 && query.page > 1) {
      query.page -= 1
    }
    void loadProducts()
  } catch (error) {
    ElMessage.error(errorMessage(error, '删除商品失败'))
  }
}

onMounted(async () => {
  await Promise.allSettled([loadCategories(), loadProducts()])
  if (route.query.create === '1') {
    openCreate()
    void router.replace({ path: '/products' })
  }
})
</script>

<template>
  <div class="products-page">
    <PageHeader
      eyebrow="CATALOG"
      title="商品管理"
      description="维护商品、SKU 价格与库存、分类和上下架状态；管理端可直接查看包括下架商品在内的全部商品。"
    >
      <template #actions>
        <el-button :icon="Refresh" @click="loadProducts">刷新</el-button>
        <el-button type="primary" :icon="Plus" @click="openCreate">新增商品</el-button>
      </template>
    </PageHeader>

    <section class="filter-card">
      <el-form :model="query" class="filter-form" @submit.prevent="search">
        <el-form-item label="关键词">
          <el-input
            v-model="query.keyword"
            placeholder="搜索商品名称"
            :prefix-icon="Search"
            clearable
            maxlength="32"
            style="width: 210px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="商品分类">
          <el-tree-select
            v-model="query.category_id"
            :data="categoryOptions"
            check-strictly
            filterable
            clearable
            placeholder="全部分类"
            style="width: 185px"
          />
        </el-form-item>
        <el-form-item label="商品状态">
          <el-select v-model="query.status" style="width: 132px">
            <el-option label="全部状态" :value="-1" />
            <el-option label="在售" :value="1" />
            <el-option label="已下架" :value="0" />
          </el-select>
        </el-form-item>
        <el-form-item class="filter-actions">
          <el-button type="primary" :icon="Search" native-type="submit">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </section>

    <section class="table-card">
      <el-table v-loading="loading" :data="products" row-key="id" empty-text="暂无符合条件的商品">
        <el-table-column label="商品" min-width="280">
          <template #default="{ row }">
            <div class="product-cell">
              <el-image v-if="row.cover_url" :src="row.cover_url" fit="cover" class="thumb" lazy>
                <template #error>
                  <div class="thumb thumb--empty">
                    <el-icon><Picture /></el-icon>
                  </div>
                </template>
              </el-image>
              <div v-else class="thumb thumb--empty">
                <el-icon><Picture /></el-icon>
              </div>
              <div class="product-copy">
                <strong class="mall-ellipsis" :title="row.name">{{ row.name }}</strong>
                <span>{{ row.category_name || `分类 #${row.category_id}` }}</span>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="起售价" width="115">
          <template #default="{ row }">
            <span class="mall-money">{{ formatPrice(row.price) }}</span>
          </template>
        </el-table-column>

        <el-table-column label="规格" min-width="150">
          <template #default="{ row }">
            <span class="mall-muted">{{ skuSummary(row) }}</span>
          </template>
        </el-table-column>

        <el-table-column label="可售库存" width="98">
          <template #default="{ row }">
            <span :class="['stock-number', { 'is-empty': row.stock <= 0 }]">
              {{ row.stock }}
            </span>
          </template>
        </el-table-column>

        <el-table-column label="销量" width="88">
          <template #default="{ row }">
            <span class="mall-muted">{{ row.sales }}</span>
          </template>
        </el-table-column>

        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="productStatusMeta(row.status).tag" effect="light" size="small">
              {{ productStatusMeta(row.status).label }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="创建时间" width="165">
          <template #default="{ row }">
            <span class="mall-muted">{{ formatDateTime(row.created_at) }}</span>
          </template>
        </el-table-column>

        <el-table-column label="操作" width="200" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" :icon="Edit" @click="openEdit(row)">编辑</el-button>
            <el-button
              link
              :type="row.status === 1 ? 'warning' : 'success'"
              @click="toggleStatus(row)"
            >
              {{ row.status === 1 ? '下架' : '上架' }}
            </el-button>
            <el-button link type="danger" :icon="Delete" @click="removeProduct(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="table-foot">
        <span class="table-count">共 {{ total }} 件商品</span>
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

    <ProductFormDialog
      v-model="dialogVisible"
      :product="editingProduct"
      :categories="categories"
      @saved="handleSaved"
    />
  </div>
</template>

<style scoped>
.products-page {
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

.table-card :deep(.el-table__inner-wrapper) {
  border-radius: 17px 17px 0 0;
}

.product-cell {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 11px;
}

.thumb {
  display: block;
  width: 44px;
  height: 44px;
  flex: none;
  overflow: hidden;
  border-radius: 11px;
  background: #f2f6fb;
}

.thumb--empty {
  display: flex;
  width: 100%;
  height: 100%;
  align-items: center;
  justify-content: center;
  color: #b1bfd1;
  font-size: 19px;
  background:
    linear-gradient(135deg, rgba(226, 235, 247, 0.75), rgba(243, 247, 252, 0.95));
}

.product-copy {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 4px;
}

.product-copy strong {
  max-width: 230px;
  color: #29364b;
  font-size: 12.5px;
  font-weight: 650;
}

.product-copy span {
  max-width: 230px;
  overflow: hidden;
  color: #98a5b7;
  font-size: 10.5px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.stock-number {
  color: #435169;
  font-size: 12.5px;
  font-variant-numeric: tabular-nums;
}

.stock-number.is-empty {
  color: #e11d48;
  font-weight: 650;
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
  .filter-form :deep(.el-select),
  .filter-form :deep(.el-tree-select) {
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

  .filter-form :deep(.el-form-item) {
    display: flex;
    align-items: center;
  }

  .table-foot {
    align-items: flex-start;
    flex-direction: column;
  }

  .table-foot :deep(.el-pagination) {
    justify-content: flex-start;
  }
}
</style>
