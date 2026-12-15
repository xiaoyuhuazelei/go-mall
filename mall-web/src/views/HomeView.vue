<script setup lang="ts">
/**
 * 首页：主视觉、分类入口、本周精选、新到好物与编辑推荐。
 * 分类树和两组商品列表并发加载，任意失败都可以在页面内重试。
 */
import { computed, onMounted, ref } from 'vue'
import { fetchCategoryTree } from '@/api/categories'
import { getErrorMessage } from '@/api/http'
import { fetchProducts } from '@/api/products'
import AppIcon from '@/components/AppIcon.vue'
import LoadingBlock from '@/components/LoadingBlock.vue'
import ProductArtwork from '@/components/ProductArtwork.vue'
import ProductCard from '@/components/ProductCard.vue'
import { useAuthStore } from '@/stores/auth'
import type { CategoryNode, Product } from '@/types/api'

const auth = useAuthStore()
const loading = ref(true)
const error = ref('')
const categories = ref<CategoryNode[]>([])
const featured = ref<Product[]>([])
const newArrivals = ref<Product[]>([])
const totalProducts = ref(0)

const rootCategories = computed(() =>
  categories.value.filter((category) => category.status === 1).slice(0, 6),
)

const heroProducts = computed(() => featured.value.slice(0, 3))

// 三个接口并发，减少首屏等待；任意一个失败都进入统一的错误重试态。
async function load(): Promise<void> {
  loading.value = true
  error.value = ''
  try {
    const [tree, hot, fresh] = await Promise.all([
      fetchCategoryTree(),
      fetchProducts({ page: 1, size: 8, sort: 'sales', order: 'desc' }),
      fetchProducts({ page: 1, size: 4, sort: 'created_at', order: 'desc' }),
    ])
    categories.value = tree
    featured.value = hot.list
    totalProducts.value = hot.total
    newArrivals.value = fresh.list
  } catch (err) {
    error.value = getErrorMessage(err)
  } finally {
    loading.value = false
  }
}

function categoryHint(category: CategoryNode): string {
  const children = category.children.filter((child) => child.status === 1)
  if (children.length > 0) return children.map((child) => child.name).slice(0, 2).join(' · ')
  return '探索这一分类'
}

onMounted(() => {
  void load()
})
</script>

<template>
  <div class="home">
    <!-- 首屏主视觉：用销量最高的前三件商品拼贴，全部是无障碍可点击的商品链接 -->
    <section class="hero">
      <div class="container hero__inner">
        <div class="hero__copy">
          <span class="eyebrow"><AppIcon name="sparkle" :size="13" /> MALL 选物 · 本周精选</span>
          <h1>把日常，<br /><em>过成喜欢的样子。</em></h1>
          <p class="hero__lead">
            从一部趁手的手机，到一本想读很久的书。我们挑了一些认真做的东西，也留了一些慢慢逛的时间。
          </p>
          <div class="hero__actions">
            <RouterLink :to="{ name: 'products' }" class="btn btn--primary btn--lg">
              开始逛逛
              <AppIcon name="arrow-right" :size="17" />
            </RouterLink>
            <RouterLink
              v-if="!auth.isAuthenticated"
              :to="{ name: 'register' }"
              class="btn btn--ghost btn--lg"
            >
              加入选物
            </RouterLink>
            <RouterLink v-else :to="{ name: 'account' }" class="btn btn--ghost btn--lg">
              我的选物
            </RouterLink>
          </div>
          <div class="hero__meta">
            <span><strong>{{ loading ? '…' : rootCategories.length }}</strong> 个分类</span>
            <span><strong>{{ loading ? '…' : totalProducts }}</strong> 件好物</span>
            <span><strong>实时</strong> 库存同步</span>
          </div>
        </div>

        <div class="hero__art">
          <template v-if="heroProducts.length > 0">
            <RouterLink
              v-for="(product, index) in heroProducts"
              :key="product.id"
              :to="{ name: 'product-detail', params: { id: product.id } }"
              class="hero-card"
              :class="`hero-card--${index}`"
            >
              <ProductArtwork
                :name="product.name"
                :category-name="product.category_name"
                :category-id="product.category_id"
                :product-id="product.id"
                :cover-url="product.cover_url"
                :ratio="index === 0 ? 'square' : 'landscape'"
              />
              <div class="hero-card__caption">
                <span>{{ product.category_name || '精选' }}</span>
                <strong>{{ product.name }}</strong>
              </div>
            </RouterLink>
            <span class="hero-stamp" aria-hidden="true">WEEKLY<br />PICKS</span>
          </template>
          <div v-else class="hero-empty" aria-hidden="true">
            <span>M</span>
            <p>认真选物，也认真生活。</p>
          </div>
        </div>
      </div>
    </section>

    <!-- 主内容：先处理错误/加载态，再按分类、热销、新品分区展示 -->
    <section class="container home-section">
      <div v-if="error" class="notice notice--error error-bar">
        <span>{{ error }}</span>
        <button type="button" class="btn btn--text" @click="load">重新加载</button>
      </div>

      <div v-if="loading">
        <LoadingBlock text="正在准备今天的好物…" />
      </div>

      <template v-else>
        <!-- 分类入口：只展示一级分类，子分类名称作为副标题提示 -->
        <section class="home-block">
          <div class="section__head">
            <div>
              <span class="eyebrow">Browse by mood</span>
              <h2 class="section__title">按心情挑一挑</h2>
              <p class="section__desc">不必列清单，先从一个让你停下来的分类开始。</p>
            </div>
          </div>

          <div v-if="rootCategories.length > 0" class="category-grid">
            <RouterLink
              v-for="(category, index) in rootCategories"
              :key="category.id"
              :to="{ name: 'products', query: { category_id: category.id } }"
              class="category-card"
              :class="`category-card--${index % 5}`"
            >
              <span class="category-card__number">0{{ index + 1 }}</span>
              <div class="category-card__copy">
                <h3>{{ category.name }}</h3>
                <p>{{ categoryHint(category) }}</p>
              </div>
              <span class="category-card__arrow">
                <AppIcon name="arrow-right" :size="17" />
              </span>
              <span class="category-card__orb"></span>
            </RouterLink>
          </div>

          <div v-else class="notice">分类正在整理中，稍后再来看看。</div>
        </section>

        <!-- 本周精选：按销量倒序取前 8 件 -->
        <section class="home-block">
          <div class="section__head">
            <div>
              <span class="eyebrow">Weekly picks</span>
              <h2 class="section__title">本周精选</h2>
              <p class="section__desc">被认真挑选，也被认真使用。每一件都值得多看一眼。</p>
            </div>
            <RouterLink
              :to="{ name: 'products', query: { sort: 'sales' } }"
              class="btn btn--ghost btn--sm"
            >
              查看全部
              <AppIcon name="arrow-right" :size="15" />
            </RouterLink>
          </div>

          <div v-if="featured.length > 0" class="product-grid">
            <ProductCard v-for="product in featured" :key="product.id" :product="product" />
          </div>
          <div v-else class="notice">还没有上架的商品，等一等，好物正在路上。</div>
        </section>

        <!-- 新到好物：按创建时间倒序取前 4 件 -->
        <section class="home-block new-block">
          <div class="section__head">
            <div>
              <span class="eyebrow">Just arrived</span>
              <h2 class="section__title">新到好物</h2>
              <p class="section__desc">新来的，先给你看看。偶尔逛逛，也会遇见意外喜欢。</p>
            </div>
            <RouterLink :to="{ name: 'products' }" class="btn btn--ghost btn--sm">
              逛逛全部
              <AppIcon name="arrow-right" :size="15" />
            </RouterLink>
          </div>

          <div v-if="newArrivals.length > 0" class="product-grid product-grid--four">
            <ProductCard v-for="product in newArrivals" :key="product.id" :product="product" />
          </div>
        </section>

        <!-- 编辑推荐语：纯展示，不依赖接口 -->
        <section class="editorial">
          <div class="editorial__copy">
            <span class="eyebrow">A small note</span>
            <h2>慢一点，<br />也没关系。</h2>
            <p>
              买东西不一定要赶时间。看看价格，看看库存，想想它会不会真的走进你的日常。
              我们希望每一次下单，都是因为喜欢。
            </p>
          </div>
          <div class="editorial__points">
            <div>
              <span class="editorial__icon"><AppIcon name="shield" :size="19" /></span>
              <div>
                <strong>真实库存</strong>
                <p>页面库存与后端实时同步，下单前心里有数。</p>
              </div>
            </div>
            <div>
              <span class="editorial__icon"><AppIcon name="package" :size="19" /></span>
              <div>
                <strong>订单可追踪</strong>
                <p>从待支付到完成，每一步状态都可以回来查看。</p>
              </div>
            </div>
            <div>
              <span class="editorial__icon"><AppIcon name="sparkle" :size="19" /></span>
              <div>
                <strong>认真挑选</strong>
                <p>少一点选择困难，多一点「就是它了」。</p>
              </div>
            </div>
          </div>
        </section>
      </template>
    </section>
  </div>
</template>

<style scoped>
.hero {
  position: relative;
  overflow: hidden;
  padding: 3.8rem 0 4.8rem;
}

.hero::before {
  content: '';
  position: absolute;
  top: -14rem;
  left: -10rem;
  width: 34rem;
  height: 34rem;
  border-radius: 50%;
  border: 1px solid rgba(32, 28, 24, 0.08);
  pointer-events: none;
}

.hero__inner {
  display: grid;
  grid-template-columns: minmax(0, 1.05fr) minmax(0, 0.95fr);
  align-items: center;
  gap: 3rem;
}

.hero__copy {
  position: relative;
  z-index: 2;
}

.hero h1 {
  margin-top: 1.2rem;
  font-family: var(--font-display);
  font-size: clamp(3rem, 6.3vw, 5.7rem);
  font-weight: 600;
  line-height: 1.08;
  letter-spacing: -0.03em;
}

.hero h1 em {
  color: var(--accent);
  font-style: normal;
}

.hero__lead {
  max-width: 32rem;
  margin-top: 1.5rem;
  color: var(--ink-2);
  font-size: 1rem;
  line-height: 1.9;
}

.hero__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.75rem;
  margin-top: 2rem;
}

.hero__meta {
  display: flex;
  flex-wrap: wrap;
  gap: 1.6rem;
  margin-top: 2.2rem;
  color: var(--ink-3);
  font-size: 0.76rem;
}

.hero__meta span {
  display: inline-flex;
  align-items: baseline;
  gap: 0.3rem;
}

.hero__meta strong {
  color: var(--ink);
  font-size: 0.95rem;
  font-weight: 700;
}

.hero__art {
  position: relative;
  min-height: 34rem;
}

.hero-card {
  position: absolute;
  display: block;
  padding: 0.45rem;
  border: 1px solid rgba(255, 253, 248, 0.7);
  border-radius: 1.8rem;
  background: rgba(255, 253, 248, 0.55);
  box-shadow: 0 22px 60px rgba(89, 58, 25, 0.15);
  backdrop-filter: blur(10px);
  transition:
    transform 0.35s ease,
    box-shadow 0.35s ease;
}

.hero-card:hover {
  box-shadow: 0 28px 70px rgba(89, 58, 25, 0.22);
}

.hero-card :deep(.artwork) {
  border-radius: 1.4rem;
}

.hero-card--0 {
  top: 0;
  right: 0;
  width: 60%;
  transform: rotate(2.5deg);
}

.hero-card--1 {
  top: 34%;
  left: 0;
  width: 52%;
  transform: rotate(-3deg);
}

.hero-card--2 {
  right: 8%;
  bottom: 0;
  width: 44%;
  transform: rotate(1.5deg);
}

.hero-card:hover {
  transform: rotate(0) translateY(-4px);
}

.hero-card__caption {
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
  padding: 0.7rem 0.45rem 0.35rem;
}

.hero-card__caption span {
  color: var(--ink-3);
  font-size: 0.64rem;
  letter-spacing: 0.12em;
}

.hero-card__caption strong {
  overflow: hidden;
  color: var(--ink);
  font-family: var(--font-display);
  font-size: 0.95rem;
  font-weight: 600;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.hero-stamp {
  position: absolute;
  right: 2%;
  bottom: 23%;
  z-index: 5;
  display: grid;
  place-items: center;
  width: 4.8rem;
  height: 4.8rem;
  border-radius: 50%;
  color: var(--paper);
  background: var(--ink);
  font-size: 0.58rem;
  font-weight: 700;
  letter-spacing: 0.14em;
  line-height: 1.65;
  text-align: center;
  transform: rotate(9deg);
  box-shadow: 0 12px 30px rgba(32, 28, 24, 0.25);
}

.hero-empty {
  height: 34rem;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.8rem;
  border: 1px solid var(--line);
  border-radius: 2rem;
  background: linear-gradient(135deg, #f7dfcf, #e9bd93);
  color: #7a3217;
}

.hero-empty span {
  font-family: var(--font-display);
  font-size: 10rem;
  line-height: 0.8;
  opacity: 0.28;
}

.hero-empty p {
  font-size: 0.8rem;
  letter-spacing: 0.1em;
}

.home-section {
  padding-bottom: 3rem;
}

.error-bar {
  margin-bottom: 1.5rem;
}

.home-block {
  margin-top: 4.5rem;
}

.home-block:first-of-type {
  margin-top: 0;
}

.product-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 1.2rem;
}

.category-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 1rem;
}

.category-card {
  position: relative;
  display: flex;
  align-items: flex-end;
  gap: 0.8rem;
  min-height: 10rem;
  padding: 1.25rem;
  overflow: hidden;
  border: 1px solid rgba(255, 255, 255, 0.46);
  border-radius: 1.6rem;
  isolation: isolate;
  transition:
    transform 0.3s ease,
    box-shadow 0.3s ease;
}

.category-card:hover {
  transform: translateY(-4px);
  box-shadow: var(--shadow);
}

.category-card--0 {
  background: linear-gradient(135deg, #f8dccb, #eeab86);
  color: #743018;
}

.category-card--1 {
  background: linear-gradient(135deg, #dce7d6, #a1bc9e);
  color: #234c3a;
}

.category-card--2 {
  background: linear-gradient(135deg, #dce8ee, #9ebacb);
  color: #23414f;
}

.category-card--3 {
  background: linear-gradient(135deg, #f2ded9, #dba8a2);
  color: #6b2e2a;
}

.category-card--4 {
  background: linear-gradient(135deg, #f7ecc4, #e8c778);
  color: #6a4914;
}

.category-card__number {
  position: absolute;
  top: 1rem;
  right: 1.1rem;
  z-index: 2;
  font-size: 0.65rem;
  letter-spacing: 0.13em;
  opacity: 0.62;
}

.category-card__copy {
  position: relative;
  z-index: 2;
  flex: 1;
}

.category-card__copy h3 {
  font-family: var(--font-display);
  font-size: 1.45rem;
  font-weight: 600;
  line-height: 1.2;
}

.category-card__copy p {
  margin-top: 0.35rem;
  font-size: 0.72rem;
  opacity: 0.7;
  line-height: 1.5;
}

.category-card__arrow {
  position: relative;
  z-index: 2;
  display: grid;
  place-items: center;
  width: 2.2rem;
  height: 2.2rem;
  flex-shrink: 0;
  border-radius: 50%;
  color: currentColor;
  background: rgba(255, 253, 248, 0.42);
  transition:
    background 0.25s ease,
    transform 0.25s ease;
}

.category-card:hover .category-card__arrow {
  background: rgba(255, 253, 248, 0.72);
  transform: translateX(3px);
}

.category-card__orb {
  position: absolute;
  top: -3rem;
  right: -2.5rem;
  width: 9rem;
  height: 9rem;
  border: 1px solid currentColor;
  border-radius: 50%;
  opacity: 0.15;
}

.editorial {
  display: grid;
  grid-template-columns: 0.9fr 1.1fr;
  gap: 3rem;
  margin-top: 5rem;
  padding: 2.7rem;
  border-radius: 2rem;
  color: var(--paper);
  background:
    radial-gradient(circle at 92% 10%, rgba(227, 161, 43, 0.22), transparent 18rem),
    var(--ink);
}

.editorial .eyebrow {
  color: var(--amber);
}

.editorial h2 {
  margin-top: 0.8rem;
  font-family: var(--font-display);
  font-size: clamp(2rem, 3.5vw, 3rem);
  font-weight: 600;
  line-height: 1.2;
}

.editorial__copy p {
  max-width: 28rem;
  margin-top: 1.1rem;
  color: rgba(255, 248, 236, 0.62);
  font-size: 0.85rem;
  line-height: 1.9;
}

.editorial__points {
  display: grid;
  align-content: center;
  gap: 1.2rem;
}

.editorial__points > div {
  display: flex;
  gap: 0.85rem;
}

.editorial__icon {
  display: grid;
  place-items: center;
  width: 2.5rem;
  height: 2.5rem;
  flex-shrink: 0;
  border-radius: 0.9rem;
  color: var(--amber);
  background: rgba(255, 248, 236, 0.08);
}

.editorial__points strong {
  color: var(--paper);
  font-size: 0.88rem;
}

.editorial__points p {
  margin-top: 0.24rem;
  color: rgba(255, 248, 236, 0.52);
  font-size: 0.78rem;
  line-height: 1.7;
}

@media (max-width: 1024px) {
  .hero__inner {
    grid-template-columns: 1fr;
    gap: 2rem;
  }

  .hero__art {
    min-height: 27rem;
    max-width: 42rem;
    width: 100%;
    margin-inline: auto;
  }

  .hero-card--0 {
    width: 50%;
  }

  .hero-card--1 {
    top: 34%;
    width: 44%;
  }

  .hero-card--2 {
    width: 38%;
  }

  .product-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }

  .product-grid--four {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 800px) {
  .hero {
    padding-top: 2.6rem;
  }

  .category-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .editorial {
    grid-template-columns: 1fr;
    gap: 2rem;
    padding: 2rem;
  }
}

@media (max-width: 640px) {
  .hero {
    padding: 2rem 0 2.8rem;
  }

  .hero h1 {
    font-size: clamp(2.8rem, 14vw, 4.2rem);
  }

  .hero__lead {
    font-size: 0.9rem;
  }

  .hero__actions {
    align-items: stretch;
    flex-direction: column;
  }

  .hero__actions .btn {
    width: 100%;
  }

  .hero__meta {
    gap: 0.8rem 1.2rem;
  }

  .hero__art {
    min-height: 21rem;
  }

  .hero-card {
    padding: 0.32rem;
    border-radius: 1.35rem;
  }

  .hero-card :deep(.artwork) {
    border-radius: 1rem;
  }

  .hero-card__caption {
    padding: 0.5rem 0.25rem 0.2rem;
  }

  .hero-card__caption strong {
    font-size: 0.78rem;
  }

  .hero-card--0 {
    width: 56%;
  }

  .hero-card--1 {
    top: 31%;
    width: 49%;
  }

  .hero-card--2 {
    width: 42%;
  }

  .hero-stamp {
    right: 0;
    bottom: 22%;
    width: 3.8rem;
    height: 3.8rem;
    font-size: 0.48rem;
  }

  .hero-empty {
    height: 22rem;
  }

  .home-block {
    margin-top: 3.2rem;
  }

  .product-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.8rem;
  }

  .category-grid {
    grid-template-columns: 1fr;
  }

  .category-card {
    min-height: 8.5rem;
  }

  .section__desc {
    font-size: 0.8rem;
  }

  .editorial {
    padding: 1.6rem;
    border-radius: 1.6rem;
  }
}
</style>
