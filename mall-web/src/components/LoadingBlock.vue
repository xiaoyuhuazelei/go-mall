<script setup lang="ts">
/**
 * 区块加载态：带文案的旋转指示器，用于整块内容尚未返回时占位。
 */
withDefaults(
  defineProps<{
    text?: string
  }>(),
  {
    text: '正在整理好物…',
  },
)
</script>

<template>
  <div class="loading-block" role="status" aria-live="polite">
    <span class="loading-block__spinner" aria-hidden="true"></span>
    <p>{{ text }}</p>
  </div>
</template>

<style scoped>
.loading-block {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.85rem;
  min-height: 220px;
  color: var(--ink-2);
  font-size: 0.86rem;
}

.loading-block__spinner {
  width: 2rem;
  height: 2rem;
  border: 2px solid var(--line-strong);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: spin 0.75s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
</style>
