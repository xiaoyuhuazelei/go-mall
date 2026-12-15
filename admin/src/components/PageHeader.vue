<script setup lang="ts">
defineProps<{
  eyebrow?: string
  title: string
  description?: string
}>()
</script>

<template>
  <header class="page-head">
    <div class="page-head__copy">
      <p v-if="eyebrow" class="page-head__eyebrow">{{ eyebrow }}</p>
      <h1 class="page-head__title">{{ title }}</h1>
      <p v-if="description" class="page-head__desc">{{ description }}</p>
    </div>
    <div v-if="$slots.actions" class="page-head__actions">
      <slot name="actions" />
    </div>
  </header>
</template>

<style scoped>
.page-head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 20px;
  margin-bottom: 22px;
}

.page-head__copy {
  min-width: 0;
}

.page-head__eyebrow {
  margin-bottom: 7px;
  color: var(--mall-blue);
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.16em;
  text-transform: uppercase;
}

.page-head__title {
  color: var(--mall-ink);
  font-size: 28px;
  font-weight: 760;
  letter-spacing: -0.035em;
  line-height: 1.2;
}

.page-head__desc {
  max-width: 680px;
  margin-top: 8px;
  color: var(--mall-muted);
  font-size: 13px;
  line-height: 1.7;
}

.page-head__actions {
  display: flex;
  flex: none;
  align-items: center;
  gap: 10px;
}

@media (max-width: 700px) {
  .page-head {
    align-items: flex-start;
    flex-direction: column;
    gap: 14px;
  }

  .page-head__title {
    font-size: 24px;
  }
}
</style>
