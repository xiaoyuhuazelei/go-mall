<script setup lang="ts">
/**
 * 商城分页器：page/size/total 受控，页码变化只 emit change，由页面写入路由 query。
 * 页码较多时保留首尾与当前页附近，中间用省略号折叠。
 */
import { computed } from 'vue'
import AppIcon from './AppIcon.vue'

const props = withDefaults(
  defineProps<{
    page: number
    total: number
    size: number
  }>(),
  {
    page: 1,
    total: 0,
    size: 12,
  },
)

const emit = defineEmits<{
  (event: 'change', page: number): void
}>()

const totalPages = computed(() => Math.max(1, Math.ceil(props.total / Math.max(1, props.size))))

const pageItems = computed<(number | 'ellipsis')[]>(() => {
  const total = totalPages.value
  const current = props.page
  if (total <= 7) return Array.from({ length: total }, (_, index) => index + 1)

  const pages = new Set<number>([1, total, current - 1, current, current + 1])
  if (current <= 3) {
    pages.add(2)
    pages.add(3)
    pages.add(4)
  }
  if (current >= total - 2) {
    pages.add(total - 3)
    pages.add(total - 2)
    pages.add(total - 1)
  }

  const sorted = [...pages].filter((page) => page >= 1 && page <= total).sort((a, b) => a - b)
  const items: (number | 'ellipsis')[] = []
  sorted.forEach((page, index) => {
    if (index > 0 && page - (sorted[index - 1] ?? page) > 1) {
      items.push('ellipsis')
    }
    items.push(page)
  })
  return items
})

function go(page: number): void {
  const target = Math.min(totalPages.value, Math.max(1, page))
  if (target !== props.page) emit('change', target)
}
</script>

<template>
  <nav v-if="totalPages > 1" class="pagination" aria-label="分页导航">
    <button
      type="button"
      class="pagination__arrow"
      :disabled="page <= 1"
      aria-label="上一页"
      @click="go(page - 1)"
    >
      <AppIcon name="arrow-left" :size="16" />
    </button>

    <template v-for="(item, index) in pageItems" :key="`${item}-${index}`">
      <span v-if="item === 'ellipsis'" class="pagination__ellipsis">…</span>
      <button
        v-else
        type="button"
        class="pagination__button"
        :class="{ 'is-active': item === page }"
        :aria-current="item === page ? 'page' : undefined"
        @click="go(item)"
      >
        {{ item }}
      </button>
    </template>

    <button
      type="button"
      class="pagination__arrow"
      :disabled="page >= totalPages"
      aria-label="下一页"
      @click="go(page + 1)"
    >
      <AppIcon name="arrow-right" :size="16" />
    </button>
  </nav>
</template>

<style scoped>
.pagination {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 0.35rem;
  padding-top: 1rem;
}

.pagination__button,
.pagination__arrow {
  display: grid;
  place-items: center;
  min-width: 2.35rem;
  height: 2.35rem;
  padding: 0 0.55rem;
  border: 1px solid transparent;
  border-radius: 999px;
  background: transparent;
  color: var(--ink-2);
  font-size: 0.82rem;
  font-weight: 600;
  transition:
    background 0.2s ease,
    color 0.2s ease,
    border-color 0.2s ease;
}

.pagination__button:hover,
.pagination__arrow:hover:not(:disabled) {
  background: var(--surface);
  border-color: var(--line);
  color: var(--ink);
}

.pagination__button.is-active {
  background: var(--ink);
  color: var(--paper);
  border-color: var(--ink);
}

.pagination__arrow:disabled {
  opacity: 0.3;
  cursor: not-allowed;
}

.pagination__ellipsis {
  color: var(--ink-3);
  padding: 0 0.15rem;
}
</style>
