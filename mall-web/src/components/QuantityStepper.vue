<script setup lang="ts">
/**
 * 数量步进器：支持按钮、键盘输入，并把值限制在 [min, max]。
 * 受控组件：输入时同时发出 update:modelValue 与 change，由父组件决定是否落库。
 */
import AppIcon from './AppIcon.vue'

const props = withDefaults(
  defineProps<{
    modelValue: number
    min?: number
    max?: number
    disabled?: boolean
    size?: 'sm' | 'md'
  }>(),
  {
    min: 1,
    max: 99,
    disabled: false,
    size: 'md',
  },
)

const emit = defineEmits<{
  (event: 'update:modelValue', value: number): void
  (event: 'change', value: number): void
}>()

function normalize(value: number): number {
  if (!Number.isFinite(value)) return props.min
  return Math.min(props.max, Math.max(props.min, Math.round(value)))
}

function setValue(next: number): void {
  if (props.disabled) return
  const value = normalize(next)
  if (value === props.modelValue) return
  emit('update:modelValue', value)
  emit('change', value)
}

function onInput(event: Event): void {
  const target = event.target as HTMLInputElement
  const value = normalize(Number(target.value))
  target.value = String(value)
  setValue(value)
}
</script>

<template>
  <div
    class="stepper"
    :class="[`stepper--${props.size}`, { 'is-disabled': props.disabled }]"
  >
    <button
      type="button"
      class="stepper__button"
      :disabled="props.disabled || props.modelValue <= props.min"
      aria-label="减少数量"
      @click="setValue(props.modelValue - 1)"
    >
      <AppIcon name="minus" :size="14" />
    </button>
    <input
      class="stepper__input"
      type="number"
      min="1"
      :max="props.max"
      :value="props.modelValue"
      :disabled="props.disabled"
      inputmode="numeric"
      aria-label="商品数量"
      @change="onInput"
    />
    <button
      type="button"
      class="stepper__button"
      :disabled="props.disabled || props.modelValue >= props.max"
      aria-label="增加数量"
      @click="setValue(props.modelValue + 1)"
    >
      <AppIcon name="plus" :size="14" />
    </button>
  </div>
</template>

<style scoped>
.stepper {
  display: inline-flex;
  align-items: center;
  height: 2.7rem;
  border: 1px solid var(--line-strong);
  border-radius: 999px;
  background: var(--surface);
  overflow: hidden;
}

.stepper--sm {
  height: 2.25rem;
}

.stepper__button {
  width: 2.5rem;
  height: 100%;
  display: grid;
  place-items: center;
  border: 0;
  background: transparent;
  color: var(--ink);
  transition: background 0.2s ease;
}

.stepper--sm .stepper__button {
  width: 2rem;
}

.stepper__button:hover:not(:disabled) {
  background: var(--accent-soft);
  color: var(--accent-deep);
}

.stepper__button:disabled {
  opacity: 0.32;
  cursor: not-allowed;
}

.stepper__input {
  width: 2.5rem;
  height: 100%;
  border: 0;
  outline: none;
  background: transparent;
  color: var(--ink);
  text-align: center;
  font-size: 0.85rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  appearance: textfield;
  -moz-appearance: textfield;
}

.stepper__input::-webkit-inner-spin-button,
.stepper__input::-webkit-outer-spin-button {
  appearance: none;
  margin: 0;
}

.stepper--sm .stepper__input {
  width: 2rem;
}

.stepper.is-disabled {
  opacity: 0.55;
}
</style>
