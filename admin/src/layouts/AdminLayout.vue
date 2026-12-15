<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessageBox } from 'element-plus'
import {
  ArrowDown,
  Expand,
  Fold,
  Goods,
  Grid,
  Odometer,
  ShoppingBag,
  SwitchButton,
  Ticket,
  Tickets,
  User,
  UserFilled,
} from '@element-plus/icons-vue'
import { useAuthStore } from '@/stores/auth'
import { formatDateTime } from '@/utils/format'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()

const sidebarCollapsed = ref(false)
const mobileOpen = ref(false)
const isMobile = ref(window.innerWidth < 960)
const profileVisible = ref(false)

const menuCollapsed = computed(() => sidebarCollapsed.value && !isMobile.value)
const avatarText = computed(() => (auth.displayName || 'A').slice(0, 1).toUpperCase())
const pageTitle = computed(() => route.meta.title || '')
const pageGroup = computed(() => route.meta.group || '')

function syncViewport() {
  isMobile.value = window.innerWidth < 960
  if (!isMobile.value) mobileOpen.value = false
}

function toggleSidebar() {
  if (isMobile.value) {
    mobileOpen.value = !mobileOpen.value
  } else {
    sidebarCollapsed.value = !sidebarCollapsed.value
  }
}

async function handleCommand(command: string) {
  if (command === 'profile') {
    profileVisible.value = true
    return
  }
  if (command === 'logout') {
    try {
      await ElMessageBox.confirm('退出后需要重新登录管理员账号。', '退出登录', {
        confirmButtonText: '退出登录',
        cancelButtonText: '取消',
        type: 'warning',
      })
    } catch {
      return
    }
    auth.logout()
    await router.replace({ name: 'login' })
  }
}

watch(
  () => route.fullPath,
  () => {
    mobileOpen.value = false
  },
)

onMounted(() => {
  syncViewport()
  window.addEventListener('resize', syncViewport)
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', syncViewport)
})
</script>

<template>
  <div class="admin-shell" :class="{ 'is-collapsed': menuCollapsed, 'is-mobile': isMobile }">
    <div v-if="isMobile && mobileOpen" class="sidebar-mask" @click="mobileOpen = false" />

    <aside class="sidebar" :class="{ 'is-open': mobileOpen }">
      <div class="brand">
        <div class="brand__mark">
          <el-icon :size="21"><ShoppingBag /></el-icon>
        </div>
        <div v-show="!menuCollapsed" class="brand__text">
          <strong>Mall Admin</strong>
          <span>商城运营管理后台</span>
        </div>
      </div>

      <div v-show="!menuCollapsed" class="nav-caption">工作导航</div>

      <el-menu :default-active="route.path" :collapse="menuCollapsed" :collapse-transition="false" router>
        <el-menu-item index="/dashboard">
          <el-icon><Odometer /></el-icon>
          <template #title>数据概览</template>
        </el-menu-item>
      </el-menu>

      <div v-show="!menuCollapsed" class="nav-caption nav-caption--second">业务管理</div>

      <el-menu :default-active="route.path" :collapse="menuCollapsed" :collapse-transition="false" router>
        <el-menu-item index="/products">
          <el-icon><Goods /></el-icon>
          <template #title>商品管理</template>
        </el-menu-item>
        <el-menu-item index="/categories">
          <el-icon><Grid /></el-icon>
          <template #title>分类管理</template>
        </el-menu-item>
        <el-menu-item index="/orders">
          <el-icon><Tickets /></el-icon>
          <template #title>订单管理</template>
        </el-menu-item>
        <el-menu-item index="/coupons">
          <el-icon><Ticket /></el-icon>
          <template #title>优惠券管理</template>
        </el-menu-item>
        <el-menu-item index="/users">
          <el-icon><User /></el-icon>
          <template #title>用户管理</template>
        </el-menu-item>
      </el-menu>

      <div class="sidebar-foot">
        <span class="sidebar-foot__dot" />
        <div v-show="!menuCollapsed">
          <strong>Go Mall</strong>
          <span>运营后台 · v1.0</span>
        </div>
      </div>
    </aside>

    <div class="admin-main">
      <header class="topbar">
        <div class="topbar__left">
          <button class="icon-btn" type="button" :aria-label="mobileOpen ? '收起菜单' : '展开菜单'" @click="toggleSidebar">
            <el-icon :size="18">
              <Fold v-if="!isMobile && !sidebarCollapsed" />
              <Expand v-else />
            </el-icon>
          </button>
          <el-breadcrumb separator="/">
            <el-breadcrumb-item>运营后台</el-breadcrumb-item>
            <el-breadcrumb-item v-if="pageGroup">{{ pageGroup }}</el-breadcrumb-item>
            <el-breadcrumb-item v-if="pageTitle">{{ pageTitle }}</el-breadcrumb-item>
          </el-breadcrumb>
        </div>

        <div class="topbar__right">
          <el-dropdown trigger="click" @command="handleCommand">
            <button class="user-trigger" type="button">
              <span class="user-avatar">{{ avatarText }}</span>
              <span class="user-meta">
                <strong>{{ auth.displayName }}</strong>
                <span>管理员</span>
              </span>
              <el-icon class="user-arrow"><ArrowDown /></el-icon>
            </button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="profile">
                  <el-icon><UserFilled /></el-icon>
                  账号信息
                </el-dropdown-item>
                <el-dropdown-item divided command="logout">
                  <el-icon><SwitchButton /></el-icon>
                  退出登录
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </header>

      <main class="content">
        <router-view v-slot="{ Component }">
          <transition name="page" mode="out-in">
            <component :is="Component" />
          </transition>
        </router-view>
      </main>
    </div>

    <el-dialog v-model="profileVisible" title="账号信息" width="440px" append-to-body>
      <el-descriptions :column="1" border>
        <el-descriptions-item label="用户名">{{ auth.user?.username || '—' }}</el-descriptions-item>
        <el-descriptions-item label="昵称">{{ auth.user?.nickname || '—' }}</el-descriptions-item>
        <el-descriptions-item label="邮箱">{{ auth.user?.email || '未绑定' }}</el-descriptions-item>
        <el-descriptions-item label="角色">
          <el-tag type="primary" effect="light">管理员</el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="状态">
          <el-tag type="success" effect="light">正常</el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="创建时间">
          {{ formatDateTime(auth.user?.created_at) }}
        </el-descriptions-item>
      </el-descriptions>
      <template #footer>
        <el-button @click="profileVisible = false">关闭</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.admin-shell {
  --sidebar-width: 236px;
  min-height: 100vh;
}

.admin-shell.is-collapsed {
  --sidebar-width: 78px;
}

.sidebar {
  position: fixed;
  inset: 0 auto 0 0;
  z-index: 30;
  display: flex;
  width: var(--sidebar-width);
  flex-direction: column;
  overflow: hidden;
  color: #c7d4e6;
  background:
    radial-gradient(circle at 30% 0%, rgba(47, 111, 235, 0.28), transparent 26rem),
    linear-gradient(180deg, #0a1729 0%, #10233d 56%, #0b1a2d 100%);
  box-shadow: 10px 0 34px rgba(8, 20, 36, 0.16);
  transition:
    width 0.22s ease,
    transform 0.22s ease;
}

.sidebar::after {
  position: absolute;
  right: -55px;
  bottom: 72px;
  width: 180px;
  height: 180px;
  border: 1px solid rgba(125, 179, 255, 0.1);
  border-radius: 50%;
  content: '';
  box-shadow:
    0 0 0 32px rgba(125, 179, 255, 0.035),
    0 0 0 66px rgba(125, 179, 255, 0.025);
  pointer-events: none;
}

.brand {
  display: flex;
  height: 92px;
  flex: none;
  align-items: center;
  gap: 12px;
  padding: 0 20px;
  white-space: nowrap;
}

.brand__mark {
  display: grid;
  width: 40px;
  height: 40px;
  flex: none;
  place-items: center;
  border: 1px solid rgba(255, 255, 255, 0.16);
  border-radius: 13px;
  color: #fff;
  background: linear-gradient(135deg, #2563eb 0%, #22d3ee 100%);
  box-shadow: 0 10px 24px rgba(37, 99, 235, 0.38);
}

.brand__text {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 4px;
}

.brand__text strong {
  color: #f4f8ff;
  font-size: 16px;
  font-weight: 750;
  letter-spacing: -0.02em;
}

.brand__text span {
  color: #8195b0;
  font-size: 10.5px;
  letter-spacing: 0.05em;
}

.nav-caption {
  padding: 8px 22px 7px;
  color: #657b99;
  font-size: 10px;
  font-weight: 700;
  letter-spacing: 0.15em;
  text-transform: uppercase;
  white-space: nowrap;
}

.nav-caption--second {
  margin-top: 7px;
}

.sidebar :deep(.el-menu) {
  border-right: none;
  background: transparent;
}

.sidebar :deep(.el-menu-item) {
  height: 46px;
  margin: 4px 12px;
  padding: 0 14px !important;
  border-radius: 12px;
  color: #9db0c8;
  font-size: 13.5px;
  line-height: 46px;
  transition:
    background 0.18s ease,
    color 0.18s ease;
}

.sidebar :deep(.el-menu-item:hover) {
  color: #e4edfa;
  background: rgba(255, 255, 255, 0.06);
}

.sidebar :deep(.el-menu-item.is-active) {
  color: #fff;
  background: linear-gradient(90deg, rgba(37, 99, 235, 0.95), rgba(56, 130, 246, 0.68));
  box-shadow: 0 9px 22px rgba(22, 80, 204, 0.3);
}

.sidebar :deep(.el-menu-item .el-icon) {
  margin-right: 11px;
  font-size: 18px;
}

.sidebar :deep(.el-menu--collapse .el-menu-item) {
  justify-content: center;
  margin-right: 10px;
  margin-left: 10px;
  padding: 0 !important;
}

.sidebar :deep(.el-menu--collapse .el-menu-item .el-icon) {
  margin-right: 0;
}

.sidebar-foot {
  position: relative;
  z-index: 1;
  display: flex;
  flex: none;
  align-items: center;
  gap: 10px;
  margin-top: auto;
  padding: 18px 22px 22px;
  border-top: 1px solid rgba(255, 255, 255, 0.06);
}

.sidebar-foot__dot {
  width: 8px;
  height: 8px;
  flex: none;
  border-radius: 50%;
  background: #34d399;
  box-shadow: 0 0 0 5px rgba(52, 211, 153, 0.12);
}

.sidebar-foot div {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 3px;
  white-space: nowrap;
}

.sidebar-foot strong {
  color: #d7e6fa;
  font-size: 11.5px;
}

.sidebar-foot span:last-child {
  color: #6f85a3;
  font-size: 10px;
}

.admin-main {
  min-height: 100vh;
  margin-left: var(--sidebar-width);
  transition: margin-left 0.22s ease;
}

.topbar {
  position: sticky;
  top: 0;
  z-index: 20;
  display: flex;
  height: 70px;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 0 28px;
  border-bottom: 1px solid rgba(224, 233, 246, 0.9);
  background: rgba(255, 255, 255, 0.86);
  backdrop-filter: blur(18px);
}

.topbar__left {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 14px;
}

.icon-btn {
  display: grid;
  width: 38px;
  height: 38px;
  flex: none;
  place-items: center;
  border: 1px solid var(--mall-border);
  border-radius: 11px;
  color: #42516a;
  background: #fff;
  cursor: pointer;
  transition:
    border-color 0.18s ease,
    color 0.18s ease,
    background 0.18s ease;
}

.icon-btn:hover {
  border-color: #c8d9f7;
  color: var(--mall-blue);
  background: #f7faff;
}

.topbar__left :deep(.el-breadcrumb__inner) {
  color: #97a3b6;
  font-size: 12px;
  font-weight: 500;
}

.topbar__left :deep(.el-breadcrumb__item:last-child .el-breadcrumb__inner) {
  color: #354258;
  font-weight: 650;
}

.topbar__right {
  display: flex;
  align-items: center;
  gap: 10px;
}

.user-trigger {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 5px 10px 5px 6px;
  border: 1px solid var(--mall-border);
  border-radius: 12px;
  color: var(--mall-text);
  background: #fff;
  cursor: pointer;
  transition:
    border-color 0.18s ease,
    box-shadow 0.18s ease;
}

.user-trigger:hover {
  border-color: #cbdcf8;
  box-shadow: 0 8px 18px rgba(37, 99, 235, 0.08);
}

.user-avatar {
  display: grid;
  width: 32px;
  height: 32px;
  flex: none;
  place-items: center;
  border-radius: 10px;
  color: #fff;
  background: linear-gradient(135deg, #2563eb, #0ea5e9);
  font-size: 12px;
  font-weight: 750;
}

.user-meta {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
  line-height: 1.15;
}

.user-meta strong {
  max-width: 110px;
  overflow: hidden;
  font-size: 12.5px;
  font-weight: 650;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.user-meta span {
  color: var(--mall-muted);
  font-size: 10.5px;
}

.user-arrow {
  color: #9ba8bb;
  font-size: 12px;
}

.content {
  width: 100%;
  max-width: 1540px;
  margin: 0 auto;
  padding: 26px 28px 42px;
}

.sidebar-mask {
  position: fixed;
  inset: 0;
  z-index: 25;
  background: rgba(7, 17, 31, 0.45);
  backdrop-filter: blur(2px);
}

.admin-shell.is-mobile .admin-main {
  margin-left: 0;
}

.admin-shell.is-mobile .sidebar {
  width: 264px;
  transform: translateX(-100%);
}

.admin-shell.is-mobile .sidebar.is-open {
  transform: translateX(0);
}

@media (max-width: 760px) {
  .topbar {
    height: 64px;
    padding: 0 16px;
  }

  .content {
    padding: 18px 16px 34px;
  }

  .topbar__left :deep(.el-breadcrumb__item:first-child),
  .topbar__left :deep(.el-breadcrumb__separator:first-of-type) {
    display: none;
  }

  .user-meta {
    display: none;
  }

  .user-trigger {
    padding: 4px 8px 4px 4px;
  }
}
</style>
