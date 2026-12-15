<script setup lang="ts">
/**
 * 商城页头：公告条、主导航、搜索、账号与购物车入口。
 * 桌面端搜索常驻，窄屏下折叠为展开式搜索行；关键词与商品列表路由的 query 保持同步。
 */
import { nextTick, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { useCartStore } from '@/stores/cart'
import AppIcon from './AppIcon.vue'
import BrandMark from './BrandMark.vue'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const cart = useCartStore()

const keyword = ref('')
const mobileSearchOpen = ref(false)
const mobileSearchInput = ref<HTMLInputElement | null>(null)

// 商品页从地址栏回填关键词；其它页面不改写输入框，避免用户正在别处输入时被清空。
watch(
  () => route.query.keyword,
  (value) => {
    if (route.name === 'products') {
      keyword.value = typeof value === 'string' ? value : ''
    }
  },
  { immediate: true },
)

// 路由变化时收起移动搜索行，避免下一个页面还停留在展开状态。
watch(
  () => route.fullPath,
  () => {
    mobileSearchOpen.value = false
  },
)

function submitSearch(): void {
  const value = keyword.value.trim()
  mobileSearchOpen.value = false
  void router.push({ name: 'products', query: value ? { keyword: value } : {} })
}

async function toggleMobileSearch(): Promise<void> {
  mobileSearchOpen.value = !mobileSearchOpen.value
  if (mobileSearchOpen.value) {
    await nextTick()
    mobileSearchInput.value?.focus()
  }
}
</script>

<template>
  <header class="site-header">
    <div class="announcement">
      <div class="container announcement__inner">
        <span class="announcement__text">
          <AppIcon name="sparkle" :size="13" />
          把日常，过成喜欢的样子
        </span>
        <RouterLink :to="{ name: 'products' }" class="announcement__link">
          浏览本周精选
          <AppIcon name="arrow-right" :size="13" />
        </RouterLink>
      </div>
    </div>

    <div class="header-bar">
      <div class="container header-bar__inner">
        <BrandMark />

        <nav class="main-nav" aria-label="主导航">
          <RouterLink
            to="/"
            class="main-nav__link"
            :class="{ 'is-active': route.name === 'home' }"
          >
            首页
          </RouterLink>
          <RouterLink
            :to="{ name: 'products' }"
            class="main-nav__link"
            :class="{ 'is-active': route.name === 'products' || route.name === 'product-detail' }"
          >
            全部商品
          </RouterLink>
          <RouterLink
            :to="{ name: 'orders' }"
            class="main-nav__link"
            :class="{ 'is-active': route.name === 'orders' || route.name === 'order-detail' }"
          >
            我的订单
          </RouterLink>
        </nav>

        <form class="header-search" role="search" @submit.prevent="submitSearch">
          <label for="header-search-input" class="sr-only">搜索商品</label>
          <input
            id="header-search-input"
            v-model="keyword"
            type="search"
            class="header-search__input"
            placeholder="搜索商品或关键词"
            autocomplete="off"
          />
          <button type="submit" class="header-search__button" aria-label="搜索">
            <AppIcon name="search" :size="18" />
          </button>
        </form>

        <div class="header-actions">
          <button
            type="button"
            class="header-icon header-icon--search"
            :aria-expanded="mobileSearchOpen"
            aria-label="打开搜索"
            @click="toggleMobileSearch"
          >
            <AppIcon name="search" :size="21" />
          </button>

          <RouterLink
            :to="auth.isAuthenticated ? { name: 'account' } : { name: 'login' }"
            class="header-action header-action--account"
          >
            <AppIcon name="user" :size="20" />
            <span class="header-action__label">{{ auth.isAuthenticated ? auth.displayName : '登录' }}</span>
          </RouterLink>

          <RouterLink :to="{ name: 'cart' }" class="header-action header-action--cart">
            <span class="header-action__icon">
              <AppIcon name="bag" :size="20" />
              <span v-if="cart.count > 0" class="cart-count">{{ cart.count > 99 ? '99+' : cart.count }}</span>
            </span>
            <span class="header-action__label">购物车</span>
          </RouterLink>
        </div>
      </div>

      <Transition name="search-row">
        <form
          v-if="mobileSearchOpen"
          class="mobile-search"
          role="search"
          @submit.prevent="submitSearch"
        >
          <div class="container mobile-search__inner">
            <AppIcon name="search" :size="18" />
            <label for="mobile-search-input" class="sr-only">搜索商品</label>
            <input
              id="mobile-search-input"
              ref="mobileSearchInput"
              v-model="keyword"
              type="search"
              class="mobile-search__input"
              placeholder="搜索商品或关键词"
              autocomplete="off"
            />
            <button type="submit" class="mobile-search__submit">搜索</button>
            <button
              type="button"
              class="mobile-search__close"
              aria-label="关闭搜索"
              @click="mobileSearchOpen = false"
            >
              <AppIcon name="close" :size="17" />
            </button>
          </div>
        </form>
      </Transition>
    </div>
  </header>
</template>

<style scoped>
.site-header {
  position: sticky;
  top: 0;
  z-index: 50;
}

.announcement {
  background: var(--ink);
  color: rgba(255, 248, 236, 0.88);
  font-size: 0.74rem;
  letter-spacing: 0.02em;
}

.announcement__inner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  min-height: 2.1rem;
}

.announcement__text {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
}

.announcement__text :deep(svg) {
  color: var(--amber);
}

.announcement__link {
  display: inline-flex;
  align-items: center;
  gap: 0.32rem;
  color: var(--paper);
  transition: opacity 0.2s ease;
}

.announcement__link:hover {
  opacity: 0.75;
}

.header-bar {
  background: rgba(247, 242, 232, 0.9);
  border-bottom: 1px solid var(--line);
  backdrop-filter: blur(18px);
}

.header-bar__inner {
  display: flex;
  align-items: center;
  gap: 1.5rem;
  height: 4.75rem;
}

.main-nav {
  display: flex;
  align-items: center;
  gap: 1.45rem;
  flex-shrink: 0;
}

.main-nav__link {
  position: relative;
  padding: 0.5rem 0;
  color: var(--ink-2);
  font-size: 0.86rem;
  font-weight: 600;
  transition: color 0.2s ease;
}

.main-nav__link::after {
  content: '';
  position: absolute;
  left: 0;
  right: 0;
  bottom: 0.1rem;
  height: 2px;
  border-radius: 2px;
  background: var(--accent);
  transform: scaleX(0);
  transform-origin: left;
  transition: transform 0.25s ease;
}

.main-nav__link:hover,
.main-nav__link.is-active {
  color: var(--ink);
}

.main-nav__link.is-active::after {
  transform: scaleX(1);
}

.header-search {
  position: relative;
  flex: 1;
  max-width: 19rem;
  margin-left: auto;
}

.header-search__input {
  width: 100%;
  height: 2.55rem;
  padding: 0 2.8rem 0 1rem;
  border: 1px solid var(--line);
  border-radius: 999px;
  background: rgba(255, 253, 248, 0.72);
  color: var(--ink);
  font-size: 0.82rem;
  outline: none;
  transition:
    border-color 0.2s ease,
    background 0.2s ease,
    box-shadow 0.2s ease;
}

.header-search__input::placeholder {
  color: var(--ink-3);
}

.header-search__input:focus {
  border-color: rgba(217, 72, 15, 0.45);
  background: var(--surface);
  box-shadow: 0 0 0 4px rgba(217, 72, 15, 0.08);
}

.header-search__input::-webkit-search-cancel-button {
  display: none;
}

.header-search__button {
  position: absolute;
  top: 50%;
  right: 0.3rem;
  width: 2rem;
  height: 2rem;
  display: grid;
  place-items: center;
  border: 0;
  border-radius: 50%;
  color: var(--ink);
  background: var(--bg-soft);
  transform: translateY(-50%);
  transition:
    background 0.2s ease,
    color 0.2s ease;
}

.header-search__button:hover {
  color: var(--paper);
  background: var(--accent);
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 0.85rem;
  flex-shrink: 0;
}

.header-icon,
.header-action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 0.42rem;
  min-height: 2.5rem;
  border: 0;
  border-radius: 999px;
  color: var(--ink);
  background: transparent;
  font-size: 0.82rem;
  font-weight: 600;
  transition:
    background 0.2s ease,
    color 0.2s ease;
}

.header-icon {
  width: 2.5rem;
  padding: 0;
}

.header-icon:hover,
.header-action:hover {
  background: rgba(32, 28, 24, 0.06);
}

.header-icon--search {
  display: none;
}

.header-action__label {
  max-width: 6rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.header-action__icon {
  position: relative;
  display: grid;
  place-items: center;
}

.cart-count {
  position: absolute;
  top: -0.55rem;
  right: -0.7rem;
  min-width: 1.1rem;
  height: 1.1rem;
  padding: 0 0.28rem;
  display: grid;
  place-items: center;
  border-radius: 999px;
  background: var(--accent);
  color: #fff8ec;
  font-size: 0.6rem;
  font-weight: 700;
  line-height: 1;
  box-shadow: 0 0 0 2px var(--bg);
}

.mobile-search {
  border-top: 1px solid var(--line);
  background: rgba(247, 242, 232, 0.96);
}

.mobile-search__inner {
  display: flex;
  align-items: center;
  gap: 0.7rem;
  height: 3.6rem;
  color: var(--ink-2);
}

.mobile-search__input {
  flex: 1;
  min-width: 0;
  border: 0;
  background: transparent;
  color: var(--ink);
  font-size: 0.9rem;
  outline: none;
}

.mobile-search__input::placeholder {
  color: var(--ink-3);
}

.mobile-search__input::-webkit-search-cancel-button {
  display: none;
}

.mobile-search__submit {
  border: 0;
  border-radius: 999px;
  background: var(--ink);
  color: var(--paper);
  padding: 0.5rem 0.95rem;
  font-size: 0.78rem;
  font-weight: 600;
}

.mobile-search__close {
  display: grid;
  place-items: center;
  width: 2rem;
  height: 2rem;
  border: 0;
  border-radius: 50%;
  color: var(--ink);
  background: transparent;
}

.mobile-search__close:hover {
  background: rgba(32, 28, 24, 0.06);
}

.search-row-enter-active,
.search-row-leave-active {
  transition:
    opacity 0.2s ease,
    transform 0.2s ease;
}

.search-row-enter-from,
.search-row-leave-to {
  opacity: 0;
  transform: translateY(-4px);
}

@media (max-width: 960px) {
  .main-nav,
  .header-search {
    display: none;
  }

  .header-actions {
    margin-left: auto;
  }

  .header-icon--search {
    display: inline-flex;
  }
}

@media (max-width: 768px) {
  .announcement__inner {
    min-height: 1.9rem;
  }

  .announcement__link {
    display: none;
  }

  .header-bar__inner {
    height: 4rem;
    gap: 0.75rem;
  }

  .header-action--account {
    display: none;
  }

  .header-action__label {
    display: none;
  }

  .header-actions {
    gap: 0.3rem;
  }

  .header-action {
    min-height: 2.35rem;
    padding: 0 0.35rem;
  }
}
</style>
