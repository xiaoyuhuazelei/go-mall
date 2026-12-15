/**
 * 全局轻提示队列。页面只负责 push，ToastHost 统一渲染并在 3.4 秒后移除。
 */
import { ref } from 'vue'
import { defineStore } from 'pinia'

export type ToastType = 'success' | 'error' | 'info'

export interface ToastItem {
  id: number
  type: ToastType
  message: string
}

export const useToastStore = defineStore('toast', () => {
  const items = ref<ToastItem[]>([])
  let sequence = 0

  function remove(id: number): void {
    items.value = items.value.filter((item) => item.id !== id)
  }

  function push(message: string, type: ToastType = 'info'): void {
    sequence += 1
    const id = sequence
    items.value.push({ id, type, message })
    window.setTimeout(() => remove(id), 3400)
  }

  function success(message: string): void {
    push(message, 'success')
  }

  function error(message: string): void {
    push(message, 'error')
  }

  function info(message: string): void {
    push(message, 'info')
  }

  return { items, push, success, error, info, remove }
})
