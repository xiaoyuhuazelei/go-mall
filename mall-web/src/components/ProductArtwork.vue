<script setup lang="ts">
/**
 * 商品封面：有 coverUrl 时展示真实图片，加载失败或为空时改为自绘占位图。
 * 占位图的色调由分类/商品 id 决定，保证同一商品在列表、购物车、订单里视觉一致。
 */
import { computed, ref, watch } from 'vue'
import { firstChar } from '@/utils/format'

type ArtworkRatio = 'landscape' | 'square' | 'wide'

const props = withDefaults(
  defineProps<{
    name: string
    categoryName?: string
    categoryId?: number
    productId?: number
    coverUrl?: string
    ratio?: ArtworkRatio
  }>(),
  {
    categoryName: '',
    categoryId: 0,
    productId: 0,
    coverUrl: '',
    ratio: 'landscape',
  },
)

const imageFailed = ref(false)

// 同一组件复用到不同商品时，重新给新的 coverUrl 一次加载机会。
watch(
  () => props.coverUrl,
  () => {
    imageFailed.value = false
  },
)

const showImage = computed(() => Boolean(props.coverUrl) && !imageFailed.value)
const tone = computed(() => Math.abs(props.categoryId || props.productId || 0) % 5)
const initial = computed(() => firstChar(props.name))
const label = computed(() => props.categoryName || '精选')
const serial = computed(() =>
  String(props.productId || props.categoryId || 1).padStart(2, '0'),
)
</script>

<template>
  <div
    class="artwork"
    :class="[`artwork--tone-${tone}`, `artwork--${props.ratio}`]"
    role="img"
    :aria-label="`${props.name} 商品图`"
  >
    <img
      v-if="showImage"
      :src="props.coverUrl"
      alt=""
      aria-hidden="true"
      loading="lazy"
      class="artwork__image"
      @error="imageFailed = true"
    />
    <template v-else>
      <span class="artwork__label">{{ label }}</span>
      <span class="artwork__monogram">{{ initial }}</span>
      <span class="artwork__index">N°{{ serial }}</span>
    </template>
  </div>
</template>

<style scoped>
.artwork {
  position: relative;
  overflow: hidden;
  width: 100%;
  border-radius: var(--radius-lg);
  isolation: isolate;
  color: #6b2d1c;
}

.artwork--landscape {
  aspect-ratio: 4 / 3;
}

.artwork--square {
  aspect-ratio: 1 / 1;
}

.artwork--wide {
  aspect-ratio: 16 / 10;
}

.artwork--tone-0 {
  background:
    radial-gradient(circle at 18% 22%, rgba(255, 255, 255, 0.55), transparent 28%),
    linear-gradient(135deg, #f8dccb 0%, #eeab86 100%);
  color: #7a3217;
}

.artwork--tone-1 {
  background:
    radial-gradient(circle at 78% 15%, rgba(255, 255, 255, 0.42), transparent 25%),
    linear-gradient(135deg, #dbe6d4 0%, #9fb99b 100%);
  color: #24503d;
}

.artwork--tone-2 {
  background:
    radial-gradient(circle at 18% 18%, rgba(255, 255, 255, 0.5), transparent 28%),
    linear-gradient(135deg, #dce8ee 0%, #9ebacb 100%);
  color: #254252;
}

.artwork--tone-3 {
  background:
    radial-gradient(circle at 75% 20%, rgba(255, 255, 255, 0.45), transparent 25%),
    linear-gradient(135deg, #f1dcd7 0%, #d9a69f 100%);
  color: #6e302c;
}

.artwork--tone-4 {
  background:
    radial-gradient(circle at 20% 20%, rgba(255, 255, 255, 0.52), transparent 28%),
    linear-gradient(135deg, #f7ecc4 0%, #e8c778 100%);
  color: #6d4b15;
}

.artwork::before,
.artwork::after {
  content: '';
  position: absolute;
  border-radius: 50%;
  pointer-events: none;
}

.artwork::before {
  width: 58%;
  aspect-ratio: 1;
  right: -18%;
  top: -26%;
  border: 1px solid currentColor;
  opacity: 0.18;
}

.artwork::after {
  width: 28%;
  aspect-ratio: 1;
  left: 9%;
  bottom: -12%;
  border: 1px solid currentColor;
  opacity: 0.14;
}

.artwork__label {
  position: absolute;
  z-index: 2;
  top: 1rem;
  left: 1rem;
  border: 1px solid rgba(255, 255, 255, 0.6);
  background: rgba(255, 252, 244, 0.25);
  backdrop-filter: blur(8px);
  border-radius: 999px;
  padding: 0.32rem 0.72rem;
  font-size: 0.72rem;
  font-weight: 600;
  letter-spacing: 0.08em;
}

.artwork__monogram {
  position: absolute;
  z-index: 1;
  right: 0.04em;
  bottom: -0.2em;
  font-family: var(--font-display);
  font-size: clamp(7rem, 19vw, 12rem);
  font-weight: 600;
  line-height: 0.8;
  opacity: 0.17;
  user-select: none;
}

.artwork__index {
  position: absolute;
  z-index: 2;
  left: 1.05rem;
  bottom: 1rem;
  font-size: 0.68rem;
  letter-spacing: 0.16em;
  opacity: 0.7;
}

.artwork__image {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}

@media (max-width: 640px) {
  .artwork__label {
    top: 0.78rem;
    left: 0.78rem;
  }

  .artwork__index {
    left: 0.82rem;
    bottom: 0.75rem;
  }
}
</style>
