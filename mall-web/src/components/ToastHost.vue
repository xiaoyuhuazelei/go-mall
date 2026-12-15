<script setup lang="ts">
/**
 * 全局 Toast 渲染器：移动端会自动抬到底部 Tab 上方。
 * 提示的增删由 toast store 负责，这里只处理展示与关闭按钮。
 */
import { useToastStore } from '@/stores/toast'
import AppIcon from './AppIcon.vue'

const toast = useToastStore()
</script>

<template>
  <TransitionGroup name="toast" tag="div" class="toast-host" aria-live="polite">
    <div
      v-for="item in toast.items"
      :key="item.id"
      class="toast"
      :class="`toast--${item.type}`"
      role="status"
    >
      <span class="toast__icon">
        <AppIcon :name="item.type === 'success' ? 'check' : item.type === 'error' ? 'close' : 'sparkle'" :size="14" />
      </span>
      <span class="toast__message">{{ item.message }}</span>
      <button type="button" class="toast__close" aria-label="关闭提示" @click="toast.remove(item.id)">
        <AppIcon name="close" :size="13" />
      </button>
    </div>
  </TransitionGroup>
</template>

<style scoped>
.toast-host {
  position: fixed;
  z-index: 120;
  right: 1.25rem;
  bottom: 1.25rem;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 0.65rem;
  pointer-events: none;
}

.toast {
  display: flex;
  align-items: center;
  gap: 0.7rem;
  max-width: min(26rem, calc(100vw - 2rem));
  padding: 0.8rem 0.85rem 0.8rem 0.95rem;
  border: 1px solid rgba(255, 255, 255, 0.12);
  border-radius: 1rem;
  color: #fffaf1;
  background: rgba(31, 27, 22, 0.94);
  box-shadow: 0 18px 50px rgba(31, 27, 22, 0.22);
  pointer-events: auto;
  transition: background 0.2s ease;
}

.toast--success {
  background: rgba(36, 80, 62, 0.96);
}

.toast--error {
  background: rgba(133, 45, 25, 0.96);
}

.toast__icon {
  display: grid;
  place-items: center;
  width: 1.55rem;
  height: 1.55rem;
  flex-shrink: 0;
  border-radius: 50%;
  color: var(--ink);
  background: rgba(255, 248, 236, 0.88);
}

.toast__message {
  font-size: 0.83rem;
  line-height: 1.45;
}

.toast__close {
  display: grid;
  place-items: center;
  width: 1.65rem;
  height: 1.65rem;
  margin-left: 0.15rem;
  border: 0;
  border-radius: 50%;
  color: inherit;
  background: transparent;
  opacity: 0.65;
  flex-shrink: 0;
}

.toast__close:hover {
  opacity: 1;
  background: rgba(255, 255, 255, 0.1);
}

.toast-enter-active,
.toast-leave-active {
  transition:
    opacity 0.22s ease,
    transform 0.22s ease;
}

.toast-enter-from,
.toast-leave-to {
  opacity: 0;
  transform: translateY(8px);
}

@media (max-width: 768px) {
  .toast-host {
    right: 1rem;
    bottom: calc(5.25rem + env(safe-area-inset-bottom));
    left: 1rem;
    align-items: stretch;
  }

  .toast {
    max-width: none;
    width: 100%;
  }
}
</style>
