<script setup lang="ts">
/**
 * 收货地址管理页：列表、新增、编辑、删除、设为默认。
 * 所属用户校验、默认地址切换与地址上限以后端为准；前端只做即时反馈。
 */
import { computed, onMounted, reactive, ref } from 'vue'
import { getErrorMessage } from '@/api/http'
import { addressApi } from '@/api/addresses'
import AppIcon from '@/components/AppIcon.vue'
import EmptyState from '@/components/EmptyState.vue'
import LoadingBlock from '@/components/LoadingBlock.vue'
import { useToastStore } from '@/stores/toast'
import type { Address, AddressPayload } from '@/types/api'

const toast = useToastStore()

const addresses = ref<Address[]>([])
const loading = ref(true)
const error = ref('')
const formOpen = ref(false)
const editingId = ref<number | null>(null)
const saving = ref(false)
const formError = ref('')
const deletingId = ref<number | null>(null)
const defaultingId = ref<number | null>(null)

const form = reactive<AddressPayload>({
  receiver_name: '',
  receiver_phone: '',
  province: '',
  city: '',
  district: '',
  detail: '',
  is_default: false,
})

const formTitle = computed(() => (editingId.value === null ? '新增地址' : '编辑地址'))
const editingIsDefault = computed(
  () =>
    editingId.value !== null &&
    Boolean(addresses.value.find((item) => item.id === editingId.value)?.is_default),
)

function fullAddress(address: Address): string {
  return `${address.province}${address.city}${address.district}${address.detail}`
}

async function loadAddresses(): Promise<void> {
  loading.value = true
  error.value = ''
  try {
    addresses.value = await addressApi.list()
  } catch (err) {
    error.value = getErrorMessage(err)
    addresses.value = []
  } finally {
    loading.value = false
  }
}

function resetForm(): void {
  form.receiver_name = ''
  form.receiver_phone = ''
  form.province = ''
  form.city = ''
  form.district = ''
  form.detail = ''
  form.is_default = false
  formError.value = ''
}

function openCreate(): void {
  editingId.value = null
  resetForm()
  formOpen.value = true
}

function openEdit(address: Address): void {
  editingId.value = address.id
  form.receiver_name = address.receiver_name
  form.receiver_phone = address.receiver_phone
  form.province = address.province
  form.city = address.city
  form.district = address.district
  form.detail = address.detail
  // 默认地址的编辑默认不勾选：后端会保留其默认身份，避免误以为取消勾选能取消默认。
  form.is_default = false
  formError.value = ''
  formOpen.value = true
}

function closeForm(): void {
  formOpen.value = false
  editingId.value = null
  formError.value = ''
}

// 前端只做即时反馈，字段上限与手机号格式以后端校验为准。
function validateForm(): string {
  if (!form.receiver_name.trim()) return '请填写收货人姓名'
  if (form.receiver_name.trim().length > 32) return '收货人姓名不能超过 32 个字符'
  if (!/^1\d{10}$/.test(form.receiver_phone.trim())) return '请填写 11 位手机号码'
  if (!form.detail.trim()) return '请填写详细地址'
  if (form.detail.trim().length > 200) return '详细地址不能超过 200 个字符'
  if (form.province.length > 32 || form.city.length > 32 || form.district.length > 32) {
    return '省市区不能超过 32 个字符'
  }
  return ''
}

async function submitForm(): Promise<void> {
  const message = validateForm()
  if (message) {
    formError.value = message
    return
  }

  const payload: AddressPayload = {
    receiver_name: form.receiver_name.trim(),
    receiver_phone: form.receiver_phone.trim(),
    province: form.province.trim(),
    city: form.city.trim(),
    district: form.district.trim(),
    detail: form.detail.trim(),
    is_default: form.is_default,
  }

  saving.value = true
  formError.value = ''
  try {
    if (editingId.value === null) {
      await addressApi.create(payload)
      toast.success('地址已添加')
    } else {
      await addressApi.update(editingId.value, payload)
      toast.success('地址已更新')
    }
    closeForm()
    await loadAddresses()
  } catch (err) {
    formError.value = getErrorMessage(err)
    toast.error(formError.value)
  } finally {
    saving.value = false
  }
}

async function makeDefault(address: Address): Promise<void> {
  defaultingId.value = address.id
  try {
    await addressApi.setDefault(address.id)
    toast.success('已设为默认地址')
    await loadAddresses()
  } catch (err) {
    toast.error(getErrorMessage(err))
  } finally {
    defaultingId.value = null
  }
}

async function removeAddress(address: Address): Promise<void> {
  if (!window.confirm(`确认删除「${address.receiver_name}」的这条地址吗？已下单的订单不受影响。`)) {
    return
  }
  deletingId.value = address.id
  try {
    await addressApi.remove(address.id)
    toast.success('地址已删除')
    if (editingId.value === address.id) closeForm()
    await loadAddresses()
  } catch (err) {
    toast.error(getErrorMessage(err))
  } finally {
    deletingId.value = null
  }
}

onMounted(() => {
  void loadAddresses()
})
</script>

<template>
  <div class="addresses-page page">
    <div class="container">
      <div class="page-head">
        <div>
          <span class="eyebrow">Addresses</span>
          <h1>收货地址</h1>
          <p>保存常用地址，下单时直接选择，不必每次重新填写。</p>
        </div>
        <RouterLink :to="{ name: 'account' }" class="btn btn--ghost btn--sm">
          <AppIcon name="arrow-left" :size="15" />
          返回个人中心
        </RouterLink>
      </div>

      <div class="address-toolbar">
        <button type="button" class="btn btn--primary btn--sm" @click="openCreate">
          <AppIcon name="plus" :size="15" />
          新增地址
        </button>
        <span v-if="!loading" class="address-count">{{ addresses.length }} / 20</span>
      </div>

      <div v-if="error" class="notice notice--error address-notice">
        <span>{{ error }}</span>
        <button type="button" class="btn btn--text" @click="loadAddresses">重新加载</button>
      </div>

      <!-- 新增/编辑表单：编辑默认地址时后端保留默认身份 -->
      <form v-if="formOpen" class="address-form surface" novalidate @submit.prevent="submitForm">
        <div class="address-form__head">
          <div>
            <span class="eyebrow">{{ editingId === null ? 'New address' : 'Edit address' }}</span>
            <h2>{{ formTitle }}</h2>
          </div>
          <button type="button" class="btn btn--ghost btn--sm" @click="closeForm">
            <AppIcon name="close" :size="15" />
            关闭
          </button>
        </div>

        <div class="address-form__grid">
          <div class="field">
            <label class="field__label" for="address-name">收货人</label>
            <input
              id="address-name"
              v-model="form.receiver_name"
              class="input"
              type="text"
              maxlength="32"
              autocomplete="name"
              placeholder="怎么称呼你"
            />
          </div>
          <div class="field">
            <label class="field__label" for="address-phone">手机号码</label>
            <input
              id="address-phone"
              v-model="form.receiver_phone"
              class="input"
              type="tel"
              maxlength="11"
              inputmode="numeric"
              autocomplete="tel"
              placeholder="11 位手机号码"
            />
          </div>
        </div>

        <div class="address-form__grid address-form__grid--three">
          <div class="field">
            <label class="field__label" for="address-province">省</label>
            <input
              id="address-province"
              v-model="form.province"
              class="input"
              type="text"
              maxlength="32"
              autocomplete="address-level1"
              placeholder="选填"
            />
          </div>
          <div class="field">
            <label class="field__label" for="address-city">市</label>
            <input
              id="address-city"
              v-model="form.city"
              class="input"
              type="text"
              maxlength="32"
              autocomplete="address-level2"
              placeholder="选填"
            />
          </div>
          <div class="field">
            <label class="field__label" for="address-district">区/县</label>
            <input
              id="address-district"
              v-model="form.district"
              class="input"
              type="text"
              maxlength="32"
              autocomplete="address-level3"
              placeholder="选填"
            />
          </div>
        </div>

        <div class="field">
          <label class="field__label" for="address-detail">详细地址</label>
          <textarea
            id="address-detail"
            v-model="form.detail"
            class="textarea"
            maxlength="200"
            autocomplete="street-address"
            placeholder="街道、门牌号等"
          ></textarea>
        </div>

        <label class="address-check">
          <input v-model="form.is_default" type="checkbox" />
          <span>设为默认地址</span>
        </label>
        <p v-if="editingIsDefault" class="address-form__hint">
          这是当前默认地址：不勾选也会继续保留默认身份；需要更换默认时，请在列表中把另一条设为默认。
        </p>

        <p v-if="formError" class="notice notice--error address-form__error">{{ formError }}</p>

        <div class="address-form__actions">
          <button type="button" class="btn btn--ghost btn--sm" @click="closeForm">取消</button>
          <button type="submit" class="btn btn--primary btn--sm" :disabled="saving">
            {{ saving ? '保存中…' : editingId === null ? '添加地址' : '保存修改' }}
          </button>
        </div>
      </form>

      <div v-if="loading" class="addresses-loading surface">
        <LoadingBlock text="正在整理你的收货地址…" />
      </div>

      <EmptyState
        v-else-if="addresses.length === 0"
        title="还没有收货地址"
        description="添加一条常用地址，下次下单直接选择。"
        icon="user"
      >
        <button type="button" class="btn btn--primary" @click="openCreate">
          <AppIcon name="plus" :size="16" />
          新增地址
        </button>
      </EmptyState>

      <div v-else class="address-list">
        <article v-for="address in addresses" :key="address.id" class="address-card surface">
          <div class="address-card__head">
            <div class="address-card__person">
              <strong>{{ address.receiver_name }}</strong>
              <span>{{ address.receiver_phone }}</span>
            </div>
            <span v-if="address.is_default" class="address-badge">默认</span>
          </div>
          <p class="address-card__text">{{ fullAddress(address) }}</p>
          <div class="address-card__actions">
            <button
              v-if="!address.is_default"
              type="button"
              class="btn btn--text btn--sm"
              :disabled="defaultingId === address.id"
              @click="makeDefault(address)"
            >
              {{ defaultingId === address.id ? '设置中…' : '设为默认' }}
            </button>
            <button type="button" class="btn btn--text btn--sm" @click="openEdit(address)">编辑</button>
            <button
              type="button"
              class="btn btn--text btn--sm address-card__delete"
              :disabled="deletingId === address.id"
              @click="removeAddress(address)"
            >
              {{ deletingId === address.id ? '删除中…' : '删除' }}
            </button>
          </div>
        </article>
      </div>
    </div>
  </div>
</template>

<style scoped>
.address-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  margin-bottom: 1rem;
}

.address-count {
  color: var(--ink-3);
  font-size: 0.74rem;
  font-variant-numeric: tabular-nums;
}

.address-notice {
  margin-bottom: 1rem;
}

.address-form {
  display: grid;
  gap: 1rem;
  padding: 1.4rem;
  margin-bottom: 1.2rem;
}

.address-form__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 1rem;
}

.address-form__head h2 {
  margin-top: 0.3rem;
  font-family: var(--font-display);
  font-size: 1.5rem;
  font-weight: 600;
}

.address-form__grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 1rem;
}

.address-form__grid--three {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.address-check {
  display: inline-flex;
  align-items: center;
  gap: 0.5rem;
  color: var(--ink-2);
  font-size: 0.78rem;
  cursor: pointer;
}

.address-check input {
  accent-color: var(--accent);
}

.address-form__hint {
  color: var(--ink-3);
  font-size: 0.69rem;
  line-height: 1.6;
}

.address-form__error {
  margin: 0;
}

.address-form__actions {
  display: flex;
  justify-content: flex-end;
  gap: 0.6rem;
}

.addresses-loading {
  min-height: 14rem;
}

.address-list {
  display: grid;
  gap: 0.9rem;
}

.address-card {
  display: grid;
  gap: 0.75rem;
  padding: 1.15rem 1.3rem;
}

.address-card__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
}

.address-card__person {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 0.6rem;
}

.address-card__person strong {
  font-family: var(--font-display);
  font-size: 1.02rem;
}

.address-card__person span {
  color: var(--ink-3);
  font-size: 0.76rem;
  font-variant-numeric: tabular-nums;
}

.address-badge {
  padding: 0.14rem 0.55rem;
  border: 1px solid rgba(196, 74, 51, 0.32);
  border-radius: 999px;
  color: var(--accent);
  font-size: 0.66rem;
  white-space: nowrap;
}

.address-card__text {
  color: var(--ink-2);
  font-size: 0.8rem;
  line-height: 1.7;
  overflow-wrap: anywhere;
}

.address-card__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 0.35rem;
  padding-top: 0.55rem;
  border-top: 1px solid var(--line);
}

.address-card__delete {
  color: #b04a3d;
}

@media (max-width: 720px) {
  .address-form__grid,
  .address-form__grid--three {
    grid-template-columns: 1fr;
  }

  .address-form {
    padding: 1.1rem;
  }
}
</style>
