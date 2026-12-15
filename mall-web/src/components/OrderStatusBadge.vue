<script setup lang="ts">
/**
 * 订单状态徽标：文案优先使用后端 status_text，颜色由状态枚举统一映射。
 */
import { computed } from 'vue'
import type { OrderStatus } from '@/types/api'
import { orderTone } from '@/utils/format'

const props = defineProps<{
  status: OrderStatus
  text: string
}>()

// 后端正常会返回 status_text；缺失时按枚举兜底，避免把待支付误显示成已取消。
const fallbackText: Record<OrderStatus, string> = {
  0: '待支付',
  1: '已支付',
  2: '已取消',
  3: '已发货',
  4: '已完成',
}
const label = computed(() => props.text || fallbackText[props.status] || '未知状态')
</script>

<template>
  <span class="status-badge" :class="`status-badge--${orderTone(props.status)}`">
    {{ label }}
  </span>
</template>

<style scoped>
.status-badge {
  display: inline-flex;
  align-items: center;
  padding: 0.34rem 0.7rem;
  border-radius: 999px;
  font-size: 0.72rem;
  font-weight: 700;
  letter-spacing: 0.03em;
  white-space: nowrap;
}

.status-badge--pending {
  color: #a15b10;
  background: #fbebc8;
}

.status-badge--paid {
  color: #22614b;
  background: #dceee2;
}

.status-badge--canceled {
  color: #766b61;
  background: #ece7df;
}

.status-badge--shipped {
  color: #1f4f8a;
  background: #dbe8fb;
}

.status-badge--completed {
  color: #4b3a86;
  background: #e7e0f8;
}
</style>
