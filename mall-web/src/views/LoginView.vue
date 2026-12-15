<script setup lang="ts">
/**
 * 登录页：表单校验、登录并跳回 redirect。
 * redirect 只接受站内路径（safeRedirect），注册链接会原样带上它。
 */
import { computed, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { getErrorMessage } from '@/api/http'
import AppIcon from '@/components/AppIcon.vue'
import AuthShell from '@/components/AuthShell.vue'
import { useAuthStore } from '@/stores/auth'
import { useToastStore } from '@/stores/toast'
import { redirectLinkQuery, safeRedirect } from '@/utils/redirect'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const toast = useToastStore()

const form = reactive({
  username: typeof route.query.username === 'string' ? route.query.username : '',
  password: '',
})
const errors = reactive({
  username: '',
  password: '',
})
const submitError = ref('')
const submitting = ref(false)
const showPassword = ref(false)

// redirect 只允许站内路径，登录后回到用户原本想去的页面。
const destination = computed(() => safeRedirect(route.query.redirect))
const registerLink = computed(() => ({
  name: 'register',
  query: redirectLinkQuery(route.query.redirect),
}))

function validate(): boolean {
  errors.username = ''
  errors.password = ''

  const username = form.username.trim()
  if (!username) {
    errors.username = '请输入用户名'
  } else if (username.length < 3) {
    errors.username = '用户名至少需要 3 个字符'
  }

  if (!form.password) {
    errors.password = '请输入密码'
  } else if (form.password.length < 6) {
    errors.password = '密码至少需要 6 个字符'
  }

  return !errors.username && !errors.password
}

async function submit(): Promise<void> {
  submitError.value = ''
  if (submitting.value) return
  if (!validate()) return

  submitting.value = true
  try {
    await auth.login({
      username: form.username.trim(),
      password: form.password,
    })
    toast.success(`欢迎回来，${auth.displayName}`)
    await router.replace(destination.value)
  } catch (err) {
    submitError.value = getErrorMessage(err)
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <AuthShell
    eyebrow="Welcome back"
    title="欢迎回来"
    description="登录后可以继续逛购物车、提交订单，也能随时查看每一笔订单的状态。"
  >
    <form class="auth-form" novalidate @submit.prevent="submit">
      <div class="field">
        <label class="field__label" for="login-username">用户名</label>
        <input
          id="login-username"
          v-model="form.username"
          class="input"
          :class="{ 'is-invalid': errors.username }"
          type="text"
          maxlength="32"
          autocomplete="username"
          placeholder="输入你的用户名"
          autofocus
          @input="errors.username = ''"
        />
        <span v-if="errors.username" class="field__error">{{ errors.username }}</span>
      </div>

      <div class="field">
        <label class="field__label" for="login-password">密码</label>
        <div class="secret-field">
          <input
            id="login-password"
            v-model="form.password"
            class="input"
            :class="{ 'is-invalid': errors.password }"
            :type="showPassword ? 'text' : 'password'"
            maxlength="32"
            autocomplete="current-password"
            placeholder="输入登录密码"
            @input="errors.password = ''"
          />
          <button
            type="button"
            class="secret-field__toggle"
            :aria-label="showPassword ? '隐藏密码' : '显示密码'"
            @click="showPassword = !showPassword"
          >
            {{ showPassword ? '隐藏' : '显示' }}
          </button>
        </div>
        <span v-if="errors.password" class="field__error">{{ errors.password }}</span>
      </div>

      <p v-if="submitError" class="notice notice--error auth-form__error">
        {{ submitError }}
      </p>

      <button type="submit" class="btn btn--primary btn--lg btn--block" :disabled="submitting">
        {{ submitting ? '正在登录…' : '登录' }}
        <AppIcon v-if="!submitting" name="arrow-right" :size="17" />
      </button>

      <p v-if="destination !== '/'" class="auth-form__hint">
        登录后会回到你刚才正在浏览的页面。
      </p>
    </form>

    <template #footer>
      还没有账号？
      <RouterLink :to="registerLink" class="text-link">创建一个</RouterLink>
    </template>
  </AuthShell>
</template>

<style scoped>
.auth-form {
  display: grid;
  gap: 1rem;
  margin-top: 1.35rem;
}

.auth-form__error {
  margin: 0;
}

.auth-form__hint {
  color: var(--ink-3);
  font-size: 0.7rem;
  line-height: 1.6;
  text-align: center;
}

.secret-field {
  position: relative;
}

.secret-field .input {
  padding-right: 4.4rem;
}

.secret-field__toggle {
  position: absolute;
  top: 50%;
  right: 0.65rem;
  padding: 0.3rem 0.4rem;
  border: 0;
  border-radius: 0.45rem;
  color: var(--ink-3);
  background: transparent;
  font-size: 0.7rem;
  font-weight: 600;
  transform: translateY(-50%);
  transition:
    color 0.2s ease,
    background 0.2s ease;
}

.secret-field__toggle:hover {
  color: var(--accent);
  background: var(--accent-soft);
}
</style>
