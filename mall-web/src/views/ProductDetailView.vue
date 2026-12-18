<script setup lang="ts">
/**
 * 商品详情页：加载商品、SKU 与同分类推荐，处理规格选择、库存/上下架和购买入口。
 * 立即购买会先按当前 SKU 加购、只勾选对应购物车条目，再进入结算。
 */
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { favoriteApi } from '@/api/favorites'
import { getErrorMessage } from '@/api/http'
import { fetchProduct, fetchProducts } from '@/api/products'
import AppIcon from '@/components/AppIcon.vue'
import EmptyState from '@/components/EmptyState.vue'
import LoadingBlock from '@/components/LoadingBlock.vue'
import ProductArtwork from '@/components/ProductArtwork.vue'
import ProductCard from '@/components/ProductCard.vue'
import QuantityStepper from '@/components/QuantityStepper.vue'
import { useAuthStore } from '@/stores/auth'
import { useCartStore } from '@/stores/cart'
import { useToastStore } from '@/stores/toast'
import type { Product, ProductSKU } from '@/types/api'
import { formatPrice, formatSales } from '@/utils/format'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const cart = useCartStore()
const toast = useToastStore()

const product = ref<Product | null>(null)
const related = ref<Product[]>([])
const loading = ref(true)
const error = ref('')
const notFound = ref(false)
const quantity = ref(1)
const busyAction = ref<'cart' | 'buy' | ''>('')
const selectedSkuId = ref<number | null>(null)
const favorited = ref(false)
const favoriteLoading = ref(false)
const favoriteBusy = ref(false)
let favoriteSequence = 0

const activeSkus = computed<ProductSKU[]>(() =>
  (product.value?.skus ?? []).filter((sku) => sku.status === 1),
)
const selectedSku = computed<ProductSKU | null>(
  () => (product.value?.skus ?? []).find((sku) => sku.id === selectedSkuId.value) ?? null,
)
const displayPrice = computed(() => selectedSku.value?.price ?? product.value?.price ?? '0.00')
const displaySales = computed(() => selectedSku.value?.sales ?? product.value?.sales ?? 0)
const displayStock = computed(() => selectedSku.value?.stock ?? product.value?.stock ?? 0)

// 数量上限同时受当前 SKU 库存和 99 件限制；下架/缺货/未选规格时购买区禁用。
const maxQuantity = computed(() => Math.max(1, Math.min(99, displayStock.value)))
const canBuy = computed(() =>
  Boolean(
    product.value &&
      product.value.status === 1 &&
      selectedSku.value &&
      selectedSku.value.status === 1 &&
      selectedSku.value.stock > 0,
  ),
)

const stockText = computed(() => {
  if (!product.value) return ''
  if (product.value.status !== 1) return '已下架'
  if (activeSkus.value.length === 0) return '暂无可售规格'
  if (!selectedSku.value) return '请选择规格'
  if (selectedSku.value.stock <= 0) return '该规格暂时缺货，请切换规格'
  if (selectedSku.value.stock <= 10) return `仅剩 ${selectedSku.value.stock} 件`
  return `库存 ${selectedSku.value.stock} 件`
})

const favoriteButtonText = computed(() => {
  if (favoriteBusy.value) return favorited.value ? '取消中…' : '收藏中…'
  if (favoriteLoading.value) return '同步中…'
  return favorited.value ? '已收藏' : '收藏'
})

watch(selectedSku, (sku) => {
  const max = Math.max(1, Math.min(99, sku?.stock ?? 1))
  if (quantity.value > max) quantity.value = max
})

function selectSku(skuId: number): void {
  selectedSkuId.value = skuId
}

// 收藏状态是用户维度的数据，不进入公共商品详情缓存；登录后再单独查询。
async function loadFavoriteStatus(productId: number): Promise<void> {
  const currentSequence = ++favoriteSequence
  if (!auth.isAuthenticated) {
    favorited.value = false
    favoriteLoading.value = false
    return
  }

  favoriteLoading.value = true
  try {
    const result = await favoriteApi.status(productId)
    if (currentSequence !== favoriteSequence || product.value?.id !== productId) return
    favorited.value = result.favorited
  } catch {
    if (currentSequence !== favoriteSequence || product.value?.id !== productId) return
    favorited.value = false
  } finally {
    if (currentSequence === favoriteSequence) favoriteLoading.value = false
  }
}

async function toggleFavorite(): Promise<void> {
  if (!product.value || favoriteBusy.value || favoriteLoading.value) return
  if (!auth.isAuthenticated) {
    toast.info('登录后就可以收藏喜欢的商品了')
    await router.push({ name: 'login', query: { redirect: route.fullPath } })
    return
  }

  const productId = product.value.id
  favoriteBusy.value = true
  try {
    const result = favorited.value
      ? await favoriteApi.remove(productId)
      : await favoriteApi.add(productId)
    if (product.value?.id !== productId) return
    favorited.value = result.favorited
    toast.success(result.favorited ? '已收藏，方便下次回来看看' : '已取消收藏')
  } catch (err) {
    if (product.value?.id === productId) {
      toast.error(getErrorMessage(err))
    }
  } finally {
    favoriteBusy.value = false
  }
}

// 从登录页回到当前商品或退出登录时，同步收藏按钮状态。
watch(
  () => auth.isAuthenticated,
  (authenticated) => {
    if (!authenticated) {
      favoriteSequence += 1
      favorited.value = false
      favoriteLoading.value = false
      return
    }
    if (product.value) {
      void loadFavoriteStatus(product.value.id)
    }
  },
)

// 推荐商品只是增强信息，失败时静默为空，不影响主商品展示和购买。
async function loadRelated(currentProduct: Product): Promise<void> {
  try {
    const result = await fetchProducts({
      page: 1,
      size: 5,
      category_id: currentProduct.category_id,
      sort: 'sales',
      order: 'desc',
    })
    related.value = result.list.filter((item) => item.id !== currentProduct.id).slice(0, 4)
  } catch {
    related.value = []
  }
}

async function load(): Promise<void> {
  const id = Number(route.params.id)
  loading.value = true
  error.value = ''
  notFound.value = false
  product.value = null
  selectedSkuId.value = null
  favoriteSequence += 1
  favorited.value = false
  favoriteLoading.value = false
  favoriteBusy.value = false
  related.value = []

  if (!Number.isInteger(id) || id <= 0) {
    notFound.value = true
    loading.value = false
    return
  }

  try {
    const detail = await fetchProduct(id)
    product.value = detail
    quantity.value = 1
    const skus = detail.skus ?? []
    const preferred =
      skus.find((sku) => sku.id === detail.default_sku_id) ??
      skus.find((sku) => sku.status === 1 && sku.is_default) ??
      skus.find((sku) => sku.status === 1)
    selectedSkuId.value = preferred?.id ?? null
    void loadFavoriteStatus(detail.id)
    void loadRelated(detail)
  } catch (err) {
    // 当前商品接口以业务错误表示「不存在」，与网络/服务器错误区分展示。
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

async function handleAdd(buyNow: boolean): Promise<void> {
  if (!product.value) return
  const sku = selectedSku.value
  if (!sku || !canBuy.value) {
    toast.error(stockText.value || '这件好物暂时无法购买')
    return
  }
  if (!auth.isAuthenticated) {
    // 登录后回到当前商品详情页，用户需要再点一次购买/加购。
    toast.info('登录后就可以把它加入购物车了')
    await router.push({ name: 'login', query: { redirect: route.fullPath } })
    return
  }

  busyAction.value = buyNow ? 'buy' : 'cart'
  try {
    const item = await cart.add(sku.id, quantity.value)
    if (buyNow) {
      cart.selectOnly([item.id])
      await router.push({ name: 'checkout', query: { items: String(item.id) } })
    } else {
      toast.success('已加入购物车')
    }
  } catch (err) {
    toast.error(getErrorMessage(err))
  } finally {
    busyAction.value = ''
  }
}

// id 变化（比如从推荐商品跳转）时重新拉取；immediate 保证直接打开详情链接也会加载。
watch(
  () => route.params.id,
  () => {
    void load()
  },
  { immediate: true },
)
</script>

<template>
  <div class="detail-page page">
    <div class="container">
      <nav class="breadcrumb" aria-label="面包屑">
        <RouterLink to="/">首页</RouterLink>
        <span>/</span>
        <RouterLink :to="{ name: 'products' }">全部商品</RouterLink>
        <template v-if="product?.category_name">
          <span>/</span>
          <RouterLink
            :to="{ name: 'products', query: { category_id: product.category_id } }"
          >
            {{ product.category_name }}
          </RouterLink>
        </template>
        <template v-if="product">
          <span>/</span>
          <span class="breadcrumb__current">{{ product.name }}</span>
        </template>
      </nav>

      <div v-if="loading" class="detail-loading surface">
        <LoadingBlock text="正在打开这件好物…" />
      </div>

      <EmptyState
        v-else-if="notFound"
        title="这件好物不见了"
        description="它可能已经下架，或者暂时离开了货架。去别处逛逛吧。"
        icon="search"
      >
        <RouterLink :to="{ name: 'products' }" class="btn btn--primary">查看全部商品</RouterLink>
      </EmptyState>

      <EmptyState
        v-else-if="error"
        title="商品信息加载失败"
        :description="error"
        icon="package"
      >
        <button type="button" class="btn btn--primary" @click="load">重新加载</button>
      </EmptyState>

      <template v-else-if="product">
        <!-- 商品主体：左图右信息，窄屏自动堆叠 -->
        <div class="detail-layout">
          <div class="detail-media">
            <ProductArtwork
              :name="product.name"
              :category-name="product.category_name"
              :category-id="product.category_id"
              :product-id="product.id"
              :cover-url="product.cover_url"
              ratio="square"
            />
            <div class="detail-media__note">
              <AppIcon name="sparkle" :size="14" />
              商品封面为当前展示图，实际颜色与细节以实物为准。
            </div>
          </div>

          <div class="detail-info">
            <div class="detail-tags">
              <span class="detail-tag detail-tag--category">{{ product.category_name || '精选' }}</span>
              <span v-if="product.status === 1" class="detail-tag">在售</span>
              <span v-else class="detail-tag detail-tag--off">已下架</span>
              <button
                type="button"
                class="detail-favorite"
                :class="{ 'is-active': favorited }"
                :disabled="favoriteBusy || favoriteLoading"
                :aria-pressed="favorited"
                @click="toggleFavorite"
              >
                <AppIcon name="heart" :size="17" />
                <span>{{ favoriteButtonText }}</span>
              </button>
            </div>

            <h1>{{ product.name }}</h1>
            <p class="detail-desc">{{ product.description || '一件认真挑选的日常好物。' }}</p>

            <div v-if="activeSkus.length > 0" class="sku-selector">
              <span class="sku-selector__label">规格</span>
              <div class="sku-options" role="group" aria-label="选择规格">
                <button
                  v-for="sku in activeSkus"
                  :key="sku.id"
                  type="button"
                  class="sku-option"
                  :class="{ 'is-active': sku.id === selectedSkuId, 'is-empty': sku.stock <= 0 }"
                  :disabled="sku.stock <= 0"
                  :aria-pressed="sku.id === selectedSkuId"
                  @click="selectSku(sku.id)"
                >
                  {{ sku.spec || sku.sku_code }}
                  <small v-if="sku.stock <= 0">缺货</small>
                </button>
              </div>
            </div>

            <div class="detail-price-row">
              <div class="detail-price">{{ formatPrice(displayPrice) }}</div>
              <div class="detail-sales">已售 {{ formatSales(displaySales) }} 件</div>
            </div>

            <div class="detail-availability">
              <span class="detail-availability__dot" :class="{ 'is-low': canBuy && displayStock <= 10 }"></span>
              {{ stockText }}
              <span v-if="canBuy" class="detail-availability__divider">·</span>
              <span v-if="canBuy">现在下单，库存实时锁定</span>
            </div>

            <!-- 购买区：数量、加购、立即购买都受 canBuy 控制 -->
            <div class="purchase-card">
              <div class="purchase-card__row">
                <span class="purchase-card__label">数量</span>
                <QuantityStepper
                  v-model="quantity"
                  :max="maxQuantity"
                  :disabled="!canBuy || busyAction !== ''"
                />
                <span v-if="canBuy" class="purchase-card__limit">最多 {{ maxQuantity }} 件</span>
              </div>

              <div class="purchase-card__actions">
                <button
                  type="button"
                  class="btn btn--primary btn--lg"
                  :disabled="!canBuy || busyAction !== ''"
                  @click="handleAdd(false)"
                >
                  <AppIcon name="bag" :size="18" />
                  {{ busyAction === 'cart' ? '加入中…' : '加入购物车' }}
                </button>
                <button
                  type="button"
                  class="btn btn--dark btn--lg"
                  :disabled="!canBuy || busyAction !== ''"
                  @click="handleAdd(true)"
                >
                  {{ busyAction === 'buy' ? '正在准备…' : '立即购买' }}
                </button>
              </div>

              <p class="purchase-card__hint">
                {{ canBuy ? '加入购物车后可以继续逛逛，结算时统一填写收货信息。' : '当前商品不可购买，换一件看看或稍后再来。' }}
              </p>
            </div>

            <ul class="detail-perks">
              <li><AppIcon name="shield" :size="16" /><span>价格与库存由后台实时同步</span></li>
              <li><AppIcon name="lock" :size="16" /><span>下单与支付过程安全可追踪</span></li>
              <li><AppIcon name="package" :size="16" /><span>订单创建后可在「我的订单」查看</span></li>
            </ul>
          </div>
        </div>

        <!-- 商品故事与参数：文字来自详情描述/基础字段 -->
        <section class="detail-story">
          <div class="detail-story__copy">
            <span class="eyebrow">About this piece</span>
            <h2>关于这件好物</h2>
            <p>{{ product.description || '没有过多修饰，只有恰到好处的日常。' }}</p>
          </div>
          <div class="detail-story__facts">
            <div><span>商品编号</span><strong>#{{ String(product.id).padStart(4, '0') }}</strong></div>
            <div><span>所属分类</span><strong>{{ product.category_name || '精选' }}</strong></div>
            <div><span>当前库存</span><strong>{{ displayStock }} 件</strong></div>
            <div><span>累计售出</span><strong>{{ formatSales(displaySales) }} 件</strong></div>
          </div>
        </section>

        <!-- 同分类推荐：推荐接口失败时整块不显示 -->
        <section v-if="related.length > 0" class="related">
          <div class="section__head">
            <div>
              <span class="eyebrow">You may also like</span>
              <h2 class="section__title">同一分类里，再看看</h2>
            </div>
            <RouterLink
              :to="{ name: 'products', query: { category_id: product.category_id } }"
              class="btn btn--ghost btn--sm"
            >
              查看分类
              <AppIcon name="arrow-right" :size="15" />
            </RouterLink>
          </div>
          <div class="related-grid">
            <ProductCard v-for="item in related" :key="item.id" :product="item" />
          </div>
        </section>
      </template>
    </div>
  </div>
</template>

<style scoped>
.breadcrumb {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.5rem;
  margin-bottom: 1.7rem;
  color: var(--ink-3);
  font-size: 0.75rem;
}

.breadcrumb a {
  transition: color 0.2s ease;
}

.breadcrumb a:hover {
  color: var(--accent);
}

.breadcrumb__current {
  max-width: 18rem;
  overflow: hidden;
  color: var(--ink-2);
  text-overflow: ellipsis;
  white-space: nowrap;
}

.detail-loading {
  min-height: 28rem;
}

.detail-layout {
  display: grid;
  grid-template-columns: minmax(0, 1.03fr) minmax(0, 0.97fr);
  align-items: start;
  gap: 3rem;
}

.detail-media {
  position: sticky;
  top: 7.4rem;
}

.detail-media :deep(.artwork) {
  border-radius: 2rem;
  box-shadow: var(--shadow-lg);
}

.detail-media__note {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  margin-top: 0.85rem;
  color: var(--ink-3);
  font-size: 0.7rem;
}

.detail-media__note :deep(svg) {
  color: var(--amber);
}

.detail-tags {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.45rem;
}

.detail-favorite {
  display: inline-flex;
  align-items: center;
  gap: 0.38rem;
  min-height: 2.1rem;
  margin-left: auto;
  padding: 0.35rem 0.78rem;
  border: 1px solid var(--line);
  border-radius: 999px;
  color: var(--ink-2);
  background: rgba(255, 253, 248, 0.65);
  font-family: inherit;
  font-size: 0.72rem;
  font-weight: 600;
  cursor: pointer;
  transition:
    border-color 0.2s ease,
    background 0.2s ease,
    color 0.2s ease;
}

.detail-favorite:hover:not(:disabled) {
  border-color: rgba(217, 72, 15, 0.35);
  color: var(--accent-deep);
}

.detail-favorite.is-active {
  border-color: var(--accent);
  color: var(--accent-deep);
  background: var(--accent-soft);
}

.detail-favorite.is-active :deep(svg) {
  fill: currentColor;
}

.detail-favorite:disabled {
  opacity: 0.68;
  cursor: wait;
}

.detail-tag {
  padding: 0.33rem 0.68rem;
  border: 1px solid var(--line);
  border-radius: 999px;
  color: var(--ink-2);
  background: rgba(255, 253, 248, 0.6);
  font-size: 0.7rem;
  font-weight: 600;
}

.detail-tag--category {
  color: var(--accent-deep);
  border-color: transparent;
  background: var(--accent-soft);
}

.detail-tag--off {
  color: var(--danger);
}

.detail-info h1 {
  margin-top: 1rem;
  font-family: var(--font-display);
  font-size: clamp(2rem, 4vw, 3.3rem);
  font-weight: 600;
  line-height: 1.15;
  letter-spacing: -0.02em;
}

.detail-desc {
  margin-top: 0.9rem;
  color: var(--ink-2);
  font-size: 0.92rem;
  line-height: 1.9;
}

.sku-selector {
  margin-top: 1.15rem;
}

.sku-selector__label {
  display: block;
  color: var(--ink-2);
  font-size: 0.76rem;
  font-weight: 700;
}

.sku-options {
  display: flex;
  flex-wrap: wrap;
  gap: 0.55rem;
  margin-top: 0.5rem;
}

.sku-option {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  min-height: 2.25rem;
  padding: 0.45rem 0.85rem;
  border: 1px solid var(--line);
  border-radius: 999px;
  color: var(--ink-2);
  background: rgba(255, 253, 248, 0.65);
  font-family: inherit;
  font-size: 0.76rem;
  line-height: 1.3;
  cursor: pointer;
  transition:
    border-color 0.2s ease,
    background 0.2s ease,
    color 0.2s ease;
}

.sku-option:hover:not(:disabled) {
  border-color: rgba(217, 72, 15, 0.35);
  color: var(--accent-deep);
}

.sku-option.is-active {
  border-color: var(--accent);
  color: var(--accent-deep);
  background: var(--accent-soft);
  font-weight: 700;
}

.sku-option:disabled {
  opacity: 0.48;
  cursor: not-allowed;
  text-decoration: line-through;
}

.sku-option small {
  color: var(--ink-3);
  font-size: 0.65rem;
  font-weight: 500;
}

.detail-price-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 1rem;
  margin-top: 1.7rem;
  padding-bottom: 1.25rem;
  border-bottom: 1px solid var(--line);
}

.detail-price {
  color: var(--accent);
  font-family: var(--font-display);
  font-size: clamp(2rem, 3.7vw, 3rem);
  font-weight: 600;
  line-height: 1;
  font-variant-numeric: tabular-nums;
}

.detail-sales {
  color: var(--ink-3);
  font-size: 0.76rem;
}

.detail-availability {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.45rem;
  margin-top: 0.9rem;
  color: var(--ink-2);
  font-size: 0.76rem;
}

.detail-availability__dot {
  width: 0.48rem;
  height: 0.48rem;
  border-radius: 50%;
  background: var(--green);
}

.detail-availability__dot.is-low {
  background: var(--accent);
}

.detail-availability__divider {
  color: var(--ink-3);
}

.purchase-card {
  margin-top: 1.4rem;
  padding: 1.15rem;
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  background: rgba(255, 253, 248, 0.7);
  box-shadow: var(--shadow);
}

.purchase-card__row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.8rem;
}

.purchase-card__label {
  color: var(--ink-2);
  font-size: 0.76rem;
  font-weight: 700;
}

.purchase-card__limit {
  color: var(--ink-3);
  font-size: 0.68rem;
}

.purchase-card__actions {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 0.7rem;
  margin-top: 1rem;
}

.purchase-card__actions .btn {
  padding: 0 0.7rem;
}

.purchase-card__hint {
  margin-top: 0.85rem;
  color: var(--ink-3);
  font-size: 0.7rem;
  line-height: 1.65;
}

.detail-perks {
  display: grid;
  gap: 0.6rem;
  margin: 1.35rem 0 0;
  padding: 0;
  list-style: none;
}

.detail-perks li {
  display: flex;
  align-items: center;
  gap: 0.55rem;
  color: var(--ink-2);
  font-size: 0.74rem;
}

.detail-perks :deep(svg) {
  color: var(--ink-3);
}

.detail-story {
  display: grid;
  grid-template-columns: 1fr 0.9fr;
  gap: 2.5rem;
  margin-top: 4rem;
  padding: 2.2rem;
  border-radius: 2rem;
  background: rgba(255, 253, 248, 0.62);
  border: 1px solid var(--line);
}

.detail-story h2 {
  margin-top: 0.5rem;
  font-family: var(--font-display);
  font-size: clamp(1.7rem, 3vw, 2.3rem);
  font-weight: 600;
}

.detail-story__copy p {
  max-width: 36rem;
  margin-top: 0.8rem;
  color: var(--ink-2);
  font-size: 0.86rem;
  line-height: 1.9;
}

.detail-story__facts {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 1rem;
  align-content: center;
}

.detail-story__facts div {
  padding: 0.85rem 0.95rem;
  border: 1px solid var(--line);
  border-radius: 1rem;
  background: rgba(255, 253, 248, 0.62);
}

.detail-story__facts span {
  display: block;
  color: var(--ink-3);
  font-size: 0.68rem;
}

.detail-story__facts strong {
  display: block;
  margin-top: 0.25rem;
  color: var(--ink);
  font-size: 0.8rem;
  font-weight: 700;
}

.related {
  margin-top: 4rem;
}

.related-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 1rem;
}

@media (max-width: 1024px) {
  .detail-layout {
    grid-template-columns: 1fr;
    gap: 2rem;
  }

  .detail-media {
    position: static;
    max-width: 44rem;
  }
}

@media (max-width: 900px) {
  .detail-story {
    grid-template-columns: 1fr;
    gap: 1.5rem;
    padding: 1.6rem;
  }

  .related-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 640px) {
  .detail-media :deep(.artwork) {
    border-radius: 1.5rem;
  }

  .detail-price-row {
    align-items: flex-start;
    flex-direction: column;
    gap: 0.45rem;
  }

  .purchase-card__actions {
    grid-template-columns: 1fr;
  }

  .detail-story {
    margin-top: 2.5rem;
    padding: 1.4rem;
    border-radius: 1.6rem;
  }

  .detail-story__facts {
    grid-template-columns: 1fr;
  }

  .related {
    margin-top: 2.8rem;
  }

  .related-grid {
    gap: 0.75rem;
  }
}
</style>
