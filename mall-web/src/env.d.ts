/**
 * Vite 环境变量与单文件组件的类型声明。
 */
/// <reference types="vite/client" />

declare module '*.vue' {
  import type { DefineComponent } from 'vue'
  const component: DefineComponent<Record<string, unknown>, Record<string, unknown>, unknown>
  export default component
}

interface ImportMetaEnv {
  readonly VITE_API_BASE_URL?: string
  readonly VITE_API_PROXY_TARGET?: string
  readonly VITE_BASE_PATH?: string
  readonly VITE_MOCK_PAY_ENABLED?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
