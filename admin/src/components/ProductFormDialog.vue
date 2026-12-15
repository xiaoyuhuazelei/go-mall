<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import { Picture } from '@element-plus/icons-vue'
import { createProduct, updateProduct } from '@/api/products'
import type { CategoryNode, Product, ProductPayload } from '@/types/api'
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

const formRef = ref<FormInstance>()
const saving = ref(false)

const form = reactive({
  category_id: undefined as number | undefined,
  name: '',
  description: '',
  price: 0 as number | undefined,
  stock: 0 as number | undefined,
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
  price: [{ required: true, message: '请输入售价', trigger: 'blur' }],
  stock: [{ required: true, message: '请输入库存数量', trigger: 'blur' }],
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

function resetForm() {
  const product = props.product
  form.category_id = product?.category_id
  form.name = product?.name ?? ''
  form.description = product?.description ?? ''
  form.price = product ? Number(product.price) : 0
  form.stock = product?.stock ?? 0
  form.cover_url = product?.cover_url ?? ''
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

  const payload: ProductPayload = {
    category_id: form.category_id,
    name: form.name.trim(),
    description: form.description.trim(),
    price: Number(form.price ?? 0).toFixed(2),
    stock: Number(form.stock ?? 0),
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
    width="660px"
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

        <el-form-item label="售价（元）" prop="price">
          <el-input-number
            v-model="form.price"
            :min="0"
            :precision="2"
            :step="1"
            controls-position="right"
            style="width: 100%"
          />
        </el-form-item>

        <el-form-item label="库存数量" prop="stock">
          <el-input-number
            v-model="form.stock"
            :min="0"
            :precision="0"
            :step="1"
            controls-position="right"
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

        <p v-if="!isEdit" class="form-note span-2">
          新建商品默认处于下架状态，保存后可在商品列表中检查并上架。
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
