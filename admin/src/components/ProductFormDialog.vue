<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import { Delete, Picture, Plus } from '@element-plus/icons-vue'
import { createProduct, updateProduct } from '@/api/products'
import type { CategoryNode, Product, ProductPayload, ProductStatus } from '@/types/api'
import { errorMessage } from '@/utils/format'

const props = defineProps<{
  modelValue: boolean
  product: Product | null
  categories: CategoryNode[]
}>()

const emit = defineEmits<{
  (event: 'update:modelValue', value: boolean): void
  (event: 'saved'): void
}>()

interface CategoryOption {
  value: number
  label: string
  disabled?: boolean
  children?: CategoryOption[]
}

interface SkuFormRow {
  id?: number
  sku_code: string
  spec: string
  price: number | undefined
  stock: number | undefined
  status: ProductStatus
}

const MAX_SKUS = 20

const formRef = ref<FormInstance>()
const saving = ref(false)
const skus = ref<SkuFormRow[]>([])
const defaultIndex = ref(0)
let nextSkuSerial = 1

const form = reactive({
  category_id: undefined as number | undefined,
  name: '',
  description: '',
  cover_url: '',
})

const visible = computed({
  get: () => props.modelValue,
  set: (value: boolean) => emit('update:modelValue', value),
})

const isEdit = computed(() => Boolean(props.product))
const dialogTitle = computed(() => (isEdit.value ? '编辑商品' : '新增商品'))

const rules: FormRules = {
  name: [
    { required: true, message: '请输入商品名称', trigger: 'blur' },
    { max: 64, message: '商品名称不能超过 64 个字符', trigger: 'blur' },
  ],
  category_id: [{ required: true, message: '请选择商品分类', trigger: 'change' }],
  cover_url: [{ max: 255, message: '封面 URL 不能超过 255 个字符', trigger: 'blur' }],
  description: [{ max: 500, message: '商品描述不能超过 500 个字符', trigger: 'blur' }],
}

function toCategoryOptions(nodes: CategoryNode[]): CategoryOption[] {
  return nodes.map((node) => ({
    value: node.id,
    label: node.name,
    disabled: node.status !== 1,
    children: node.children.length ? toCategoryOptions(node.children) : undefined,
  }))
}

const categoryOptions = computed(() => toCategoryOptions(props.categories))

function toPriceNumber(value: string): number {
  const price = Number(value)
  return Number.isFinite(price) && price >= 0 ? price : 0
}

function resetSkus(product: Product | null): void {
  nextSkuSerial = 1
  if (!product) {
    skus.value = [
      {
        sku_code: 'DEFAULT',
        spec: '默认',
        price: 0,
        stock: 0,
        status: 1,
      },
    ]
    defaultIndex.value = 0
    return
  }

  const rows: SkuFormRow[] = (product.skus ?? []).map((sku) => ({
    id: sku.id,
    sku_code: sku.sku_code,
    spec: sku.spec,
    price: toPriceNumber(sku.price),
    stock: sku.stock,
    status: sku.status,
  }))

  if (rows.length === 0) {
    // 兼容升级前没有 skus 的旧商品：用商品聚合值生成一个可编辑的默认 SKU。
    rows.push({
      sku_code: 'DEFAULT',
      spec: '默认',
      price: toPriceNumber(product.price),
      stock: product.stock,
      status: 1,
    })
  }
  skus.value = rows

  const source = product.skus ?? []
  let preferred = source.findIndex((sku) => sku.is_default && sku.status === 1)
  if (preferred < 0) preferred = source.findIndex((sku) => sku.is_default)
  if (preferred < 0) preferred = rows.findIndex((sku) => sku.status === 1)
  defaultIndex.value = preferred >= 0 ? preferred : 0
}

function resetForm() {
  const product = props.product
  form.category_id = product?.category_id
  form.name = product?.name ?? ''
  form.description = product?.description ?? ''
  form.cover_url = product?.cover_url ?? ''
  resetSkus(product)
}

function nextSkuCode(): string {
  const used = new Set(skus.value.map((sku) => sku.sku_code.trim().toLowerCase()))
  let code = ''
  do {
    code = `SKU-${nextSkuSerial}`
    nextSkuSerial += 1
  } while (used.has(code.toLowerCase()))
  return code
}

function addSku(): void {
  if (skus.value.length >= MAX_SKUS) {
    ElMessage.warning('单个商品最多 20 个 SKU')
    return
  }
  skus.value.push({
    sku_code: nextSkuCode(),
    spec: '',
    price: 0,
    stock: 0,
    status: 1,
  })
}

function removeSku(index: number): void {
  if (skus.value.length <= 1) {
    ElMessage.warning('至少保留一个 SKU')
    return
  }
  skus.value.splice(index, 1)
  if (defaultIndex.value === index) {
    const next = skus.value.findIndex((sku) => sku.status === 1)
    defaultIndex.value = next >= 0 ? next : 0
  } else if (defaultIndex.value > index) {
    defaultIndex.value -= 1
  }
}

function handleStatusChange(index: number): void {
  if (skus.value[index]?.status === 1 || defaultIndex.value !== index) return
  const next = skus.value.findIndex((sku) => sku.status === 1)
  defaultIndex.value = next >= 0 ? next : index
}

function validateSkus(): string {
  if (skus.value.length === 0) return '至少保留一个 SKU'
  if (skus.value.length > MAX_SKUS) return '单个商品最多 20 个 SKU'

  const defaultSku = skus.value[defaultIndex.value]
  if (!defaultSku) return '请选择默认 SKU'
  if (defaultSku.status !== 1) return '默认 SKU 必须启用'
  if (!skus.value.some((sku) => sku.status === 1)) return '至少保留一个启用的 SKU'

  const codeSeen = new Set<string>()
  const specSeen = new Set<string>()
  for (const sku of skus.value) {
    const code = sku.sku_code.trim()
    const spec = sku.spec.trim()
    if (!code) return '请填写所有 SKU 编码'
    if (!spec) return '请填写所有 SKU 规格'
    if (code.length > 64) return 'SKU 编码不能超过 64 个字符'
    if (spec.length > 100) return 'SKU 规格不能超过 100 个字符'
    const codeKey = code.toLowerCase()
    if (codeSeen.has(codeKey)) return `SKU 编码重复：${code}`
    codeSeen.add(codeKey)
    const specKey = spec.toLowerCase()
    if (specSeen.has(specKey)) return `SKU 规格重复：${spec}`
    specSeen.add(specKey)

    const price = Number(sku.price)
    if (!Number.isFinite(price) || price < 0) return `SKU ${code} 的售价不正确`
    const stock = Number(sku.stock)
    if (!Number.isInteger(stock) || stock < 0) return `SKU ${code} 的库存不正确`
  }
  return ''
}

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    resetForm()
    void nextTick(() => formRef.value?.clearValidate())
  },
)

async function submit() {
  if (saving.value) return
  const valid = await formRef.value?.validate().catch(() => false)
  if (!valid) return
  if (!form.category_id) {
    ElMessage.warning('请选择商品分类')
    return
  }
  const skuError = validateSkus()
  if (skuError) {
    ElMessage.warning(skuError)
    return
  }

  const payload: ProductPayload = {
    category_id: form.category_id,
    name: form.name.trim(),
    description: form.description.trim(),
    skus: skus.value.map((sku, index) => ({
      ...(sku.id !== undefined ? { id: sku.id } : {}),
      sku_code: sku.sku_code.trim(),
      spec: sku.spec.trim(),
      price: Number(sku.price ?? 0).toFixed(2),
      stock: Number(sku.stock ?? 0),
      status: sku.status,
      is_default: index === defaultIndex.value,
    })),
    cover_url: form.cover_url.trim(),
  }

  saving.value = true
  try {
    if (props.product) {
      await updateProduct(props.product.id, payload)
      ElMessage.success('商品已更新')
    } else {
      await createProduct(payload)
      ElMessage.success('商品已创建，当前默认下架，请在列表中上架')
    }
    emit('saved')
    visible.value = false
  } catch (error) {
    ElMessage.error(errorMessage(error, '保存商品失败'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <el-dialog
    v-model="visible"
    :title="dialogTitle"
    width="min(920px, 94vw)"
    :close-on-click-modal="false"
    append-to-body
  >
    <el-form ref="formRef" :model="form" :rules="rules" label-position="top">
      <div class="product-form">
        <el-form-item class="span-2" label="商品名称" prop="name">
          <el-input v-model="form.name" maxlength="64" show-word-limit placeholder="例如：iPhone 15 128G" />
        </el-form-item>

        <el-form-item label="商品分类" prop="category_id">
          <el-tree-select
            v-model="form.category_id"
            :data="categoryOptions"
            check-strictly
            filterable
            clearable
            placeholder="请选择分类"
            style="width: 100%"
          />
        </el-form-item>

        <el-form-item label="封面图 URL" prop="cover_url">
          <el-input v-model="form.cover_url" maxlength="255" placeholder="https://example.com/cover.jpg" />
        </el-form-item>

        <el-form-item class="span-2" label="商品描述" prop="description">
          <el-input
            v-model="form.description"
            type="textarea"
            :rows="4"
            maxlength="500"
            show-word-limit
            placeholder="简要描述商品卖点、规格等信息"
          />
        </el-form-item>

        <div v-if="form.cover_url" class="cover-preview span-2">
          <div class="cover-preview__copy">
            <strong>封面预览</strong>
            <span>建议使用 1:1 图片，外链需可公开访问</span>
          </div>
          <el-image :src="form.cover_url" fit="cover" class="cover-preview__image">
            <template #error>
              <div class="cover-preview__error">
                <el-icon><Picture /></el-icon>
                <span>图片加载失败</span>
              </div>
            </template>
          </el-image>
        </div>

        <div class="sku-editor span-2">
          <div class="sku-editor__head">
            <div>
              <strong>规格与库存</strong>
              <span>每个 SKU 独立维护售价与库存，最多 20 个规格</span>
            </div>
            <el-button
              size="small"
              :icon="Plus"
              :disabled="skus.length >= MAX_SKUS"
              @click="addSku"
            >
              添加规格
            </el-button>
          </div>

          <el-table :data="skus" size="small" border max-height="360" empty-text="至少添加一个 SKU">
            <el-table-column label="编码" min-width="115">
              <template #default="{ row }">
                <el-input v-model="row.sku_code" maxlength="64" placeholder="如 BLACK-M" />
              </template>
            </el-table-column>
            <el-table-column label="规格" min-width="175">
              <template #default="{ row }">
                <el-input v-model="row.spec" maxlength="100" placeholder="如 颜色:黑;尺码:M" />
              </template>
            </el-table-column>
            <el-table-column label="售价（元）" width="112">
              <template #default="{ row }">
                <el-input-number
                  v-model="row.price"
                  :min="0"
                  :precision="2"
                  :step="1"
                  :controls="false"
                  style="width: 100%"
                />
              </template>
            </el-table-column>
            <el-table-column label="库存" width="92">
              <template #default="{ row }">
                <el-input-number
                  v-model="row.stock"
                  :min="0"
                  :precision="0"
                  :step="1"
                  :controls="false"
                  style="width: 100%"
                />
              </template>
            </el-table-column>
            <el-table-column label="默认" width="62" align="center">
              <template #default="{ row, $index }">
                <el-radio
                  v-model="defaultIndex"
                  :value="$index"
                  :disabled="row.status !== 1"
                  aria-label="默认规格"
                />
              </template>
            </el-table-column>
            <el-table-column label="启用" width="64" align="center">
              <template #default="{ row, $index }">
                <el-switch
                  v-model="row.status"
                  :active-value="1"
                  :inactive-value="0"
                  @change="handleStatusChange($index)"
                />
              </template>
            </el-table-column>
            <el-table-column label="" width="48" align="center">
              <template #default="{ $index }">
                <el-button
                  link
                  type="danger"
                  :icon="Delete"
                  :disabled="skus.length <= 1"
                  aria-label="删除规格"
                  @click="removeSku($index)"
                />
              </template>
            </el-table-column>
          </el-table>

          <p class="sku-editor__hint">
            默认规格必须启用；停用只影响新加购和下单，历史订单仍使用下单时的 SKU 快照。
            当前 {{ skus.length }} / {{ MAX_SKUS }} 个 SKU。
          </p>
        </div>

        <p v-if="!isEdit" class="form-note span-2">
          新建商品默认处于下架状态，保存后可在商品列表中检查并上架；至少保留一个启用的 SKU。
        </p>
      </div>
    </el-form>

    <template #footer>
      <el-button @click="visible = false">取消</el-button>
      <el-button type="primary" :loading="saving" @click="submit">
        {{ isEdit ? '保存修改' : '确认创建' }}
      </el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.product-form {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 2px 18px;
}

.span-2 {
  grid-column: 1 / -1;
}

.product-form :deep(.el-form-item) {
  margin-bottom: 18px;
}

.product-form :deep(.el-form-item__label) {
  padding-bottom: 7px;
  color: #4e5d73;
  font-size: 12px;
  font-weight: 600;
}

.sku-editor {
  margin-bottom: 18px;
  padding: 14px;
  border: 1px solid #e8eef8;
  border-radius: 13px;
  background: #f9fbfe;
}

.sku-editor__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  margin-bottom: 10px;
}

.sku-editor__head strong {
  display: block;
  color: #405069;
  font-size: 12px;
}

.sku-editor__head span {
  display: block;
  margin-top: 3px;
  color: #98a5b7;
  font-size: 10.5px;
}

.sku-editor :deep(.el-table) {
  overflow: hidden;
  border-radius: 8px;
}

.sku-editor :deep(.el-table__cell) {
  padding: 5px 0;
}

.sku-editor__hint {
  margin: 9px 0 0;
  color: #8d9bb0;
  font-size: 10.5px;
  line-height: 1.6;
}

.cover-preview {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
  padding: 13px 15px;
  border: 1px solid #e8eef8;
  border-radius: 13px;
  background: #f9fbfe;
}

.cover-preview__copy {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.cover-preview__copy strong {
  color: #405069;
  font-size: 12px;
}

.cover-preview__copy span {
  color: #98a5b7;
  font-size: 10.5px;
}

.cover-preview__image {
  width: 68px;
  height: 68px;
  flex: none;
  overflow: hidden;
  border-radius: 10px;
  background: #eef3fa;
}

.cover-preview__error {
  display: flex;
  width: 100%;
  height: 100%;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 3px;
  color: #a2afc0;
  font-size: 9px;
}

.cover-preview__error .el-icon {
  font-size: 18px;
}

.form-note {
  margin-top: -2px;
  color: #8d9bb0;
  font-size: 11px;
  line-height: 1.6;
}

@media (max-width: 600px) {
  .product-form {
    grid-template-columns: 1fr;
  }

  .span-2 {
    grid-column: auto;
  }
}
</style>
