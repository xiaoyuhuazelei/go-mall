<script setup lang="ts">
/**
 * 我的收藏页：分页读取当前用户收藏，支持直接取消收藏。
 * 收藏列表不是商品快照，商品下架/改价后展示当前商品信息；软删除商品由后端过滤。
 */
import { ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { favoriteApi } from '@/api/favorites'
import { getErrorMessage } from '@/api/http'
import AppIcon from '@/components/AppIcon.vue'
import AppPagination from '@/components/AppPagination.vue'
import EmptyState from '@/components/EmptyState.vue'
import FavoriteCard from '@/components/FavoriteCard.vue'
import LoadingBlock from '@/components/LoadingBlock.vue'
import { useToastStore } from '@/stores/toast'
import type { FavoriteItem } from '@/types/api'

const PAGE_SIZE = 12

const route = useRoute()
const router = useRouter()
const toast = useToastStore()

const favorites = ref<FavoriteItem[]>([])
const total = ref(0)
const page = ref(1)
const loading = ref(true)
const error = ref('')
const removingId = ref<number | null>(null)
let requestSequence = 0

function queryString(value: unknown): string {
  if (typeof value === 'string') return value
  if (Array.isArray(value) && typeof value[0] === 'string') return value[0]
  return ''
}

function parsePage(): number {
  const value = Number(queryString(route.query.page))
  return Number.isInteger(value) && value > 0 ? value : 1
}

function pushPage(nextPage: number): void {
  const query: Record<string, string> = {}
  if (nextPage > 1) query.page = String(nextPage)
  void router.push({ name: 'favorites', query })
}

async function loadFavorites(): Promise<void> {
  const currentSequence = ++requestSequence
  page.value = parsePage()
  loading.value = true
  error.value = ''

  try {
    const result = await favoriteApi.list({ page: page.value, size: PAGE_SIZE })
    if (currentSequence !== requestSequence) return
    favorites.value = result.list
    total.value = result.total
  } catch (err) {
    if (currentSequence !== requestSequence) return
    favorites.value = []
    total.value = 0
    error.value = getErrorMessage(err)
  } finally {
    if (currentSequence === requestSequence) loading.value = false
  }
}

async function removeFavorite(favorite: FavoriteItem): Promise<void> {
  if (removingId.value !== null) return
  removingId.value = favorite.product_id
  try {
    await favoriteApi.remove(favorite.product_id)
    toast.success('已取消收藏')
    // 删除当前页最后一项时回退一页，避免停在空页。
    if (favorites.value.length === 1 && page.value > 1) {
      pushPage(page.value - 1)
    } else {
      await loadFavorites()
    }
  } catch (err) {
    toast.error(getErrorMessage(err))
  } finally {
    removingId.value = null
  }
}

// 分页写入 URL query，刷新/前进后退都能恢复当前页。
watch(
  () => route.query.page,
  () => {
    void loadFavorites()
  },
  { immediate: true },
)
</script>

<template>
  <div class="favorites-page page">
    <div class="container">
      <div class="page-head">
        <div>
          <span class="eyebrow">Your wishlist</span>
          <h1>我的收藏</h1>
          <p>把喜欢的先放在这里。价格与库存会随商品实时变化，下架商品也会保留，方便回来整理。</p>
        </div>
        <RouterLink :to="{ name: 'products' }" class="btn btn--ghost btn--sm">
          继续逛逛
          <AppIcon name="arrow-right" :size="15" />
        </RouterLink>
      </div>

      <div v-if="error" class="notice notice--error favorites-notice">
        <span>{{ error }}</span>
        <button type="button" class="btn btn--text" @click="loadFavorites">重新加载</button>
      </div>

      <div v-if="loading" class="favorites-loading surface">
        <LoadingBlock text="正在打开你的收藏夹…" />
      </div>

      <EmptyState
        v-else-if="favorites.length === 0"
        title="收藏夹还是空的"
        description="遇到喜欢的商品，点一下详情页里的心形按钮，它就会出现在这里。"
        icon="heart"
      >
        <RouterLink :to="{ name: 'products' }" class="btn btn--primary">
          去发现好物
          <AppIcon name="arrow-right" :size="16" />
        </RouterLink>
      </EmptyState>

      <template v-else>
        <div class="favorites-summary">
          <span>共 {{ total }} 件收藏</span>
          <span v-if="total > PAGE_SIZE">第 {{ page }} / {{ Math.ceil(total / PAGE_SIZE) }} 页</span>
        </div>

        <div class="favorites-grid">
          <FavoriteCard
            v-for="favorite in favorites"
            :key="favorite.id"
            :favorite="favorite"
            :removing="removingId === favorite.product_id"
            @remove="removeFavorite"
          />
        </div>

        <AppPagination :page="page" :total="total" :size="PAGE_SIZE" @change="pushPage" />
      </template>
    </div>
  </div>
</template>

<style scoped>
.favorites-notice {
  margin-bottom: 1rem;
}

.favorites-loading {
  min-height: 22rem;
}

.favorites-summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  margin-bottom: 0.85rem;
  color: var(--ink-3);
  font-size: 0.74rem;
}

.favorites-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 1rem;
}

@media (max-width: 1080px) {
  .favorites-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 640px) {
  .favorites-grid {
    grid-template-columns: 1fr;
  }
}
</style>
