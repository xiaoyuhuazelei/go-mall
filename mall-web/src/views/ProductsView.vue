<script setup lang="ts">
/**
 * 全部商品页：关键词、分类、价格区间和排序都同步到 URL query。
 * 筛选项是表单草稿，只有提交/切换分类/翻页时才写回路由；列表请求用序号丢弃过期响应。
 */
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { fetchCategoryTree } from '@/api/categories'
import { getErrorMessage } from '@/api/http'
import { fetchProducts } from '@/api/products'
import AppIcon from '@/components/AppIcon.vue'
import AppPagination from '@/components/AppPagination.vue'
import EmptyState from '@/components/EmptyState.vue'
import ProductCard from '@/components/ProductCard.vue'
import type { CategoryNode, Product, ProductQuery, ProductSort } from '@/types/api'

const PAGE_SIZE = 12

const route = useRoute()
const router = useRouter()

const categories = ref<CategoryNode[]>([])
const products = ref<Product[]>([])
const total = ref(0)
const loading = ref(true)
const error = ref('')
// 每次请求自增；只有最后一次发出的请求可以写回列表，避免快速切换筛选时旧响应覆盖新结果。
let requestSequence = 0

const keywordInput = ref('')
const categoryInput = ref(0)
const sortInput = ref('new')
const minPriceInput = ref('')
const maxPriceInput = ref('')
const page = ref(1)

// URL 里使用语义化的 sort 值，真正请求后端时再映射到后端接受的 sort/order 组合。
const sortOptions = [
  { value: 'new', label: '最新上架' },
  { value: 'sales', label: '热销优先' },
  { value: 'price_asc', label: '价格从低到高' },
  { value: 'price_desc', label: '价格从高到低' },
]

// 分类接口返回树形结构，侧边栏需要展开后的扁平列表；depth 仅用于视觉缩进。
const flatCategories = computed(() => {
  const result: { id: number; name: string; depth: number }[] = []
  const walk = (nodes: CategoryNode[], depth: number): void => {
    nodes
      .filter((node) => node.status === 1)
      .forEach((node) => {
        result.push({ id: node.id, name: node.name, depth })
        walk(node.children, depth + 1)
      })
  }
  walk(categories.value, 0)
  return result
})

const activeCategory = computed(() =>
  flatCategories.value.find((category) => category.id === categoryInput.value),
)

const emptyTitle = computed(() => {
  if (keywordInput.value.trim()) return '没有找到合适的商品'
  if (categoryInput.value) return '这个分类还没有商品'
  return '暂时还没有商品'
})

const emptyDescription = computed(() => {
  if (keywordInput.value.trim()) {
    return '换个关键词试试，或者把筛选条件放宽一点。'
  }
  return '去别的分类逛逛，也许会遇到刚好喜欢的。'
})

function queryString(value: unknown): string {
  if (typeof value === 'string') return value
  if (Array.isArray(value) && typeof value[0] === 'string') return value[0]
  return ''
}

function normalizeSort(value: string): string {
  return sortOptions.some((option) => option.value === value) ? value : 'new'
}

function parsePage(): number {
  const value = Number(queryString(route.query.page))
  return Number.isInteger(value) && value > 0 ? value : 1
}

function syncFromQuery(): void {
  keywordInput.value = queryString(route.query.keyword)
  categoryInput.value = Number(queryString(route.query.category_id)) || 0
  sortInput.value = normalizeSort(queryString(route.query.sort))
  minPriceInput.value = queryString(route.query.min_price)
  maxPriceInput.value = queryString(route.query.max_price)
  page.value = parsePage()
}

// 只把非空条件写进 URL，保持地址栏干净，避免出现 sort=new&page=1 这类默认值。
function buildQuery(targetPage: number): Record<string, string> {
  const query: Record<string, string> = {}
  const keyword = keywordInput.value.trim()
  if (keyword) query.keyword = keyword
  if (categoryInput.value > 0) query.category_id = String(categoryInput.value)
  if (sortInput.value !== 'new') query.sort = sortInput.value
  if (minPriceInput.value.trim()) query.min_price = minPriceInput.value.trim()
  if (maxPriceInput.value.trim()) query.max_price = maxPriceInput.value.trim()
  if (targetPage > 1) query.page = String(targetPage)
  return query
}

function pushFilters(targetPage = 1): void {
  void router.push({ name: 'products', query: buildQuery(targetPage) })
}

function applyFilters(): void {
  pushFilters(1)
}

function clearFilters(): void {
  keywordInput.value = ''
  categoryInput.value = 0
  sortInput.value = 'new'
  minPriceInput.value = ''
  maxPriceInput.value = ''
  void router.push({ name: 'products' })
}

function selectCategory(id: number): void {
  categoryInput.value = id
  applyFilters()
}

function changePage(nextPage: number): void {
  pushFilters(nextPage)
}

async function loadProducts(): Promise<void> {
  const currentSequence = ++requestSequence
  loading.value = true
  error.value = ''

  const keyword = queryString(route.query.keyword)
  const categoryId = Number(queryString(route.query.category_id)) || 0
  const sortKey = normalizeSort(queryString(route.query.sort))
  const minPrice = queryString(route.query.min_price)
  const maxPrice = queryString(route.query.max_price)
  const requestedPage = parsePage()

  let sort: ProductSort = 'created_at'
  let order: 'asc' | 'desc' = 'desc'
  if (sortKey === 'sales') {
    sort = 'sales'
  } else if (sortKey === 'price_asc') {
    sort = 'price'
    order = 'asc'
  } else if (sortKey === 'price_desc') {
    sort = 'price'
  }

  const params: ProductQuery = {
    page: requestedPage,
    size: PAGE_SIZE,
    sort,
    order,
  }
  if (keyword) params.keyword = keyword
  if (categoryId > 0) params.category_id = categoryId
  if (minPrice) params.min_price = minPrice
  if (maxPrice) params.max_price = maxPrice

  try {
    const result = await fetchProducts(params)
    if (currentSequence !== requestSequence) return
    products.value = result.list
    total.value = result.total
  } catch (err) {
    if (currentSequence !== requestSequence) return
    products.value = []
    total.value = 0
    error.value = getErrorMessage(err)
  } finally {
    if (currentSequence === requestSequence) loading.value = false
  }
}

async function loadCategories(): Promise<void> {
  try {
    categories.value = await fetchCategoryTree()
  } catch {
    categories.value = []
  }
}

watch(
  () => route.query,
  () => {
    syncFromQuery()
    void loadProducts()
  },
  { immediate: true },
)

onMounted(() => {
  void loadCategories()
})
</script>

<template>
  <div class="catalog-page page">
    <div class="container">
      <div class="page-head catalog-head">
        <div>
          <span class="eyebrow">The collection</span>
          <h1>{{ activeCategory?.name || '全部商品' }}</h1>
          <p>
            {{ keywordInput ? `关于「${keywordInput}」的挑选结果。` : '慢慢看，选一件会真正走进日常的好物。' }}
          </p>
        </div>
        <div class="catalog-count">
          <strong>{{ loading ? '…' : total }}</strong>
          <span>件好物</span>
        </div>
      </div>

      <div class="catalog-layout">
        <!-- 左侧筛选面板：改的是表单草稿，点「应用」/切分类才写回 URL -->
        <aside class="filter-panel surface">
          <div class="filter-panel__head">
            <div>
              <span class="eyebrow">Filter</span>
              <h2>筛选</h2>
            </div>
            <button type="button" class="btn btn--text" @click="clearFilters">清空</button>
          </div>

          <form class="filter-group" @submit.prevent="applyFilters">
            <label class="filter-label" for="catalog-keyword">搜索</label>
            <div class="filter-search">
              <AppIcon name="search" :size="16" />
              <input
                id="catalog-keyword"
                v-model="keywordInput"
                type="search"
                class="filter-search__input"
                placeholder="商品名称或关键词"
                autocomplete="off"
              />
            </div>
          </form>

          <div class="filter-group">
            <span class="filter-label">分类</span>
            <div class="filter-options">
              <button
                type="button"
                class="filter-option"
                :class="{ 'is-active': categoryInput === 0 }"
                @click="selectCategory(0)"
              >
                全部商品
              </button>
              <button
                v-for="category in flatCategories"
                :key="category.id"
                type="button"
                class="filter-option"
                :class="[
                  { 'is-active': categoryInput === category.id },
                  `filter-option--depth-${Math.min(category.depth, 2)}`,
                ]"
                @click="selectCategory(category.id)"
              >
                {{ category.name }}
              </button>
            </div>
          </div>

          <form class="filter-group" @submit.prevent="applyFilters">
            <span class="filter-label">价格区间</span>
            <div class="price-range">
              <input
                v-model="minPriceInput"
                class="input"
                type="number"
                min="0"
                step="0.01"
                placeholder="最低价"
                aria-label="最低价"
              />
              <span>—</span>
              <input
                v-model="maxPriceInput"
                class="input"
                type="number"
                min="0"
                step="0.01"
                placeholder="最高价"
                aria-label="最高价"
              />
            </div>
            <button type="submit" class="btn btn--soft btn--sm btn--block">应用价格</button>
          </form>
        </aside>

        <!-- 右侧结果区：排序、结果数、商品网格和分页 -->
        <section class="catalog-content">
          <div class="catalog-toolbar">
            <div class="catalog-toolbar__info">
              <template v-if="keywordInput || categoryInput || minPriceInput || maxPriceInput">
                <span class="catalog-toolbar__hint">
                  {{ keywordInput ? `搜索「${keywordInput}」` : activeCategory?.name || '筛选结果' }}
                </span>
              </template>
              <template v-else>
                <span class="catalog-toolbar__hint">全部在售商品</span>
              </template>
            </div>
            <div class="catalog-toolbar__sort">
              <label for="catalog-sort" class="filter-label">排序</label>
              <select id="catalog-sort" v-model="sortInput" class="select" @change="applyFilters">
                <option v-for="option in sortOptions" :key="option.value" :value="option.value">
                  {{ option.label }}
                </option>
              </select>
            </div>
          </div>

          <div v-if="error" class="notice notice--error catalog-notice">
            <span>{{ error }}</span>
            <button type="button" class="btn btn--text" @click="loadProducts">重新加载</button>
          </div>

          <div v-if="loading" class="product-grid">
            <div v-for="index in 6" :key="index" class="skeleton-card surface">
              <div class="skeleton skeleton-card__image"></div>
              <div class="skeleton skeleton-card__title"></div>
              <div class="skeleton skeleton-card__line"></div>
            </div>
          </div>

          <template v-else-if="products.length > 0">
            <div class="product-grid">
              <ProductCard v-for="product in products" :key="product.id" :product="product" />
            </div>
            <AppPagination :page="page" :total="total" :size="PAGE_SIZE" @change="changePage" />
          </template>

          <EmptyState
            v-else
            :title="emptyTitle"
            :description="emptyDescription"
            icon="search"
          >
            <button type="button" class="btn btn--primary" @click="clearFilters">
              看看全部商品
            </button>
          </EmptyState>
        </section>
      </div>
    </div>
  </div>
</template>

<style scoped>
.catalog-head {
  align-items: flex-end;
}

.catalog-count {
  display: flex;
  align-items: baseline;
  gap: 0.4rem;
  flex-shrink: 0;
  color: var(--ink-3);
  font-size: 0.78rem;
}

.catalog-count strong {
  color: var(--accent);
  font-family: var(--font-display);
  font-size: 2.6rem;
  font-weight: 600;
  line-height: 1;
}

.catalog-layout {
  display: grid;
  grid-template-columns: 15.5rem minmax(0, 1fr);
  align-items: start;
  gap: 2rem;
}

.filter-panel {
  position: sticky;
  top: 7.2rem;
  padding: 1.25rem;
}

.filter-panel__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 1rem;
  padding-bottom: 1rem;
  border-bottom: 1px solid var(--line);
}

.filter-panel__head h2 {
  margin-top: 0.3rem;
  font-family: var(--font-display);
  font-size: 1.5rem;
  font-weight: 600;
}

.filter-group {
  display: flex;
  flex-direction: column;
  gap: 0.65rem;
  padding-top: 1.1rem;
}

.filter-label {
  color: var(--ink-2);
  font-size: 0.73rem;
  font-weight: 700;
  letter-spacing: 0.04em;
}

.filter-search {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  padding: 0 0.75rem;
  border: 1px solid var(--line-strong);
  border-radius: 0.9rem;
  background: rgba(255, 253, 248, 0.8);
  color: var(--ink-3);
}

.filter-search:focus-within {
  border-color: rgba(217, 72, 15, 0.5);
  box-shadow: 0 0 0 4px rgba(217, 72, 15, 0.08);
}

.filter-search__input {
  width: 100%;
  min-width: 0;
  padding: 0.7rem 0;
  border: 0;
  outline: 0;
  background: transparent;
  color: var(--ink);
  font-size: 0.8rem;
}

.filter-search__input::placeholder {
  color: var(--ink-3);
}

.filter-search__input::-webkit-search-cancel-button {
  display: none;
}

.filter-options {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 0.15rem;
}

.filter-option {
  width: 100%;
  padding: 0.5rem 0.65rem;
  border: 0;
  border-radius: 0.7rem;
  color: var(--ink-2);
  background: transparent;
  text-align: left;
  font-size: 0.8rem;
  transition:
    background 0.2s ease,
    color 0.2s ease;
}

.filter-option:hover {
  color: var(--ink);
  background: rgba(32, 28, 24, 0.04);
}

.filter-option.is-active {
  color: var(--accent-deep);
  background: var(--accent-soft);
  font-weight: 700;
}

.filter-option--depth-1 {
  padding-left: 1.3rem;
}

.filter-option--depth-2 {
  padding-left: 1.85rem;
}

.price-range {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
  align-items: center;
  gap: 0.35rem;
  color: var(--ink-3);
  font-size: 0.76rem;
}

.price-range .input {
  padding: 0.68rem 0.55rem;
  border-radius: 0.75rem;
  font-size: 0.76rem;
}

.catalog-content {
  min-width: 0;
}

.catalog-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  margin-bottom: 1.2rem;
}

.catalog-toolbar__hint {
  color: var(--ink-3);
  font-size: 0.76rem;
}

.catalog-toolbar__sort {
  display: flex;
  align-items: center;
  gap: 0.6rem;
  flex-shrink: 0;
}

.catalog-toolbar__sort .select {
  min-width: 9.5rem;
  padding-top: 0.55rem;
  padding-bottom: 0.55rem;
  font-size: 0.76rem;
}

.catalog-notice {
  margin-bottom: 1rem;
}

.product-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 1rem;
}

.skeleton-card {
  padding: 0.6rem 0.6rem 1.2rem;
  box-shadow: none;
}

.skeleton-card__image {
  aspect-ratio: 4 / 3;
  border-radius: 1.35rem;
}

.skeleton-card__title {
  height: 1.1rem;
  width: 72%;
  margin: 1rem 0.5rem 0;
  border-radius: 0.4rem;
}

.skeleton-card__line {
  height: 0.7rem;
  width: 50%;
  margin: 0.65rem 0.5rem 0;
  border-radius: 0.4rem;
}

@media (max-width: 1080px) {
  .product-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 900px) {
  .catalog-head {
    flex-direction: row;
    align-items: flex-end;
  }

  .catalog-layout {
    grid-template-columns: 1fr;
  }

  .filter-panel {
    position: static;
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0 1.2rem;
    padding: 1.1rem 1.2rem;
  }

  .filter-panel__head {
    grid-column: 1 / -1;
  }

  .filter-options {
    flex-direction: row;
    flex-wrap: wrap;
  }

  .filter-option {
    width: auto;
    padding: 0.45rem 0.75rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    font-size: 0.76rem;
  }

  .filter-option--depth-1,
  .filter-option--depth-2 {
    padding-left: 0.75rem;
  }
}

@media (max-width: 640px) {
  .catalog-head {
    flex-direction: column;
    align-items: flex-start;
  }

  .catalog-count {
    display: none;
  }

  .filter-panel {
    grid-template-columns: 1fr;
    gap: 0;
  }

  .catalog-toolbar {
    align-items: flex-start;
    flex-direction: column;
    gap: 0.75rem;
  }

  .catalog-toolbar__sort {
    width: 100%;
    justify-content: space-between;
  }

  .catalog-toolbar__sort .select {
    flex: 1;
  }

  .product-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.75rem;
  }
}

@media (max-width: 480px) {
  .product-grid {
    grid-template-columns: 1fr;
  }
}
</style>
