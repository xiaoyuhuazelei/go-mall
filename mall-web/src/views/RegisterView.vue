<script setup lang="ts">
/**
 * 注册页：创建账号后自动登录；若注册成功但自动登录失败，转到登录页并回填用户名。
 * 用户名/密码校验规则与后端注册接口保持一致，避免无效请求。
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
  username: '',
  nickname: '',
  email: '',
  password: '',
  confirmPassword: '',
})
const errors = reactive({
  username: '',
  nickname: '',
  email: '',
  password: '',
  confirmPassword: '',
})
const submitError = ref('')
const submitting = ref(false)
const showPassword = ref(false)

const destination = computed(() => safeRedirect(route.query.redirect))
const loginLink = computed(() => ({
  name: 'login',
  query: redirectLinkQuery(route.query.redirect),
}))

function validate(): boolean {
  errors.username = ''
  errors.nickname = ''
  errors.email = ''
  errors.password = ''
  errors.confirmPassword = ''

  const username = form.username.trim()
  if (!username) {
    errors.username = '请设置一个用户名'
  } else if (username.length < 3 || username.length > 32) {
    errors.username = '用户名需要 3 到 32 个字符'
  } else if (!/^[a-zA-Z0-9]+$/.test(username)) {
    errors.username = '用户名只能包含字母和数字'
  }

  const nickname = form.nickname.trim()
  if (nickname.length > 32) {
    errors.nickname = '昵称不能超过 32 个字符'
  }

  const email = form.email.trim()
  if (email && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) {
    errors.email = '请填写正确的邮箱地址'
  } else if (email.length > 64) {
    errors.email = '邮箱地址不能超过 64 个字符'
  }

  if (!form.password) {
    errors.password = '请设置登录密码'
  } else if (form.password.length < 6) {
    errors.password = '密码至少需要 6 个字符'
  } else if (form.password.length > 32) {
    errors.password = '密码不能超过 32 个字符'
  }

  if (!form.confirmPassword) {
    errors.confirmPassword = '请再输入一次密码'
  } else if (form.confirmPassword !== form.password) {
    errors.confirmPassword = '两次输入的密码不一致'
  }

  return (
    !errors.username &&
    !errors.nickname &&
    !errors.email &&
    !errors.password &&
    !errors.confirmPassword
  )
}

async function submit(): Promise<void> {
  submitError.value = ''
  if (submitting.value) return
  if (!validate()) return

  const username = form.username.trim()
  const password = form.password
  // 记录注册是否已成功：失败发生在登录阶段时不能再提示「注册失败」，否则用户会重复注册。
  let registered = false
  submitting.value = true

  try {
    await auth.register({
      username,
      password,
      nickname: form.nickname.trim() || undefined,
      email: form.email.trim() || undefined,
    })
    registered = true
    await auth.login({ username, password })
    toast.success('注册成功，欢迎加入 MALL 选物')
    await router.replace(destination.value)
  } catch (err) {
    if (registered) {
      // 注册已落库但自动登录失败：转到登录页并预填用户名，不让用户重复提交注册。
      toast.info('账号已创建，请使用刚才的用户名和密码登录')
      await router.replace({
        name: 'login',
        query: {
          ...redirectLinkQuery(route.query.redirect),
          username,
        },
      })
    } else {
      submitError.value = getErrorMessage(err)
    }
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <AuthShell
    eyebrow="Join the select"
    title="加入选物"
    description="创建属于你的账号，把喜欢的东西放进购物车，慢慢挑，认真选。"
  >
    <form class="auth-form" novalidate @submit.prevent="submit">
      <div class="field">
        <label class="field__label" for="register-username">用户名</label>
        <input
          id="register-username"
          v-model="form.username"
          class="input"
          :class="{ 'is-invalid': errors.username }"
          type="text"
          maxlength="32"
          autocomplete="username"
          placeholder="3-32 位字母或数字"
          autofocus
          @input="errors.username = ''"
        />
        <span v-if="errors.username" class="field__error">{{ errors.username }}</span>
      </div>

      <div class="field">
        <label class="field__label" for="register-nickname">昵称（选填）</label>
        <input
          id="register-nickname"
          v-model="form.nickname"
          class="input"
          :class="{ 'is-invalid': errors.nickname }"
          type="text"
          maxlength="32"
          autocomplete="nickname"
          placeholder="想让我们怎么称呼你"
          @input="errors.nickname = ''"
        />
        <span v-if="errors.nickname" class="field__error">{{ errors.nickname }}</span>
      </div>

      <div class="field">
        <label class="field__label" for="register-email">邮箱（选填）</label>
        <input
          id="register-email"
          v-model="form.email"
          class="input"
          :class="{ 'is-invalid': errors.email }"
          type="email"
          maxlength="64"
          autocomplete="email"
          placeholder="名字@example.com"
          @input="errors.email = ''"
        />
        <span v-if="errors.email" class="field__error">{{ errors.email }}</span>
      </div>

      <div class="auth-form__row">
        <div class="field">
          <label class="field__label" for="register-password">密码</label>
          <div class="secret-field">
            <input
              id="register-password"
              v-model="form.password"
              class="input"
              :class="{ 'is-invalid': errors.password }"
              :type="showPassword ? 'text' : 'password'"
              maxlength="32"
              autocomplete="new-password"
              placeholder="至少 6 个字符"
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

        <div class="field">
          <label class="field__label" for="register-confirm">确认密码</label>
          <input
            id="register-confirm"
            v-model="form.confirmPassword"
            class="input"
            :class="{ 'is-invalid': errors.confirmPassword }"
            :type="showPassword ? 'text' : 'password'"
            maxlength="32"
            autocomplete="new-password"
            placeholder="再输入一次密码"
            @input="errors.confirmPassword = ''"
          />
          <span v-if="errors.confirmPassword" class="field__error">{{ errors.confirmPassword }}</span>
        </div>
      </div>

      <p v-if="submitError" class="notice notice--error auth-form__error">
        {{ submitError }}
      </p>

      <button type="submit" class="btn btn--primary btn--lg btn--block" :disabled="submitting">
        {{ submitting ? '正在创建账号…' : '创建账号' }}
        <AppIcon v-if="!submitting" name="arrow-right" :size="17" />
      </button>

      <p class="auth-form__hint">
        注册成功后会自动登录，并回到你刚才正在浏览的页面。
      </p>
    </form>

    <template #footer>
      已经有账号？
      <RouterLink :to="loginLink" class="text-link">去登录</RouterLink>
    </template>
  </AuthShell>
</template>

<style scoped>
.auth-form {
  display: grid;
  gap: 0.9rem;
  margin-top: 1.35rem;
}

.auth-form__row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 0.8rem;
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
  padding-right: 3.9rem;
}

.secret-field__toggle {
  position: absolute;
  top: 50%;
  right: 0.6rem;
  padding: 0.3rem 0.35rem;
  border: 0;
  border-radius: 0.45rem;
  color: var(--ink-3);
  background: transparent;
  font-size: 0.68rem;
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

@media (max-width: 520px) {
  .auth-form__row {
    grid-template-columns: 1fr;
  }
}
</style>
