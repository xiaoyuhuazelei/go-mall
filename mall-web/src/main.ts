/**
 * 应用入口：装配 Pinia、路由与全局 401 处理。
 * 401 时先让 store 清理会话，再带着当前地址回到登录页，登录后可继续原流程。
 */
import { createApp } from 'vue'
import { createPinia } from 'pinia'
import './styles/main.css'
import App from './App.vue'
import router from './router'
import { useAuthStore } from '@/stores/auth'
import { UNAUTHORIZED_EVENT } from '@/utils/session'

const app = createApp(App)
const pinia = createPinia()

app.use(pinia)
app.use(router)

// 后端返回 401 时，清理会话并带着当前地址回到登录页。
window.addEventListener(UNAUTHORIZED_EVENT, () => {
  const auth = useAuthStore(pinia)
  auth.logout()
  const current = router.currentRoute.value
  if (current.name !== 'login') {
    void router.replace({ name: 'login', query: { redirect: current.fullPath } })
  }
})

app.mount('#app')
