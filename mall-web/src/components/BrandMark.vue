<script setup lang="ts">
/**
 * 商城主品牌标识，可点击回到首页。
 * inverse 用于深色背景（页脚）上反白显示。
 */
import AppIcon from './AppIcon.vue'

withDefaults(
  defineProps<{
    inverse?: boolean
  }>(),
  {
    inverse: false,
  },
)
</script>

<template>
  <RouterLink to="/" class="brand" :class="{ 'brand--inverse': inverse }" aria-label="MALL 选物首页">
    <span class="brand__mark">
      <AppIcon name="bag" :size="20" />
    </span>
    <span class="brand__text">
      <strong>MALL</strong>
      <small>选物</small>
    </span>
  </RouterLink>
</template>

<style scoped>
.brand {
  display: inline-flex;
  align-items: center;
  gap: 0.65rem;
  color: var(--ink);
  flex-shrink: 0;
}

.brand__mark {
  width: 2.25rem;
  height: 2.25rem;
  display: grid;
  place-items: center;
  border-radius: 0.85rem;
  color: #fff8ec;
  background: var(--accent);
  box-shadow: 0 8px 18px rgba(217, 72, 15, 0.22);
}

.brand__text {
  display: flex;
  align-items: baseline;
  gap: 0.35rem;
  line-height: 1;
}

.brand__text strong {
  font-family: var(--font-sans);
  font-size: 1.02rem;
  font-weight: 800;
  letter-spacing: 0.14em;
}

.brand__text small {
  font-family: var(--font-display);
  font-size: 0.82rem;
  color: var(--ink-2);
  letter-spacing: 0.08em;
}

.brand--inverse {
  color: var(--paper);
}

.brand--inverse .brand__text small {
  color: rgba(255, 248, 236, 0.6);
}
</style>
