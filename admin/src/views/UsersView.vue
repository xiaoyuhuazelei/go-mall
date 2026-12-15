<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh, Search, User } from '@element-plus/icons-vue'
import PageHeader from '@/components/PageHeader.vue'
import { fetchUsers, updateUserRole, updateUserStatus } from '@/api/users'
import type {
  AdminUser,
  UserQuery,
  UserRole,
  UserStatus,
} from '@/types/api'
import { USER_ROLE_META, USER_STATUS_META } from '@/utils/dict'
import { errorMessage, formatDateTime, formatNumber } from '@/utils/format'
import { useAuthStore } from '@/stores/auth'

const auth = useAuthStore()

const loading = ref(false)
const users = ref<AdminUser[]>([])
const total = ref(0)

const query = reactive({
  page: 1,
  size: 10,
  keyword: '',
  status: -1,
  role: -1,
})

const currentUserId = computed(() => auth.user?.id ?? 0)

function statusMeta(status: UserStatus) {
  return USER_STATUS_META[status]
}

function roleMeta(role: UserRole) {
  return USER_ROLE_META[role]
}

function initial(user: AdminUser): string {
  return (user.nickname || user.username || 'U').slice(0, 1).toUpperCase()
}

function buildParams(): UserQuery {
  const params: UserQuery = { page: query.page, size: query.size }
  const keyword = query.keyword.trim()
  if (keyword) params.keyword = keyword
  if (query.status === 0 || query.status === 1) {
    params.status = query.status as UserStatus
  }
  if (query.role === 0 || query.role === 1) {
    params.role = query.role as UserRole
  }
  return params
}

async function loadUsers() {
  loading.value = true
  try {
    const result = await fetchUsers(buildParams())
    users.value = result.list
    total.value = result.total
  } catch (error) {
    ElMessage.error(errorMessage(error, '加载用户失败'))
  } finally {
    loading.value = false
  }
}

function search() {
  query.page = 1
  void loadUsers()
}

function reset() {
  query.keyword = ''
  query.status = -1
  query.role = -1
  query.page = 1
  void loadUsers()
}

function handlePageChange(page: number) {
  query.page = page
  void loadUsers()
}

function handleSizeChange(size: number) {
  query.size = size
  query.page = 1
  void loadUsers()
}

function isCancel(error: unknown): boolean {
  return error === 'cancel' || error === 'close'
}

async function toggleStatus(user: AdminUser) {
  const nextStatus: UserStatus = user.status === 1 ? 0 : 1
  const action = nextStatus === 1 ? '启用' : '禁用'
  const warning =
    nextStatus === 1
      ? `启用后，用户「${user.username}」可以重新登录商城。`
      : `禁用后，用户「${user.username}」将无法登录，已登录的管理员也会立即失去后台访问权限。`
  try {
    await ElMessageBox.confirm(warning, `${action}用户`, {
      type: 'warning',
      confirmButtonText: `确认${action}`,
      cancelButtonText: '取消',
    })
  } catch (error) {
    if (isCancel(error)) return
    throw error
  }

  try {
    await updateUserStatus(user.id, nextStatus)
    ElMessage.success(`用户已${action}`)
    void loadUsers()
  } catch (error) {
    ElMessage.error(errorMessage(error, `用户${action}失败`))
  }
}

async function toggleRole(user: AdminUser) {
  const nextRole: UserRole = user.role === 1 ? 0 : 1
  const action = nextRole === 1 ? '设为管理员' : '取消管理员'
  const warning =
    nextRole === 1
      ? `用户「${user.username}」成为管理员后，将拥有后台全部管理权限。`
      : `取消管理员后，用户「${user.username}」将无法访问管理后台。`
  try {
    await ElMessageBox.confirm(warning, action, {
      type: 'warning',
      confirmButtonText: `确认${action}`,
      cancelButtonText: '取消',
    })
  } catch (error) {
    if (isCancel(error)) return
    throw error
  }

  try {
    await updateUserRole(user.id, nextRole)
    ElMessage.success(nextRole === 1 ? '已授予管理员权限' : '已取消管理员权限')
    void loadUsers()
  } catch (error) {
    ElMessage.error(errorMessage(error, `${action}失败`))
  }
}

onMounted(loadUsers)
</script>

<template>
  <div class="users-page">
    <PageHeader
      eyebrow="MEMBERS"
      title="用户管理"
      description="查看注册用户并管理账号状态与管理员角色。角色与禁用在服务端按请求校验，变更立即生效。"
    >
      <template #actions>
        <el-button :icon="Refresh" @click="loadUsers">刷新</el-button>
      </template>
    </PageHeader>

    <section class="filter-card">
      <el-form :model="query" class="filter-form" @submit.prevent="search">
        <el-form-item label="关键词">
          <el-input
            v-model="query.keyword"
            placeholder="用户名 / 昵称 / 邮箱"
            :prefix-icon="Search"
            clearable
            maxlength="32"
            style="width: 250px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="账号状态">
          <el-select v-model="query.status" style="width: 132px">
            <el-option label="全部状态" :value="-1" />
            <el-option label="正常" :value="1" />
            <el-option label="已禁用" :value="0" />
          </el-select>
        </el-form-item>
        <el-form-item label="用户角色">
          <el-select v-model="query.role" style="width: 132px">
            <el-option label="全部角色" :value="-1" />
            <el-option label="管理员" :value="1" />
            <el-option label="普通用户" :value="0" />
          </el-select>
        </el-form-item>
        <el-form-item class="filter-actions">
          <el-button type="primary" :icon="Search" native-type="submit">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </section>

    <section class="table-card">
      <el-table v-loading="loading" :data="users" row-key="id" empty-text="暂无符合条件的用户">
        <el-table-column label="用户" min-width="235">
          <template #default="{ row }">
            <div class="user-cell">
              <span class="avatar" :class="{ 'avatar--admin': row.role === 1 }">
                {{ initial(row) }}
              </span>
              <div class="user-copy">
                <div class="user-name">
                  <strong class="mall-ellipsis">{{ row.nickname || row.username }}</strong>
                  <span v-if="row.id === currentUserId" class="self-tag">当前账号</span>
                </div>
                <span>{{ row.username }} · ID #{{ row.id }}</span>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="邮箱" min-width="190">
          <template #default="{ row }">
            <span :class="row.email ? 'user-email' : 'mall-muted'">{{ row.email || '未绑定' }}</span>
          </template>
        </el-table-column>

        <el-table-column label="角色" width="110">
          <template #default="{ row }">
            <el-tag :type="roleMeta(row.role).tag" effect="light" size="small">
              {{ roleMeta(row.role).label }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="statusMeta(row.status).tag" effect="light" size="small">
              {{ statusMeta(row.status).label }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="注册时间" width="170">
          <template #default="{ row }">
            <span class="mall-muted">{{ formatDateTime(row.created_at) }}</span>
          </template>
        </el-table-column>

        <el-table-column label="操作" width="210" fixed="right">
          <template #default="{ row }">
            <span v-if="row.id === currentUserId" class="self-hint">
              <el-icon><User /></el-icon>
              当前登录账号
            </span>
            <template v-else>
              <el-button
                link
                :type="row.status === 1 ? 'warning' : 'success'"
                @click="toggleStatus(row)"
              >
                {{ row.status === 1 ? '禁用' : '启用' }}
              </el-button>
              <el-button link type="primary" @click="toggleRole(row)">
                {{ row.role === 1 ? '取消管理员' : '设为管理员' }}
              </el-button>
            </template>
          </template>
        </el-table-column>
      </el-table>

      <div class="table-foot">
        <span class="table-count">共 {{ formatNumber(total) }} 位用户</span>
        <el-pagination
          v-model:current-page="query.page"
          v-model:page-size="query.size"
          :total="total"
          :page-sizes="[10, 20, 50]"
          layout="sizes, prev, pager, next, jumper"
          background
          @current-change="handlePageChange"
          @size-change="handleSizeChange"
        />
      </div>
    </section>
  </div>
</template>

<style scoped>
.users-page {
  min-width: 0;
}

.filter-card {
  margin-bottom: 16px;
  padding: 17px 20px 2px;
  border: 1px solid var(--mall-border);
  border-radius: 17px;
  background: #fff;
  box-shadow: 0 8px 24px rgba(20, 39, 72, 0.035);
}

.filter-form {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 0 6px;
}

.filter-form :deep(.el-form-item) {
  margin-right: 14px;
  margin-bottom: 15px;
}

.filter-form :deep(.el-form-item__label) {
  color: #69778c;
  font-size: 12px;
}

.filter-actions {
  margin-left: auto;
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

.user-cell {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 11px;
}

.avatar {
  display: grid;
  width: 38px;
  height: 38px;
  flex: none;
  place-items: center;
  border-radius: 12px;
  color: #4d6e9e;
  background: linear-gradient(135deg, #e7f0ff, #f2f8ff);
  font-size: 13px;
  font-weight: 700;
}

.avatar--admin {
  color: #fff;
  background: linear-gradient(135deg, #2563eb, #0ea5e9);
  box-shadow: 0 7px 16px rgba(37, 99, 235, 0.22);
}

.user-copy {
  display: flex;
  min-width: 0;
  flex-direction: column;
  gap: 4px;
}

.user-name {
  display: flex;
  min-width: 0;
  align-items: center;
  gap: 7px;
}

.user-name strong {
  max-width: 190px;
  color: #2d3b52;
  font-size: 12.5px;
  font-weight: 650;
}

.user-copy > span {
  color: #98a5b7;
  font-size: 10.5px;
}

.self-tag {
  flex: none;
  padding: 2px 6px;
  border-radius: 999px;
  color: #3170dc;
  background: #edf4ff;
  font-size: 9px;
  font-weight: 600;
}

.user-email {
  color: #5c6c84;
  font-size: 11.5px;
}

.self-hint {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: #9aa7b8;
  font-size: 11px;
}

.table-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 15px 18px;
  border-top: 1px solid #eff3f9;
}

.table-count {
  color: #8b98aa;
  font-size: 11.5px;
  white-space: nowrap;
}

.table-foot :deep(.el-pagination) {
  flex-wrap: wrap;
  justify-content: flex-end;
  row-gap: 6px;
}

@media (max-width: 900px) {
  .filter-form {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 0 12px;
  }

  .filter-form :deep(.el-form-item) {
    margin-right: 0;
  }

  .filter-form :deep(.el-form-item__content),
  .filter-form :deep(.el-input),
  .filter-form :deep(.el-select) {
    width: 100% !important;
  }

  .filter-actions {
    grid-column: 1 / -1;
    margin-left: 0;
  }
}

@media (max-width: 700px) {
  .filter-form {
    grid-template-columns: 1fr;
  }

  .table-foot {
    align-items: flex-start;
    flex-direction: column;
  }

  .table-foot :deep(.el-pagination) {
    justify-content: flex-start;
  }
}
</style>
