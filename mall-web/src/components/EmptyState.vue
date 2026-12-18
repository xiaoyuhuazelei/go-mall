<script setup lang="ts">
/**
 * 空状态/轻错误提示。
 * 页面传入标题与说明，操作按钮通过默认插槽传入，保持各页操作一致。
 */
import AppIcon from './AppIcon.vue'

type EmptyIcon = 'bag' | 'package' | 'search' | 'user' | 'check' | 'coupon' | 'heart'

withDefaults(
  defineProps<{
    title: string
    description?: string
    icon?: EmptyIcon
  }>(),
  {
    description: '',
    icon: 'package',
  },
)
</script>

<template>
  <div class="empty-state">
    <span class="empty-state__icon">
      <AppIcon :name="icon" :size="28" />
    </span>
    <h2>{{ title }}</h2>
    <p v-if="description">{{ description }}</p>
    <div v-if="$slots.default" class="empty-state__actions">
      <slot />
    </div>
  </div>
</template>

<style scoped>
.empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  min-height: 280px;
  padding: 2.5rem 1.5rem;
  text-align: center;
  border: 1px dashed var(--line-strong);
  border-radius: var(--radius-lg);
  background: rgba(255, 253, 248, 0.62);
}

.empty-state__icon {
  display: grid;
  place-items: center;
  width: 4rem;
  height: 4rem;
  margin-bottom: 1.1rem;
  border-radius: 50%;
  color: var(--accent);
  background: var(--accent-soft);
}

.empty-state h2 {
  font-family: var(--font-display);
  font-size: 1.35rem;
  font-weight: 600;
  color: var(--ink);
}

.empty-state p {
  max-width: 34rem;
  margin-top: 0.6rem;
  color: var(--ink-2);
  font-size: 0.9rem;
  line-height: 1.75;
}

.empty-state__actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 0.75rem;
  margin-top: 1.4rem;
}
</style>
