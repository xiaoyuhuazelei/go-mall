<script setup lang="ts">
import { useRouter } from 'vue-router'
import { Warning } from '@element-plus/icons-vue'

const router = useRouter()
</script>

<template>
  <div class="not-found">
    <div class="not-found__card">
      <span class="not-found__code">404</span>
      <span class="not-found__icon">
        <el-icon :size="30"><Warning /></el-icon>
      </span>
      <h1>这个页面走丢了</h1>
      <p>你访问的后台地址不存在，或者已经被移除。</p>
      <el-button type="primary" @click="router.push('/dashboard')">返回数据概览</el-button>
    </div>
  </div>
</template>

<style scoped>
.not-found {
  display: grid;
  min-height: calc(100vh - 180px);
  place-items: center;
}

.not-found__card {
  position: relative;
  width: min(100%, 520px);
  padding: 48px 36px;
  overflow: hidden;
  border: 1px solid var(--mall-border);
  border-radius: 24px;
  background:
    radial-gradient(circle at 90% 0%, rgba(37, 99, 235, 0.1), transparent 18rem),
    #fff;
  box-shadow: var(--mall-card-shadow);
  text-align: center;
}

.not-found__code {
  position: absolute;
  top: -30px;
  right: 18px;
  color: rgba(37, 99, 235, 0.055);
  font-size: 150px;
  font-weight: 850;
  letter-spacing: -0.08em;
  pointer-events: none;
}

.not-found__icon {
  position: relative;
  display: inline-grid;
  width: 62px;
  height: 62px;
  place-items: center;
  border-radius: 18px;
  color: #2f72e9;
  background: #edf4ff;
}

.not-found h1 {
  position: relative;
  margin-top: 20px;
  color: var(--mall-ink);
  font-size: 25px;
  font-weight: 760;
  letter-spacing: -0.035em;
}

.not-found p {
  position: relative;
  margin: 10px 0 24px;
  color: var(--mall-muted);
  font-size: 13px;
  line-height: 1.7;
}
</style>
