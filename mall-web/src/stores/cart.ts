/**
 * 购物车状态。
 *
 * - items 是后端购物车列表；selectedIds / selected* 是页面本地的勾选状态；
 * - loaded 表示是否完成首次加载，首次加载默认勾选全部可售商品；
 * - pendingLoad 合并并发加载，generation 防止退出/切换账号后旧请求回写；
 * - 写操作成功后同步本地数据，失败由调用方提示并按需重新加载。
 */
import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { cartApi } from '@/api/cart'
import { getErrorMessage } from '@/api/http'
import type { CartItem } from '@/types/api'
import { getStoredToken } from '@/utils/session'
import { parsePrice } from '@/utils/format'

export const useCartStore = defineStore('cart', () => {
  const items = ref<CartItem[]>([])
  const selectedIds = ref<number[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  const error = ref('')

  let generation = 0
  let pendingLoad: Promise<void> | null = null

  const count = computed(() => items.value.reduce((total, item) => total + item.quantity, 0))
  const availableItems = computed(() => items.value.filter((item) => item.available))
  const selectedItems = computed(() =>
    items.value.filter((item) => item.available && selectedIds.value.includes(item.id)),
  )
  const selectedCount = computed(() =>
    selectedItems.value.reduce((total, item) => total + item.quantity, 0),
  )
  const selectedTotal = computed(() =>
    selectedItems.value.reduce((total, item) => total + parsePrice(item.amount), 0),
  )
  const allSelected = computed(
    () =>
      availableItems.value.length > 0 &&
      availableItems.value.every((item) => selectedIds.value.includes(item.id)),
  )

  function reset(): void {
    generation += 1
    items.value = []
    selectedIds.value = []
    loading.value = false
    loaded.value = false
    error.value = ''
    pendingLoad = null
  }

  function addItem(item: CartItem): void {
    const index = items.value.findIndex((current) => current.id === item.id)
    if (index >= 0) {
      items.value[index] = item
    } else {
      items.value.push(item)
    }
  }

  /**
   * 拉取购物车。
   * force=false 时优先用缓存；force=true 用于下单/改数量后强制同步服务端状态。
   * 首次加载会全选可售商品，后续刷新只保留仍然可售的已勾选项。
   */
  async function load(force = false): Promise<void> {
    if (!getStoredToken()) {
      reset()
      return
    }
    if (!force && loaded.value) return
    if (pendingLoad) return pendingLoad

    const currentGeneration = generation
    const firstLoad = !loaded.value
    loading.value = true
    error.value = ''

    const task = (async () => {
      try {
        const list = await cartApi.list()
        if (currentGeneration !== generation || !getStoredToken()) return

        items.value = list
        const available = list.filter((item) => item.available)
        if (firstLoad) {
          selectedIds.value = available.map((item) => item.id)
        } else {
          const existing = new Set(selectedIds.value)
          selectedIds.value = available
            .filter((item) => existing.has(item.id))
            .map((item) => item.id)
        }
        loaded.value = true
      } catch (err) {
        if (currentGeneration === generation) {
          error.value = getErrorMessage(err)
        }
      } finally {
        if (currentGeneration === generation) {
          loading.value = false
          pendingLoad = null
        }
      }
    })()

    pendingLoad = task
    return task
  }

  /** 加入购物车；按 SKU 维度累加，购物车尚未加载时先拉全量。 */
  async function add(skuId: number, quantity: number): Promise<CartItem> {
    const currentGeneration = generation
    const item = await cartApi.add(skuId, quantity)
    if (currentGeneration !== generation || !getStoredToken()) return item

    if (loaded.value) {
      addItem(item)
    } else {
      await load(true)
    }
    if (!selectedIds.value.includes(item.id)) {
      selectedIds.value.push(item.id)
    }
    return item
  }

  /** 更新数量后重算小计和可售状态；数量超出库存时自动取消勾选。 */
  async function updateQuantity(id: number, quantity: number): Promise<void> {
    const currentGeneration = generation
    await cartApi.updateQuantity(id, quantity)
    if (currentGeneration !== generation) return

    const item = items.value.find((entry) => entry.id === id)
    if (!item) return
    item.quantity = quantity
    item.amount = (parsePrice(item.price) * quantity).toFixed(2)
    item.available = item.status === 1 && item.sku_status === 1 && item.stock >= quantity
    if (!item.available) {
      selectedIds.value = selectedIds.value.filter((selectedId) => selectedId !== id)
    }
  }

  async function remove(id: number): Promise<void> {
    const currentGeneration = generation
    await cartApi.remove(id)
    if (currentGeneration !== generation) return

    items.value = items.value.filter((item) => item.id !== id)
    selectedIds.value = selectedIds.value.filter((selectedId) => selectedId !== id)
  }

  async function clear(): Promise<void> {
    const currentGeneration = generation
    await cartApi.clear()
    if (currentGeneration !== generation) return

    items.value = []
    selectedIds.value = []
  }

  /** 单个商品勾选/取消；下架或库存为 0 的商品不能勾选。 */
  function toggle(id: number): void {
    const item = items.value.find((entry) => entry.id === id)
    if (!item || !item.available) return
    if (selectedIds.value.includes(id)) {
      selectedIds.value = selectedIds.value.filter((selectedId) => selectedId !== id)
    } else {
      selectedIds.value.push(id)
    }
  }

  function toggleAll(selected: boolean): void {
    if (selected) {
      selectedIds.value = availableItems.value.map((item) => item.id)
    } else {
      selectedIds.value = []
    }
  }

  /** 立即购买时只保留指定商品的勾选状态。 */
  function selectOnly(ids: number[]): void {
    const valid = new Set(
      items.value.filter((item) => item.available && ids.includes(item.id)).map((item) => item.id),
    )
    selectedIds.value = [...valid]
  }

  return {
    items,
    selectedIds,
    loading,
    loaded,
    error,
    count,
    availableItems,
    selectedItems,
    selectedCount,
    selectedTotal,
    allSelected,
    load,
    add,
    updateQuantity,
    remove,
    clear,
    toggle,
    toggleAll,
    selectOnly,
    reset,
  }
})
