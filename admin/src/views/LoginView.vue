<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import {
  ArrowRight,
  CircleCheck,
  Lock,
  ShoppingBag,
  UserFilled,
} from '@element-plus/icons-vue'
import { useAuthStore } from '@/stores/auth'
import type { LoginPayload } from '@/types/api'
import { errorMessage } from '@/utils/format'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()

const formRef = ref<FormInstance>()
const loading = ref(false)

const form = reactive<LoginPayload>({
  username: '',
  password: '',
})

const rules: FormRules = {
  username: [
    { required: true, message: '请输入用户名', trigger: 'blur' },
    { min: 3, max: 32, message: '用户名长度为 3~32 位', trigger: 'blur' },
  ],
  password: [
    { required: true, message: '请输入密码', trigger: 'blur' },
    { min: 6, max: 32, message: '密码长度为 6~32 位', trigger: 'blur' },
  ],
}

const features = [
  '商品与分类在同一棵树上维护',
  '订单全链路状态一眼可见',
  '用户角色与启停即时生效',
]

function targetPath(): string {
  const raw = route.query.redirect
  return typeof raw === 'string' && raw.startsWith('/') && !raw.startsWith('//') ? raw : '/dashboard'
}

async function submit() {
  if (loading.value) return
  const valid = await formRef.value?.validate().catch(() => false)
  if (!valid) return

  loading.value = true
  try {
    await auth.login(form)
    ElMessage.success(`欢迎回来，${auth.displayName}`)
    await router.replace(targetPath())
  } catch (error) {
    ElMessage.error(errorMessage(error, '登录失败，请检查账号和密码'))
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="login-page">
    <section class="showcase">
      <div class="showcase__glow showcase__glow--one" />
      <div class="showcase__glow showcase__glow--two" />

      <header class="showcase__brand">
        <span class="brand-mark">
          <el-icon :size="22"><ShoppingBag /></el-icon>
        </span>
        <span class="brand-copy">
          <strong>Mall Admin</strong>
          <small>Go Mall 运营管理后台</small>
        </span>
      </header>

      <div class="showcase__body">
        <p class="showcase__eyebrow">OPERATIONS CONSOLE</p>
        <h1>
          把商城的每一次
          <span>变化</span>
          <br />
          握在手里。
        </h1>
        <p class="showcase__lead">
          商品、分类、订单与用户，一套界面集中管理。后台直接复用商城后端的管理员权限体系，
          角色变更与账号禁用即时生效。
        </p>

        <ul class="feature-list">
          <li v-for="item in features" :key="item">
            <el-icon><CircleCheck /></el-icon>
            <span>{{ item }}</span>
          </li>
        </ul>
      </div>

      <footer class="showcase__foot">
        <span>Go 1.22 · Gin · GORM</span>
        <span>Operations · 2026</span>
      </footer>
    </section>

    <section class="login-panel">
      <div class="mobile-brand">
        <span class="brand-mark">
          <el-icon :size="20"><ShoppingBag /></el-icon>
        </span>
        <span class="brand-copy">
          <strong>Mall Admin</strong>
          <small>商城运营管理后台</small>
        </span>
      </div>

      <div class="login-card">
        <div class="login-card__head">
          <p class="eyebrow">管理员登录</p>
          <h2>欢迎回来</h2>
          <p>请使用已授予管理员角色的账号进入运营后台。</p>
        </div>

        <el-form ref="formRef" :model="form" :rules="rules" size="large" @submit.prevent="submit">
          <el-form-item prop="username">
            <el-input
              v-model="form.username"
              placeholder="管理员用户名"
              :prefix-icon="UserFilled"
              autocomplete="username"
              clearable
              @keyup.enter="submit"
            />
          </el-form-item>

          <el-form-item prop="password">
            <el-input
              v-model="form.password"
              type="password"
              placeholder="登录密码"
              :prefix-icon="Lock"
              autocomplete="current-password"
              show-password
              @keyup.enter="submit"
            />
          </el-form-item>

          <el-button class="login-submit" type="primary" size="large" :loading="loading" @click="submit">
            <span>进入管理后台</span>
            <el-icon v-if="!loading"><ArrowRight /></el-icon>
          </el-button>
        </el-form>

        <div class="login-note">
          <span class="login-note__dot" />
          仅管理员可访问，登录状态有效期 24 小时
        </div>
      </div>

      <p class="login-foot">© 2026 Go Mall. 管理后台仅限授权运营人员使用。</p>
    </section>
  </div>
</template>

<style scoped>
.login-page {
  display: grid;
  min-height: 100vh;
  grid-template-columns: minmax(0, 1.1fr) minmax(430px, 0.9fr);
  background: #f6f9fd;
}

.showcase {
  position: relative;
  display: flex;
  min-height: 100vh;
  flex-direction: column;
  overflow: hidden;
  padding: 34px clamp(34px, 5vw, 76px) 28px;
  color: #eaf2ff;
  background:
    linear-gradient(130deg, rgba(4, 14, 29, 0.3), transparent 48%),
    linear-gradient(150deg, #071424 0%, #0d2340 55%, #0d3764 100%);
}

.showcase::before {
  position: absolute;
  inset: 0;
  background-image:
    linear-gradient(rgba(112, 168, 255, 0.06) 1px, transparent 1px),
    linear-gradient(90deg, rgba(112, 168, 255, 0.06) 1px, transparent 1px);
  background-size: 56px 56px;
  content: '';
  mask-image: linear-gradient(to bottom right, black, transparent 76%);
  pointer-events: none;
}

.showcase__glow {
  position: absolute;
  border-radius: 50%;
  filter: blur(2px);
  pointer-events: none;
}

.showcase__glow--one {
  top: 12%;
  right: -120px;
  width: 420px;
  height: 420px;
  border: 1px solid rgba(105, 188, 255, 0.18);
  box-shadow:
    0 0 0 64px rgba(67, 151, 255, 0.04),
    0 0 0 132px rgba(67, 151, 255, 0.025);
}

.showcase__glow--two {
  bottom: -160px;
  left: -120px;
  width: 380px;
  height: 380px;
  background: radial-gradient(circle, rgba(24, 116, 220, 0.28), transparent 70%);
}

.showcase__brand,
.showcase__body,
.showcase__foot {
  position: relative;
  z-index: 1;
}

.showcase__brand {
  display: flex;
  align-items: center;
  gap: 12px;
}

.brand-mark {
  display: grid;
  width: 42px;
  height: 42px;
  flex: none;
  place-items: center;
  border: 1px solid rgba(255, 255, 255, 0.2);
  border-radius: 13px;
  color: #fff;
  background: linear-gradient(135deg, #2f75ff, #19bde0);
  box-shadow: 0 12px 30px rgba(21, 111, 236, 0.35);
}

.brand-copy {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.brand-copy strong {
  color: #f7fbff;
  font-size: 16px;
  font-weight: 750;
  letter-spacing: -0.01em;
}

.brand-copy small {
  color: #8398b5;
  font-size: 10.5px;
  letter-spacing: 0.03em;
}

.showcase__body {
  max-width: 600px;
  margin: auto 0;
  padding: 70px 0 60px;
}

.showcase__eyebrow {
  margin-bottom: 18px;
  color: #64b6ff;
  font-size: 11px;
  font-weight: 800;
  letter-spacing: 0.2em;
}

.showcase__body h1 {
  color: #f5f9ff;
  font-size: clamp(38px, 4.7vw, 62px);
  font-weight: 760;
  letter-spacing: -0.055em;
  line-height: 1.18;
}

.showcase__body h1 span {
  color: #6ec5ff;
}

.showcase__lead {
  max-width: 480px;
  margin-top: 22px;
  color: #9db0ca;
  font-size: 14px;
  line-height: 1.9;
}

.feature-list {
  display: flex;
  flex-direction: column;
  gap: 13px;
  margin-top: 34px;
}

.feature-list li {
  display: flex;
  align-items: center;
  gap: 10px;
  color: #c9d8eb;
  font-size: 13px;
}

.feature-list .el-icon {
  flex: none;
  color: #54d5b0;
  font-size: 17px;
}

.showcase__foot {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  color: #667d9b;
  font-size: 10.5px;
  letter-spacing: 0.06em;
}

.login-panel {
  display: flex;
  min-height: 100vh;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 48px clamp(26px, 5vw, 82px);
  background:
    radial-gradient(circle at 88% 12%, rgba(37, 99, 235, 0.09), transparent 22rem),
    radial-gradient(circle at 3% 92%, rgba(14, 165, 233, 0.07), transparent 22rem),
    #f6f9fd;
}

.mobile-brand {
  display: none;
  align-items: center;
  gap: 11px;
  width: 100%;
  max-width: 440px;
  margin-bottom: 28px;
}

.mobile-brand .brand-mark {
  width: 38px;
  height: 38px;
  border-radius: 12px;
}

.mobile-brand .brand-copy strong {
  color: var(--mall-ink);
}

.mobile-brand .brand-copy small {
  color: var(--mall-muted);
}

.login-card {
  width: 100%;
  max-width: 440px;
  padding: 38px 38px 30px;
  border: 1px solid rgba(225, 233, 245, 0.9);
  border-radius: 24px;
  background: rgba(255, 255, 255, 0.92);
  box-shadow: 0 30px 80px rgba(18, 43, 86, 0.1);
  backdrop-filter: blur(12px);
}

.login-card__head {
  margin-bottom: 28px;
}

.eyebrow {
  margin-bottom: 10px;
  color: var(--mall-blue);
  font-size: 11px;
  font-weight: 800;
  letter-spacing: 0.16em;
}

.login-card__head h2 {
  color: var(--mall-ink);
  font-size: 30px;
  font-weight: 760;
  letter-spacing: -0.04em;
}

.login-card__head p:last-child {
  margin-top: 10px;
  color: var(--mall-muted);
  font-size: 13px;
  line-height: 1.75;
}

.login-card :deep(.el-form-item) {
  margin-bottom: 18px;
}

.login-card :deep(.el-input__wrapper) {
  min-height: 48px;
  padding: 0 14px;
  border-radius: 11px;
  box-shadow: 0 0 0 1px #e4ebf5 inset;
}

.login-card :deep(.el-input__wrapper.is-focus) {
  box-shadow:
    0 0 0 1px var(--mall-blue) inset,
    0 0 0 4px rgba(37, 99, 235, 0.08);
}

.login-card :deep(.el-input__prefix) {
  margin-right: 5px;
  color: #9ba9bd;
}

.login-submit {
  display: flex;
  width: 100%;
  height: 49px;
  align-items: center;
  justify-content: center;
  gap: 7px;
  margin-top: 8px;
  border-radius: 11px;
  font-size: 14px;
  font-weight: 650;
}

.login-note {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  margin-top: 22px;
  color: #8b98ab;
  font-size: 11.5px;
}

.login-note__dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: #10b981;
  box-shadow: 0 0 0 4px rgba(16, 185, 129, 0.1);
}

.login-foot {
  margin-top: 24px;
  color: #9aa7ba;
  font-size: 11px;
  text-align: center;
}

@media (max-width: 900px) {
  .login-page {
    display: block;
  }

  .showcase {
    display: none;
  }

  .login-panel {
    justify-content: flex-start;
    padding: 30px 20px 26px;
  }

  .mobile-brand {
    display: flex;
  }

  .login-card {
    padding: 30px 24px 26px;
    border-radius: 20px;
  }
}

@media (max-width: 420px) {
  .login-panel {
    padding-right: 14px;
    padding-left: 14px;
  }

  .login-card {
    padding-right: 20px;
    padding-left: 20px;
  }

  .login-card__head h2 {
    font-size: 26px;
  }
}
</style>
