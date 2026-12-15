<script setup lang="ts">
/**
 * 商城外壳：统一管理页头、页脚、移动端 Tab、路由页面过渡和全局 Toast。
 * 登录态变化时同步购物车；登录/注册等 bare 页面则隐藏商城外壳。
 */
import { computed, onMounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import AppFooter from '@/components/AppFooter.vue'
import AppHeader from '@/components/AppHeader.vue'
import MobileTabBar from '@/components/MobileTabBar.vue'
import ToastHost from '@/components/ToastHost.vue'
import { useAuthStore } from '@/stores/auth'
import { useCartStore } from '@/stores/cart'

const route = useRoute()
const auth = useAuthStore()
const cart = useCartStore()

const bare = computed(() => Boolean(route.meta.bare))

// 登录成功/刷新带 token 时预加载购物车；退出登录时立刻丢弃本地购物车。
watch(
  () => auth.isAuthenticated,
  (authenticated) => {
    if (authenticated) {
      void cart.load()
    } else {
      cart.reset()
    }
  },
  { immediate: true },
)

onMounted(() => {
  // token 存在但本地没有用户信息时补一次 profile；401 会自动回登录页。
  if (auth.isAuthenticated) {
    void auth.ensureProfile().catch(() => undefined)
  }
})
</script>

<template>
  <div class="app-shell">
    <AppHeader v-if="!bare" />

    <main class="app-main" :class="{ 'app-main--bare': bare }">
      <RouterView v-slot="{ Component }">
        <Transition name="page" mode="out-in">
          <component :is="Component" :key="route.path" />
        </Transition>
      </RouterView>
    </main>

    <AppFooter v-if="!bare" />
    <MobileTabBar v-if="!bare" />
    <ToastHost />
  </div>
</template>
