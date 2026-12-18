<script setup lang="ts">
/**
 * 移动端底部 Tab：首页、商品、购物车、我的。
 * 窄屏才显示；订单、商品详情等子页面会高亮所属主 Tab。
 */
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { useCartStore } from '@/stores/cart'
import AppIcon from './AppIcon.vue'

const route = useRoute()
const auth = useAuthStore()
const cart = useCartStore()

const isProductsActive = computed(
  () => route.name === 'products' || route.name === 'product-detail',
)
const isCartActive = computed(() => route.name === 'cart' || route.name === 'checkout')
const isAccountActive = computed(() =>
  ['account', 'orders', 'order-detail', 'favorites', 'login', 'register'].includes(
    String(route.name),
  ),
)
</script>

<template>
  <nav class="mobile-tabbar" aria-label="移动端导航">
    <RouterLink to="/" class="mobile-tab" :class="{ 'is-active': route.name === 'home' }">
      <AppIcon name="home" :size="20" />
      <span>首页</span>
    </RouterLink>

    <RouterLink
      :to="{ name: 'products' }"
      class="mobile-tab"
      :class="{ 'is-active': isProductsActive }"
    >
      <AppIcon name="grid" :size="20" />
      <span>商品</span>
    </RouterLink>

    <RouterLink
      :to="{ name: 'cart' }"
      class="mobile-tab"
      :class="{ 'is-active': isCartActive }"
    >
      <span class="mobile-tab__icon">
        <AppIcon name="bag" :size="20" />
        <span v-if="cart.count > 0" class="mobile-tab__badge">
          {{ cart.count > 99 ? '99+' : cart.count }}
        </span>
      </span>
      <span>购物车</span>
    </RouterLink>

    <RouterLink
      :to="auth.isAuthenticated ? { name: 'account' } : { name: 'login' }"
      class="mobile-tab"
      :class="{ 'is-active': isAccountActive }"
    >
      <AppIcon name="user" :size="20" />
      <span>我的</span>
    </RouterLink>
  </nav>
</template>

<style scoped>
.mobile-tabbar {
  display: none;
}

@media (max-width: 768px) {
  .mobile-tabbar {
    position: fixed;
    right: 0;
    bottom: 0;
    left: 0;
    z-index: 60;
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    padding: 0.45rem 0.5rem calc(0.45rem + env(safe-area-inset-bottom));
    border-top: 1px solid var(--line);
    background: rgba(255, 253, 248, 0.94);
    backdrop-filter: blur(18px);
  }

  .mobile-tab {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 0.22rem;
    min-height: 3.1rem;
    border-radius: 1rem;
    color: var(--ink-3);
    font-size: 0.68rem;
    font-weight: 600;
    transition:
      color 0.2s ease,
      background 0.2s ease;
  }

  .mobile-tab.is-active {
    color: var(--accent);
    background: rgba(217, 72, 15, 0.06);
  }

  .mobile-tab__icon {
    position: relative;
    display: grid;
    place-items: center;
  }

  .mobile-tab__badge {
    position: absolute;
    top: -0.5rem;
    right: -0.78rem;
    min-width: 1.05rem;
    height: 1.05rem;
    padding: 0 0.24rem;
    display: grid;
    place-items: center;
    border-radius: 999px;
    color: #fff8ec;
    background: var(--accent);
    font-size: 0.56rem;
    line-height: 1;
  }
}
</style>
