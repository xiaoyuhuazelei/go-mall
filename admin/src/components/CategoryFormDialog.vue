<script setup lang="ts">
import { computed, nextTick, reactive, ref, watch } from 'vue'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import { createCategory, updateCategory } from '@/api/categories'
import type { CategoryNode } from '@/types/api'
import { errorMessage } from '@/utils/format'

const props = defineProps<{
  modelValue: boolean
  target: CategoryNode | null
  presetParentId: number
  categories: CategoryNode[]
}>()

const emit = defineEmits<{
  (event: 'update:modelValue', value: boolean): void
  (event: 'saved'): void
}>()

interface ParentOption {
  value: number
  label: string
  disabled?: boolean
  children?: ParentOption[]
}

const formRef = ref<FormInstance>()
const saving = ref(false)

const form = reactive({
  parent_id: undefined as number | undefined,
  name: '',
  sort: 0,
  status: 1 as 0 | 1,
})

const visible = computed({
  get: () => props.modelValue,
  set: (value: boolean) => emit('update:modelValue', value),
})

const isEdit = computed(() => Boolean(props.target))
const dialogTitle = computed(() => {
  if (props.target) return '编辑分类'
  return props.presetParentId ? '新增子分类' : '新增一级分类'
})

const rules: FormRules = {
  name: [
    { required: true, message: '请输入分类名称', trigger: 'blur' },
    { max: 32, message: '分类名称不能超过 32 个字符', trigger: 'blur' },
  ],
}

const blockedIds = computed(() => {
  const ids = new Set<number>()
  const target = props.target
  if (!target) return ids
  const walk = (node: CategoryNode) => {
    ids.add(node.id)
    node.children.forEach(walk)
  }
  walk(target)
  return ids
})

function buildParentOptions(nodes: CategoryNode[], depth = 1): ParentOption[] {
  return nodes.map((node) => ({
    value: node.id,
    label: node.name,
    disabled: depth >= 3 || blockedIds.value.has(node.id),
    children: node.children.length ? buildParentOptions(node.children, depth + 1) : undefined,
  }))
}

const parentOptions = computed(() => buildParentOptions(props.categories))

function resetForm() {
  const target = props.target
  if (target) {
    form.parent_id = target.parent_id || undefined
    form.name = target.name
    form.sort = target.sort
    form.status = target.status
  } else {
    form.parent_id = props.presetParentId || undefined
    form.name = ''
    form.sort = 0
    form.status = 1
  }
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

  const parentId = form.parent_id ?? 0
  saving.value = true
  try {
    if (props.target) {
      await updateCategory(props.target.id, {
        parent_id: parentId,
        name: form.name.trim(),
        sort: form.sort,
        status: form.status,
      })
      ElMessage.success('分类已更新')
    } else {
      await createCategory({
        parent_id: parentId,
        name: form.name.trim(),
        sort: form.sort,
      })
      ElMessage.success('分类已创建')
    }
    emit('saved')
    visible.value = false
  } catch (error) {
    ElMessage.error(errorMessage(error, '保存分类失败'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <el-dialog
    v-model="visible"
    :title="dialogTitle"
    width="540px"
    :close-on-click-modal="false"
    append-to-body
  >
    <el-form ref="formRef" :model="form" :rules="rules" label-position="top">
      <el-form-item label="上级分类">
        <el-tree-select
          v-model="form.parent_id"
          :data="parentOptions"
          check-strictly
          filterable
          clearable
          placeholder="顶级分类（不选则作为一级分类）"
          style="width: 100%"
        />
        <div class="field-tip">最多支持 3 级分类，不能移动到自己的子分类下。</div>
      </el-form-item>

      <div class="two-col">
        <el-form-item label="分类名称" prop="name">
          <el-input v-model="form.name" maxlength="32" show-word-limit placeholder="请输入分类名称" />
        </el-form-item>

        <el-form-item label="排序值">
          <el-input-number
            v-model="form.sort"
            :step="1"
            :precision="0"
            controls-position="right"
            style="width: 100%"
          />
        </el-form-item>
      </div>

      <el-form-item v-if="isEdit" label="状态">
        <div class="status-row">
          <el-switch
            v-model="form.status"
            :active-value="1"
            :inactive-value="0"
            active-text="启用"
            inactive-text="停用"
          />
          <span>停用后，新建商品时不能再选择该分类。</span>
        </div>
      </el-form-item>

      <div v-else class="create-note">新建分类默认启用，保存后可在编辑中调整状态。</div>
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
.field-tip {
  margin-top: 5px;
  color: #98a5b7;
  font-size: 10.5px;
  line-height: 1.5;
}

.two-col {
  display: grid;
  grid-template-columns: minmax(0, 1.45fr) minmax(0, 0.75fr);
  gap: 14px;
}

.two-col :deep(.el-form-item__label) {
  color: #4e5d73;
  font-size: 12px;
  font-weight: 600;
}

.status-row {
  display: flex;
  align-items: center;
  gap: 12px;
  color: #98a5b7;
  font-size: 10.5px;
}

.create-note {
  padding: 9px 12px;
  border-radius: 9px;
  color: #8191a6;
  background: #f8fafd;
  font-size: 11px;
  line-height: 1.5;
}

:deep(.el-form-item__label) {
  padding-bottom: 7px;
  color: #4e5d73;
  font-size: 12px;
  font-weight: 600;
}

@media (max-width: 520px) {
  .two-col {
    grid-template-columns: 1fr;
    gap: 0;
  }
}
</style>
