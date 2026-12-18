<script setup lang="ts">
/**
 * 确认订单页：回填收货草稿、校验表单、提交订单。
 * 提交前带 Idempotency-Key；库存/下架等业务失败后刷新购物车并剔除不可结算商品。
 * 收货信息只用于本次订单，草稿存 sessionStorage，不写入用户资料。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ApiError, getErrorMessage } from '@/api/http'
import { orderApi } from '@/api/orders'
import { addressApi } from '@/api/addresses'
import { couponApi } from '@/api/coupons'
import AppIcon from '@/components/AppIcon.vue'
import EmptyState from '@/components/EmptyState.vue'
import LoadingBlock from '@/components/LoadingBlock.vue'
import ProductArtwork from '@/components/ProductArtwork.vue'
import { loadCheckoutDraft, saveCheckoutDraft } from '@/utils/checkoutDraft'
import { clearIdempotencyKey, getOrCreateIdempotencyKey } from '@/utils/idempotency'
import { useCartStore } from '@/stores/cart'
import { useToastStore } from '@/stores/toast'
import type { Address, CartItem, CreateOrderPayload, MyCoupon } from '@/types/api'
import { formatPrice } from '@/utils/format'

const route = useRoute()
const router = useRouter()
const cart = useCartStore()
const toast = useToastStore()

const initializing = ref(true)
const loadError = ref('')
const submitError = ref('')
const submitting = ref(false)
// 结算商品来自路由 query（购物车勾选或立即购买），只在准备阶段解析一次。
const checkoutIds = ref<number[]>([])
const items = ref<CartItem[]>([])
const idempotencyKey = ref(getOrCreateIdempotencyKey())

const receiver = reactive(loadCheckoutDraft())
const remark = ref('')

// 地址簿：选中某条地址时用 address_id 下单；选「手动填写」时回落原来的表单校验。
const addresses = ref<Address[]>([])
const selectedAddressId = ref(0)
const chosenAddress = computed(
  () => addresses.value.find((item) => item.id === selectedAddressId.value) || null,
)

// 当前用户可用的优惠券（后端已按 state=available 过滤）；不默认选券，避免改变应付金额。
const coupons = ref<MyCoupon[]>([])
const selectedCouponId = ref(0)
const couponLoading = ref(false)
const couponError = ref('')

const fieldErrors = reactive({
  receiver_name: '',
  receiver_phone: '',
  receiver_address: '',
})

const selectedCount = computed(() => items.value.reduce((total, item) => total + item.quantity, 0))
const totalAmount = computed(() =>
  items.value.reduce((total, item) => total + Number(item.amount || 0), 0),
)

function couponUsable(coupon: MyCoupon): boolean {
  return totalAmount.value >= Number(coupon.min_order_amount)
}

const chosenCoupon = computed(() => {
  const coupon = coupons.value.find((item) => item.id === selectedCouponId.value) || null
  return coupon && couponUsable(coupon) ? coupon : null
})

const discountAmount = computed(() => {
  if (!chosenCoupon.value) return 0
  return Math.min(Number(chosenCoupon.value.amount || 0), totalAmount.value)
})

const payableAmount = computed(() => Math.max(0, totalAmount.value - discountAmount.value))

// 商品小计因库存/数量变化而下降时，自动清掉已不达门槛的选券。
watch(totalAmount, () => {
  if (
    selectedCouponId.value &&
    !coupons.value.some(
      (coupon) => coupon.id === selectedCouponId.value && couponUsable(coupon),
    )
  ) {
    selectedCouponId.value = 0
  }
})

function parseItemIds(value: unknown): number[] {
  const raw = Array.isArray(value) ? value.join(',') : typeof value === 'string' ? value : ''
  const ids = new Set<number>()
  raw.split(',').forEach((part) => {
    const id = Number(part.trim())
    if (Number.isInteger(id) && id > 0) ids.add(id)
  })
  return [...ids]
}

function fullAddress(address: Address): string {
  return `${address.province}${address.city}${address.district}${address.detail}`
}

// 从最新购物车里按 id 取商品；已下架、库存不足或已被移除的条目不参与结算。
function refreshCheckoutItems(): void {
  const byId = new Map(cart.items.map((item) => [item.id, item]))
  items.value = checkoutIds.value
    .map((id) => byId.get(id))
    .filter((item): item is CartItem => Boolean(item && item.available))
  if (items.value.length === 0) {
    loadError.value = '所选商品当前不可结算，可能已下架或库存不足。'
  }
}

// 优惠券读取失败不阻塞结算：页面提示错误并允许不使用优惠券继续下单。
async function loadCoupons(): Promise<void> {
  couponLoading.value = true
  couponError.value = ''
  try {
    const list = await couponApi.mine()
    coupons.value = list.filter((item) => item.state === 'available')
    if (selectedCouponId.value && !coupons.value.some((item) => item.id === selectedCouponId.value)) {
      selectedCouponId.value = 0
    }
  } catch (err) {
    coupons.value = []
    selectedCouponId.value = 0
    couponError.value = getErrorMessage(err)
  } finally {
    couponLoading.value = false
  }
}

// route.query.items 优先；没有参数时回退到购物车 store 的勾选项，兼容直接打开 /checkout。
async function prepare(): Promise<void> {
  initializing.value = true
  loadError.value = ''
  try {
    await cart.load(true)
    if (cart.error) {
      loadError.value = cart.error
      return
    }
    // 地址簿与优惠券并行加载，任一失败都不阻塞结算（地址退回手动填写，券按无券处理）。
    const [loadedAddresses] = await Promise.all([
      addressApi.list().catch(() => [] as Address[]),
      loadCoupons(),
    ])
    addresses.value = loadedAddresses
    const preferred = addresses.value.find((item) => item.is_default) || addresses.value[0]
    selectedAddressId.value = preferred ? preferred.id : 0
    const requested = parseItemIds(route.query.items)
    checkoutIds.value = requested.length > 0 ? requested : [...cart.selectedIds]
    refreshCheckoutItems()
  } finally {
    initializing.value = false
  }
}

function validate(): boolean {
  fieldErrors.receiver_name = ''
  fieldErrors.receiver_phone = ''
  fieldErrors.receiver_address = ''

  const name = receiver.receiver_name.trim()
  const phone = receiver.receiver_phone.trim()
  const address = receiver.receiver_address.trim()

  if (!name) {
    fieldErrors.receiver_name = '请填写收货人姓名'
  } else if (name.length > 32) {
    fieldErrors.receiver_name = '收货人姓名不能超过 32 个字符'
  }

  if (!phone) {
    fieldErrors.receiver_phone = '请填写联系电话'
  } else if (!/^1\d{10}$/.test(phone)) {
    fieldErrors.receiver_phone = '请填写 11 位手机号码'
  }

  if (!address) {
    fieldErrors.receiver_address = '请填写收货地址'
  } else if (address.length > 200) {
    fieldErrors.receiver_address = '收货地址不能超过 200 个字符'
  }

  if (remark.value.trim().length > 200) {
    submitError.value = '备注不能超过 200 个字符'
    return false
  }

  return !fieldErrors.receiver_name && !fieldErrors.receiver_phone && !fieldErrors.receiver_address
}

// 提交前再次校验，防止表单在准备阶段被脚本修改；request in-flight 时直接忽略重复点击。
// 成功后清除幂等键；购物车条目由后端删除，这里异步刷新页头数量。
async function submitOrder(): Promise<void> {
  submitError.value = ''
  if (submitting.value) return
  if (items.value.length === 0) {
    submitError.value = '没有可结算的商品'
    return
  }
  const selectedAddress = chosenAddress.value
  if (!selectedAddress && !validate()) return
  if (remark.value.trim().length > 200) {
    submitError.value = '备注不能超过 200 个字符'
    return
  }

  const payload: CreateOrderPayload = {
    cart_item_ids: items.value.map((item) => item.id),
    receiver_name: selectedAddress ? selectedAddress.receiver_name : receiver.receiver_name.trim(),
    receiver_phone: selectedAddress ? selectedAddress.receiver_phone : receiver.receiver_phone.trim(),
    receiver_address: selectedAddress
      ? fullAddress(selectedAddress)
      : receiver.receiver_address.trim(),
    remark: remark.value.trim(),
  }
  if (selectedAddress) {
    payload.address_id = selectedAddress.id
  }
  if (chosenCoupon.value) {
    payload.user_coupon_id = chosenCoupon.value.id
  }

  saveCheckoutDraft(payload)
  submitting.value = true
  try {
    const order = await orderApi.create(payload, idempotencyKey.value)
    clearIdempotencyKey()
    toast.success('订单提交成功')
    void cart.load(true)
    await router.replace({
      name: 'order-detail',
      params: { id: order.id },
      query: { created: '1' },
    })
  } catch (err) {
    submitError.value = getErrorMessage(err)
    toast.error(submitError.value)

    // 购物车条目不存在、商品/SKU 下架或停用、库存不足、购物车为空：刷新真实状态后让用户调整。
    if (
      err instanceof ApiError &&
      err.code !== undefined &&
      [30005, 30009, 30010, 40001, 40002, 40004, 40005, 40007].includes(err.code)
    ) {
      await cart.load(true)
      refreshCheckoutItems()
    }

    // 优惠券不存在/已领完/重复/不可用/未达门槛：刷新券列表并清空选择，避免继续用失效券提交。
    if (
      err instanceof ApiError &&
      err.code !== undefined &&
      [40010, 40011, 40012, 40013, 40014].includes(err.code)
    ) {
      selectedCouponId.value = 0
      await loadCoupons()
    }
  } finally {
    submitting.value = false
  }
}

onMounted(() => {
  void prepare()
})
</script>

<template>
  <div class="checkout-page page">
    <div class="container">
      <div class="page-head">
        <div>
          <span class="eyebrow">Almost there</span>
          <h1>确认订单</h1>
          <p>核对一下收货信息和商品，再把它带回家。</p>
        </div>
        <RouterLink :to="{ name: 'cart' }" class="btn btn--ghost btn--sm">
          <AppIcon name="arrow-left" :size="15" />
          返回购物车
        </RouterLink>
      </div>

      <div v-if="initializing" class="checkout-loading surface">
        <LoadingBlock text="正在核对购物车…" />
      </div>

      <EmptyState
        v-else-if="items.length === 0"
        title="没有可结算的商品"
        :description="loadError || '购物车里可能还没有选中商品，先去挑选一下吧。'"
        icon="bag"
      >
        <RouterLink :to="{ name: 'cart' }" class="btn btn--primary">回到购物车</RouterLink>
        <RouterLink :to="{ name: 'products' }" class="btn btn--ghost">继续逛逛</RouterLink>
      </EmptyState>

      <!-- 表单在左、摘要在右/下方；所有提交入口都调用同一个 submitOrder -->
      <div v-else class="checkout-layout">
        <div class="checkout-main">
          <section class="checkout-section surface">
            <div class="checkout-section__head">
              <div>
                <span class="eyebrow">Delivery</span>
                <h2>收货信息</h2>
              </div>
              <span class="checkout-section__note">仅用于本次订单</span>
            </div>

            <!-- 地址簿：有地址时优先选择；选「手动填写」再展开下面的收货表单 -->
            <div v-if="addresses.length > 0" class="address-picker">
              <div class="field">
                <label class="field__label" for="checkout-address">选择收货地址</label>
                <select id="checkout-address" v-model.number="selectedAddressId" class="input">
                  <option v-for="address in addresses" :key="address.id" :value="address.id">
                    {{ address.receiver_name }} · {{ address.receiver_phone }} · {{ fullAddress(address) }}{{ address.is_default ? '（默认）' : '' }}
                  </option>
                  <option :value="0">手动填写其他地址</option>
                </select>
              </div>
              <div v-if="chosenAddress" class="address-picker__preview">
                <strong>{{ chosenAddress.receiver_name }} · {{ chosenAddress.receiver_phone }}</strong>
                <span>{{ fullAddress(chosenAddress) }}</span>
              </div>
              <RouterLink :to="{ name: 'addresses' }" class="address-picker__manage">管理收货地址</RouterLink>
            </div>
            <div v-else class="address-picker address-picker--empty">
              <span>还没有保存的地址，可以手动填写，或</span>
              <RouterLink :to="{ name: 'addresses' }" class="btn btn--text btn--sm">去添加地址</RouterLink>
            </div>

            <!-- 隐藏的 submit 让输入框按 Enter 也能提交；校验逻辑在 validate() 中统一处理 -->
            <form class="checkout-form" novalidate @submit.prevent="submitOrder">
              <template v-if="!chosenAddress">
                <div class="form-row">
                <div class="field">
                  <label class="field__label" for="receiver-name">收货人</label>
                  <input
                    id="receiver-name"
                    v-model="receiver.receiver_name"
                    class="input"
                    :class="{ 'is-invalid': fieldErrors.receiver_name }"
                    type="text"
                    maxlength="32"
                    autocomplete="name"
                    placeholder="怎么称呼你"
                    @input="fieldErrors.receiver_name = ''"
                  />
                  <span v-if="fieldErrors.receiver_name" class="field__error">
                    {{ fieldErrors.receiver_name }}
                  </span>
                </div>

                <div class="field">
                  <label class="field__label" for="receiver-phone">手机号码</label>
                  <input
                    id="receiver-phone"
                    v-model="receiver.receiver_phone"
                    class="input"
                    :class="{ 'is-invalid': fieldErrors.receiver_phone }"
                    type="tel"
                    maxlength="11"
                    inputmode="numeric"
                    autocomplete="tel"
                    placeholder="11 位手机号码"
                    @input="fieldErrors.receiver_phone = ''"
                  />
                  <span v-if="fieldErrors.receiver_phone" class="field__error">
                    {{ fieldErrors.receiver_phone }}
                  </span>
                </div>
              </div>

              <div class="field">
                <label class="field__label" for="receiver-address">收货地址</label>
                <textarea
                  id="receiver-address"
                  v-model="receiver.receiver_address"
                  class="textarea"
                  :class="{ 'is-invalid': fieldErrors.receiver_address }"
                  maxlength="200"
                  autocomplete="street-address"
                  placeholder="省 / 市 / 区 / 街道门牌号"
                  @input="fieldErrors.receiver_address = ''"
                ></textarea>
                <span v-if="fieldErrors.receiver_address" class="field__error">
                  {{ fieldErrors.receiver_address }}
                </span>
              </div>
              </template>

              <div class="field">
                <label class="field__label" for="receiver-remark">订单备注</label>
                <textarea
                  id="receiver-remark"
                  v-model="remark"
                  class="textarea"
                  maxlength="200"
                  placeholder="有什么想告诉我们的吗？（选填，200 字以内）"
                ></textarea>
              </div>
              <button type="submit" class="sr-only">提交订单</button>
            </form>
          </section>

          <section class="checkout-section surface">
            <div class="checkout-section__head">
              <div>
                <span class="eyebrow">Coupons</span>
                <h2>优惠券</h2>
              </div>
              <RouterLink
                :to="{ name: 'coupons', query: { tab: 'mine' } }"
                class="checkout-section__link"
              >
                我的优惠券
              </RouterLink>
            </div>

            <div v-if="couponLoading" class="coupon-picker__state">正在加载优惠券…</div>
            <div v-else-if="couponError" class="coupon-picker__error">
              <span>{{ couponError }}</span>
              <button type="button" class="btn btn--text btn--sm" @click="loadCoupons">重试</button>
            </div>
            <div v-else-if="coupons.length === 0" class="coupon-picker__empty">
              <span>暂无可用优惠券</span>
              <RouterLink :to="{ name: 'coupons' }" class="btn btn--text btn--sm">去领券</RouterLink>
            </div>
            <template v-else>
              <div class="field">
                <label class="field__label" for="checkout-coupon">选择优惠券</label>
                <select id="checkout-coupon" v-model.number="selectedCouponId" class="input">
                  <option :value="0">不使用优惠券</option>
                  <option
                    v-for="coupon in coupons"
                    :key="coupon.id"
                    :value="coupon.id"
                    :disabled="!couponUsable(coupon)"
                  >
                    {{ coupon.title }} · 满 {{ formatPrice(coupon.min_order_amount) }} 减
                    {{ formatPrice(coupon.amount) }}{{ couponUsable(coupon) ? '' : '（未达门槛）' }}
                  </option>
                </select>
              </div>
              <p v-if="chosenCoupon" class="coupon-picker__hint">
                已选择「{{ chosenCoupon.title }}」，提交时由后端再次校验并核销。
              </p>
            </template>
          </section>

          <section class="checkout-section surface">
            <div class="checkout-section__head">
              <div>
                <span class="eyebrow">Items</span>
                <h2>商品清单</h2>
              </div>
              <span class="checkout-section__note">{{ selectedCount }} 件</span>
            </div>

            <div class="checkout-items">
              <article v-for="item in items" :key="item.id" class="checkout-item">
                <RouterLink
                  :to="{ name: 'product-detail', params: { id: item.product_id } }"
                  class="checkout-item__art"
                >
                  <ProductArtwork
                    :name="item.product_name"
                    :product-id="item.product_id"
                    ratio="square"
                  />
                </RouterLink>
                <div class="checkout-item__info">
                  <RouterLink
                    :to="{ name: 'product-detail', params: { id: item.product_id } }"
                    class="checkout-item__name"
                  >
                    {{ item.product_name }}
                  </RouterLink>
                  <p v-if="item.sku_spec" class="checkout-item__spec">规格：{{ item.sku_spec }}</p>
                  <p>{{ formatPrice(item.price) }} × {{ item.quantity }}</p>
                </div>
                <strong>{{ formatPrice(item.amount) }}</strong>
              </article>
            </div>
          </section>
        </div>

        <!-- 订单摘要：展示价格预估，参数错误或库存变化会在提交时返回 -->
        <aside class="checkout-summary surface">
          <div class="checkout-summary__head">
            <span class="eyebrow">Checkout</span>
            <h2>订单合计</h2>
          </div>

          <div class="checkout-summary__rows">
            <div><span>商品数量</span><strong>{{ selectedCount }} 件</strong></div>
            <div><span>商品小计</span><strong>{{ formatPrice(totalAmount) }}</strong></div>
            <div v-if="chosenCoupon" class="checkout-summary__discount">
              <span>优惠券 · {{ chosenCoupon.title }}</span>
              <strong>-{{ formatPrice(discountAmount) }}</strong>
            </div>
            <div><span>支付方式</span><strong>提交订单后支付</strong></div>
          </div>

          <div class="checkout-summary__total">
            <span>应付金额</span>
            <strong>{{ formatPrice(payableAmount) }}</strong>
          </div>

          <p v-if="submitError" class="notice notice--error checkout-summary__error">
            {{ submitError }}
          </p>

          <button
            type="button"
            class="btn btn--primary btn--lg btn--block"
            :disabled="submitting"
            @click="submitOrder"
          >
            {{ submitting ? '正在提交…' : '提交订单' }}
            <AppIcon v-if="!submitting" name="arrow-right" :size="17" />
          </button>

          <p class="checkout-summary__hint">
            提交后会生成订单，你可以在订单详情页继续完成支付。
          </p>

          <div class="checkout-summary__safe">
            <AppIcon name="lock" :size="14" />
            <span>价格、库存和金额将在提交时由后端再次校验。</span>
          </div>
        </aside>
      </div>
    </div>
  </div>
</template>

<style scoped>
.checkout-loading {
  min-height: 20rem;
}

.checkout-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 20rem;
  align-items: start;
  gap: 1.8rem;
}

.checkout-main {
  display: grid;
  gap: 1rem;
}

.checkout-section {
  padding: 1.4rem;
}

.checkout-section__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 1rem;
  margin-bottom: 1.2rem;
}

.checkout-section__head h2 {
  margin-top: 0.3rem;
  font-family: var(--font-display);
  font-size: 1.5rem;
  font-weight: 600;
}

.checkout-section__note {
  color: var(--ink-3);
  font-size: 0.7rem;
  padding-top: 0.25rem;
}

.checkout-section__link {
  padding-top: 0.25rem;
  color: var(--accent);
  font-size: 0.72rem;
  white-space: nowrap;
}

.coupon-picker__state,
.coupon-picker__empty {
  color: var(--ink-3);
  font-size: 0.76rem;
}

.coupon-picker__empty,
.coupon-picker__error {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.35rem;
}

.coupon-picker__error {
  color: var(--danger);
  font-size: 0.76rem;
}

.coupon-picker__hint {
  margin-top: 0.45rem;
  color: var(--ink-3);
  font-size: 0.68rem;
  line-height: 1.6;
}

.checkout-form {
  display: grid;
  gap: 1rem;
}

.form-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 1rem;
}

.address-picker {
  display: grid;
  gap: 0.7rem;
  margin-bottom: 1rem;
  padding: 1rem;
  border: 1px solid var(--line);
  border-radius: 1rem;
  background: rgba(255, 253, 248, 0.55);
}

.address-picker--empty {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.35rem;
  color: var(--ink-3);
  font-size: 0.76rem;
}

.address-picker__preview {
  display: grid;
  gap: 0.2rem;
  color: var(--ink-2);
  font-size: 0.78rem;
  line-height: 1.6;
}

.address-picker__preview strong {
  color: var(--ink);
  font-weight: 600;
}

.address-picker__manage {
  justify-self: start;
  color: var(--accent);
  font-size: 0.72rem;
}

.checkout-items {
  display: grid;
  gap: 0.75rem;
}

.checkout-item {
  display: grid;
  grid-template-columns: 4.2rem minmax(0, 1fr) auto;
  align-items: center;
  gap: 0.85rem;
  padding: 0.65rem;
  border: 1px solid var(--line);
  border-radius: 1.05rem;
  background: rgba(255, 253, 248, 0.55);
}

.checkout-item__art {
  display: block;
  overflow: hidden;
  border-radius: 0.85rem;
}

.checkout-item__art :deep(.artwork) {
  border-radius: 0.85rem;
}

.checkout-item__name {
  display: block;
  overflow: hidden;
  color: var(--ink);
  font-family: var(--font-display);
  font-size: 0.95rem;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.checkout-item__name:hover {
  color: var(--accent);
}

.checkout-item__info .checkout-item__spec {
  color: var(--ink-2);
}

.checkout-item__info p {
  margin-top: 0.2rem;
  color: var(--ink-3);
  font-size: 0.7rem;
}

.checkout-item > strong {
  color: var(--ink);
  font-size: 0.8rem;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.checkout-summary {
  position: sticky;
  top: 7.2rem;
  padding: 1.35rem;
}

.checkout-summary__head h2 {
  margin-top: 0.3rem;
  font-family: var(--font-display);
  font-size: 1.55rem;
  font-weight: 600;
}

.checkout-summary__rows {
  display: grid;
  gap: 0.65rem;
  margin-top: 1.2rem;
  padding-bottom: 1rem;
  border-bottom: 1px solid var(--line);
}

.checkout-summary__rows div {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  color: var(--ink-2);
  font-size: 0.77rem;
}

.checkout-summary__rows strong {
  color: var(--ink);
  font-weight: 600;
}

.checkout-summary__discount span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.checkout-summary__rows .checkout-summary__discount strong {
  color: var(--green);
  white-space: nowrap;
}

.checkout-summary__total {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 1rem;
  padding: 1rem 0;
  color: var(--ink);
  font-size: 0.8rem;
  font-weight: 700;
}

.checkout-summary__total strong {
  color: var(--accent);
  font-family: var(--font-display);
  font-size: 1.75rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.checkout-summary__error {
  margin-bottom: 0.85rem;
}

.checkout-summary__hint {
  margin-top: 0.85rem;
  color: var(--ink-3);
  font-size: 0.68rem;
  line-height: 1.65;
}

.checkout-summary__safe {
  display: flex;
  align-items: center;
  gap: 0.45rem;
  margin-top: 1rem;
  padding-top: 1rem;
  border-top: 1px solid var(--line);
  color: var(--ink-3);
  font-size: 0.68rem;
  line-height: 1.55;
}

@media (max-width: 980px) {
  .checkout-layout {
    grid-template-columns: 1fr;
  }

  .checkout-summary {
    position: static;
  }
}

@media (max-width: 640px) {
  .form-row {
    grid-template-columns: 1fr;
  }

  .checkout-section {
    padding: 1.1rem;
  }

  .checkout-item {
    grid-template-columns: 3.6rem minmax(0, 1fr) auto;
    gap: 0.65rem;
  }

  .checkout-item__name {
    white-space: normal;
  }
}
</style>
