<script setup lang="ts">
/**
 * 商品卡片：商品列表、首页推荐与详情页相关推荐共用。
 * 所有内容来自 Product DTO，缺封面时由 ProductArtwork 兜底。
 */
import type { Product } from '@/types/api'
import { formatPrice } from '@/utils/format'
import AppIcon from './AppIcon.vue'
import ProductArtwork from './ProductArtwork.vue'

const props = defineProps<{
  product: Product
}>()
</script>

<template>
  <article class="product-card">
    <RouterLink
      :to="{ name: 'product-detail', params: { id: props.product.id } }"
      class="product-card__media"
      :aria-label="`查看 ${props.product.name}`"
    >
      <ProductArtwork
        :name="props.product.name"
        :category-name="props.product.category_name"
        :category-id="props.product.category_id"
        :product-id="props.product.id"
        :cover-url="props.product.cover_url"
      />
    </RouterLink>

    <div class="product-card__body">
      <div class="product-card__meta">
        <span>{{ props.product.category_name || '精选' }}</span>
        <span v-if="props.product.stock <= 0" class="product-card__flag">已售罄</span>
        <span v-else-if="props.product.stock <= 10" class="product-card__flag product-card__flag--low">
          仅剩 {{ props.product.stock }} 件
        </span>
      </div>

      <RouterLink
        :to="{ name: 'product-detail', params: { id: props.product.id } }"
        class="product-card__title"
      >
        <h3>{{ props.product.name }}</h3>
      </RouterLink>

      <p class="product-card__desc">
        {{ props.product.description || '把喜欢的日常，带回生活里。' }}
      </p>

      <div class="product-card__footer">
        <div>
          <span class="product-card__price">{{ formatPrice(props.product.price) }}</span>
          <span class="product-card__sales">已售 {{ props.product.sales }}</span>
        </div>
        <RouterLink
          :to="{ name: 'product-detail', params: { id: props.product.id } }"
          class="product-card__arrow"
          :aria-label="`查看 ${props.product.name} 详情`"
        >
          <AppIcon name="arrow-right" :size="18" />
        </RouterLink>
      </div>
    </div>
  </article>
</template>

<style scoped>
.product-card {
  display: flex;
  flex-direction: column;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: calc(var(--radius-lg) + 2px);
  overflow: hidden;
  transition:
    transform 0.35s ease,
    box-shadow 0.35s ease,
    border-color 0.35s ease;
}

.product-card:hover {
  transform: translateY(-5px);
  border-color: rgba(217, 72, 15, 0.2);
  box-shadow: var(--shadow-lg);
}

.product-card__media {
  display: block;
  overflow: hidden;
  margin: 0.5rem 0.5rem 0;
}

.product-card__media :deep(.artwork) {
  border-radius: calc(var(--radius-lg) - 4px);
  transition: transform 0.6s cubic-bezier(0.22, 1, 0.36, 1);
}

.product-card:hover .product-card__media :deep(.artwork) {
  transform: scale(1.035);
}

.product-card__body {
  display: flex;
  flex: 1;
  flex-direction: column;
  padding: 1.05rem 1.15rem 1.15rem;
}

.product-card__meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  color: var(--ink-3);
  font-size: 0.72rem;
  letter-spacing: 0.08em;
}

.product-card__flag {
  color: var(--ink-3);
  letter-spacing: 0;
}

.product-card__flag--low {
  color: var(--accent);
}

.product-card__title {
  margin-top: 0.45rem;
  color: var(--ink);
}

.product-card__title h3 {
  font-family: var(--font-display);
  font-size: 1.15rem;
  line-height: 1.35;
  font-weight: 600;
}

.product-card__title:hover {
  color: var(--accent);
}

.product-card__desc {
  margin-top: 0.45rem;
  color: var(--ink-3);
  font-size: 0.8rem;
  line-height: 1.65;
  display: -webkit-box;
  overflow: hidden;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
}

.product-card__footer {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 0.75rem;
  margin-top: auto;
  padding-top: 1rem;
}

.product-card__price {
  display: block;
  color: var(--accent);
  font-size: 1.05rem;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}

.product-card__sales {
  display: block;
  margin-top: 0.25rem;
  color: var(--ink-3);
  font-size: 0.7rem;
}

.product-card__arrow {
  width: 2.25rem;
  height: 2.25rem;
  display: grid;
  place-items: center;
  flex-shrink: 0;
  border-radius: 50%;
  color: var(--ink);
  background: var(--bg-soft);
  transition:
    background 0.25s ease,
    color 0.25s ease,
    transform 0.25s ease;
}

.product-card__arrow:hover {
  background: var(--ink);
  color: var(--paper);
  transform: translateX(2px);
}

@media (max-width: 640px) {
  .product-card__body {
    padding: 0.95rem;
  }

  .product-card__title h3 {
    font-size: 1.05rem;
  }
}
</style>
