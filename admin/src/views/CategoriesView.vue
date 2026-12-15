<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  Delete,
  Edit,
  FolderOpened,
  InfoFilled,
  Plus,
  Refresh,
} from '@element-plus/icons-vue'
import PageHeader from '@/components/PageHeader.vue'
import CategoryFormDialog from '@/components/CategoryFormDialog.vue'
import { deleteCategory, fetchCategoryTree } from '@/api/categories'
import type { CategoryNode } from '@/types/api'
import { errorMessage } from '@/utils/format'

interface CategoryRow extends CategoryNode {
  level: number
}

const loading = ref(false)
const categories = ref<CategoryRow[]>([])
const dialogVisible = ref(false)
const target = ref<CategoryNode | null>(null)
const presetParentId = ref(0)

function decorate(nodes: CategoryNode[], level = 1): CategoryRow[] {
  return nodes.map((node) => ({
    ...node,
    level,
    children: decorate(node.children, level + 1),
  }))
}

function flatten(nodes: CategoryRow[]): CategoryRow[] {
  return nodes.flatMap((node) => [node, ...flatten(node.children as CategoryRow[])])
}

const allCategories = computed(() => flatten(categories.value))
const totalCount = computed(() => allCategories.value.length)
const rootCount = computed(() => categories.value.length)
const enabledCount = computed(() => allCategories.value.filter((item) => item.status === 1).length)
const maxDepth = computed(() => allCategories.value.reduce((depth, item) => Math.max(depth, item.level), 0))

async function loadCategories() {
  loading.value = true
  try {
    categories.value = decorate(await fetchCategoryTree())
  } catch (error) {
    ElMessage.error(errorMessage(error, '加载分类失败'))
  } finally {
    loading.value = false
  }
}

function openCreateRoot() {
  target.value = null
  presetParentId.value = 0
  dialogVisible.value = true
}

function openCreateChild(row: CategoryRow) {
  if (row.level >= 3) {
    ElMessage.warning('分类最多支持 3 级')
    return
  }
  target.value = null
  presetParentId.value = row.id
  dialogVisible.value = true
}

function openEdit(row: CategoryRow) {
  target.value = row
  presetParentId.value = 0
  dialogVisible.value = true
}

function isCancel(error: unknown): boolean {
  return error === 'cancel' || error === 'close'
}

async function removeCategory(row: CategoryRow) {
  if (row.children.length > 0) {
    ElMessage.warning('请先删除该分类下的子分类')
    return
  }
  try {
    await ElMessageBox.confirm(
      `确认删除分类「${row.name}」？如果分类下仍有商品，后端会拒绝删除。`,
      '删除分类',
      {
        type: 'warning',
        confirmButtonText: '确认删除',
        cancelButtonText: '取消',
      },
    )
  } catch (error) {
    if (isCancel(error)) return
    throw error
  }

  try {
    await deleteCategory(row.id)
    ElMessage.success('分类已删除')
    void loadCategories()
  } catch (error) {
    ElMessage.error(errorMessage(error, '删除分类失败'))
  }
}

function handleSaved() {
  void loadCategories()
}

onMounted(loadCategories)
</script>

<template>
  <div class="categories-page">
    <PageHeader
      eyebrow="TAXONOMY"
      title="分类管理"
      description="维护最多三级的商品分类树，支持调整排序、启停状态，以及带防环校验的分类移动。"
    >
      <template #actions>
        <el-button :icon="Refresh" @click="loadCategories">刷新</el-button>
        <el-button type="primary" :icon="Plus" @click="openCreateRoot">新增一级分类</el-button>
      </template>
    </PageHeader>

    <section class="summary-strip">
      <div class="summary-item">
        <span>全部分类</span>
        <strong>{{ totalCount }}</strong>
      </div>
      <div class="summary-item">
        <span>一级分类</span>
        <strong>{{ rootCount }}</strong>
      </div>
      <div class="summary-item">
        <span>已启用</span>
        <strong>{{ enabledCount }}</strong>
      </div>
      <div class="summary-item">
        <span>最大层级</span>
        <strong>{{ maxDepth }} <small>级</small></strong>
      </div>
    </section>

    <div class="tip-bar">
      <el-icon><InfoFilled /></el-icon>
      <span>最多支持 3 级分类；有子分类或商品关联的分类不能删除。移动分类时后端会自动校验成环与层级上限。</span>
    </div>

    <section class="table-card">
      <el-table
        v-loading="loading"
        :data="categories"
        row-key="id"
        default-expand-all
        :tree-props="{ children: 'children' }"
        empty-text="暂无分类，点击右上角新增一级分类"
      >
        <el-table-column label="分类名称" min-width="300">
          <template #default="{ row }">
            <div class="category-cell">
              <span class="category-icon" :class="{ 'is-disabled': row.status === 0 }">
                <el-icon><FolderOpened /></el-icon>
              </span>
              <div class="category-copy">
                <strong>{{ row.name }}</strong>
                <span>分类 ID #{{ row.id }}</span>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="层级" width="95">
          <template #default="{ row }">
            <el-tag type="info" effect="plain" size="small">{{ row.level }} 级</el-tag>
          </template>
        </el-table-column>

        <el-table-column label="排序" width="85">
          <template #default="{ row }">
            <span class="mall-muted">{{ row.sort }}</span>
          </template>
        </el-table-column>

        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="row.status === 1 ? 'success' : 'info'" effect="light" size="small">
              {{ row.status === 1 ? '启用' : '停用' }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="子分类" width="90">
          <template #default="{ row }">
            <span class="mall-muted">{{ row.children.length }}</span>
          </template>
        </el-table-column>

        <el-table-column label="操作" width="265" fixed="right">
          <template #default="{ row }">
            <el-button
              link
              type="primary"
              :icon="Plus"
              :disabled="row.level >= 3"
              @click="openCreateChild(row)"
            >
              子分类
            </el-button>
            <el-button link type="primary" :icon="Edit" @click="openEdit(row)">编辑</el-button>
            <el-button link type="danger" :icon="Delete" @click="removeCategory(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </section>

    <CategoryFormDialog
      v-model="dialogVisible"
      :target="target"
      :preset-parent-id="presetParentId"
      :categories="categories"
      @saved="handleSaved"
    />
  </div>
</template>

<style scoped>
.categories-page {
  min-width: 0;
}

.summary-strip {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  margin-bottom: 15px;
  border: 1px solid var(--mall-border);
  border-radius: 17px;
  background: #fff;
  box-shadow: 0 8px 24px rgba(20, 39, 72, 0.035);
}

.summary-item {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
  padding: 18px 22px;
}

.summary-item + .summary-item {
  border-left: 1px solid #eef3f9;
}

.summary-item span {
  color: #8491a4;
  font-size: 11.5px;
}

.summary-item strong {
  color: var(--mall-ink);
  font-size: 23px;
  font-weight: 760;
  letter-spacing: -0.03em;
  font-variant-numeric: tabular-nums;
}

.summary-item small {
  color: #94a1b3;
  font-size: 10px;
  font-weight: 500;
}

.tip-bar {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-bottom: 15px;
  padding: 11px 14px;
  border: 1px solid #e5eefb;
  border-radius: 12px;
  color: #74869f;
  background: #f8fbff;
  font-size: 11.5px;
  line-height: 1.6;
}

.tip-bar .el-icon {
  flex: none;
  margin-top: 2px;
  color: #4e86e5;
  font-size: 15px;
}

.table-card {
  overflow: hidden;
  border: 1px solid var(--mall-border);
  border-radius: 17px;
  background: #fff;
  box-shadow: 0 10px 28px rgba(20, 39, 72, 0.045);
}

.table-card :deep(.el-table::before) {
  display: none;
}

.category-cell {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 10px;
}

.category-icon {
  display: grid;
  width: 34px;
  height: 34px;
  flex: none;
  place-items: center;
  border-radius: 10px;
  color: #3b7cf0;
  background: #edf4ff;
  font-size: 17px;
}

.category-icon.is-disabled {
  color: #94a3b8;
  background: #f1f5f9;
}

.category-copy {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 3px;
}

.category-copy strong {
  overflow: hidden;
  color: #2e3c53;
  font-size: 12.5px;
  font-weight: 650;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.category-copy span {
  color: #9aa7b8;
  font-size: 10px;
}

@media (max-width: 760px) {
  .summary-strip {
    grid-template-columns: 1fr 1fr;
  }

  .summary-item {
    padding: 14px 16px;
  }

  .summary-item:nth-child(3) {
    border-left: none;
  }

  .summary-item:nth-child(n + 3) {
    border-top: 1px solid #eef3f9;
  }
}
</style>
