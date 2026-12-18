<script setup lang="ts">
/**
 * 收藏卡片：展示当前商品信息、收藏时间与取消收藏入口。
 * 商品价格/库存不是收藏快照，商品下架或改价后这里会实时反映当前状态。
 */
import type { FavoriteItem } from '@/types/api'
import { formatDate, formatPrice, formatSales } from '@/utils/format'
import AppIcon from './AppIcon.vue'
import ProductArtwork from './ProductArtwork.vue'

const props = withDefaults(
  defineProps<{
    favorite: FavoriteItem
    removing?: boolean
  }>(),
  {
    removing: false,
  },
)

defineEmits<{
  (event: 'remove', favorite: FavoriteItem): void
}>()
</script>

<template>
  <article class="favorite-card">
    <RouterLink
      :to="{ name: 'product-detail', params: { id: props.favorite.product_id } }"
      class="favorite-card__media"
      :aria-label="`查看 ${props.favorite.product.name}`"
    >
      <ProductArtwork
        :name="props.favorite.product.name"
        :category-name="props.favorite.product.category_name"
        :category-id="props.favorite.product.category_id"
        :product-id="props.favorite.product_id"
        :cover-url="props.favorite.product.cover_url"
      />
      <span v-if="props.favorite.product.status !== 1" class="favorite-card__flag">已下架</span>
      <span
        v-else-if="props.favorite.product.stock <= 0"
        class="favorite-card__flag"
      >
        已售罄
      </span>
    </RouterLink>

    <div class="favorite-card__body">
      <div class="favorite-card__meta">
        <span>{{ props.favorite.product.category_name || '精选' }}</span>
        <span>收藏于 {{ formatDate(props.favorite.created_at, false) }}</span>
      </div>

      <RouterLink
        :to="{ name: 'product-detail', params: { id: props.favorite.product_id } }"
        class="favorite-card__title"
      >
        <h3>{{ props.favorite.product.name }}</h3>
      </RouterLink>

      <p class="favorite-card__desc">
        {{ props.favorite.product.description || '把喜欢的日常，带回生活里。' }}
      </p>

      <div class="favorite-card__footer">
        <div>
          <span class="favorite-card__price">{{ formatPrice(props.favorite.product.price) }}</span>
          <span class="favorite-card__sales">已售 {{ formatSales(props.favorite.product.sales) }}</span>
        </div>
        <button
          type="button"
          class="favorite-card__remove"
          :disabled="props.removing"
          :aria-label="`取消收藏 ${props.favorite.product.name}`"
          @click="$emit('remove', props.favorite)"
        >
          <AppIcon name="heart" :size="15" />
          {{ props.removing ? '处理中…' : '取消收藏' }}
        </button>
      </div>
    </div>
  </article>
</template>

<style scoped>
.favorite-card {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--line);
  border-radius: calc(var(--radius-lg) + 2px);
  background: var(--surface);
  transition:
    transform 0.35s ease,
    box-shadow 0.35s ease,
    border-color 0.35s ease;
}

.favorite-card:hover {
  transform: translateY(-4px);
  border-color: rgba(217, 72, 15, 0.2);
  box-shadow: var(--shadow-lg);
}

.favorite-card__media {
  position: relative;
  display: block;
  overflow: hidden;
  margin: 0.5rem 0.5rem 0;
}

.favorite-card__media :deep(.artwork) {
  border-radius: calc(var(--radius-lg) - 4px);
  transition: transform 0.6s cubic-bezier(0.22, 1, 0.36, 1);
}

.favorite-card:hover .favorite-card__media :deep(.artwork) {
  transform: scale(1.035);
}

.favorite-card__flag {
  position: absolute;
  top: 0.75rem;
  left: 0.75rem;
  padding: 0.28rem 0.58rem;
  border-radius: 999px;
  color: var(--paper);
  background: rgba(32, 28, 24, 0.78);
  font-size: 0.65rem;
  font-weight: 700;
  letter-spacing: 0.04em;
}

.favorite-card__body {
  display: flex;
  flex: 1;
  flex-direction: column;
  padding: 0.95rem 1.1rem 1.1rem;
}

.favorite-card__meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.7rem;
  color: var(--ink-3);
  font-size: 0.66rem;
  letter-spacing: 0.04em;
}

.favorite-card__meta span:last-child {
  flex-shrink: 0;
}

.favorite-card__title {
  margin-top: 0.42rem;
  color: var(--ink);
}

.favorite-card__title h3 {
  font-family: var(--font-display);
  font-size: 1.1rem;
  font-weight: 600;
  line-height: 1.35;
}

.favorite-card__title:hover {
  color: var(--accent);
}

.favorite-card__desc {
  display: -webkit-box;
  overflow: hidden;
  margin-top: 0.42rem;
  color: var(--ink-3);
  font-size: 0.78rem;
  line-height: 1.65;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.favorite-card__footer {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 0.65rem;
  margin-top: auto;
  padding-top: 0.9rem;
}

.favorite-card__price {
  display: block;
  color: var(--accent);
  font-size: 1rem;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}

.favorite-card__sales {
  display: block;
  margin-top: 0.22rem;
  color: var(--ink-3);
  font-size: 0.68rem;
}

.favorite-card__remove {
  display: inline-flex;
  align-items: center;
  gap: 0.32rem;
  flex-shrink: 0;
  padding: 0.38rem 0.62rem;
  border: 1px solid var(--line);
  border-radius: 999px;
  color: var(--ink-2);
  background: rgba(255, 253, 248, 0.65);
  font-family: inherit;
  font-size: 0.66rem;
  font-weight: 600;
  cursor: pointer;
  transition:
    border-color 0.2s ease,
    background 0.2s ease,
    color 0.2s ease;
}

.favorite-card__remove:hover:not(:disabled) {
  border-color: rgba(217, 72, 15, 0.35);
  color: var(--accent-deep);
}

.favorite-card__remove:disabled {
  opacity: 0.62;
  cursor: wait;
}

@media (max-width: 640px) {
  .favorite-card__body {
    padding: 0.9rem;
  }

  .favorite-card__title h3 {
    font-size: 1.02rem;
  }
}
</style>
