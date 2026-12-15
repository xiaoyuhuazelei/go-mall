/**
 * 扩展 vue-router 的路由 meta 类型，让守卫和布局能按 meta 字段做统一判断。
 */
import 'vue-router'

declare module 'vue-router' {
  interface RouteMeta {
    /** 浏览器标题；afterEach 会拼上商城名称。 */
    title?: string
    /** 未登录时由路由守卫跳转到登录页，并带上当前地址。 */
    requiresAuth?: boolean
    /** 已登录用户访问时回到首页，用于登录/注册页。 */
    guestOnly?: boolean
    /** 使用不带商城页头、页脚和移动 Tab 的独立布局。 */
    bare?: boolean
  }
}

export {}
