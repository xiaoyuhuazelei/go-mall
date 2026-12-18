/**
 * Vite 配置：本地开发用根路径 /，生产构建用 /mall/，开发与预览都把 /api 代理到后端。
 * VITE_BASE_PATH 可覆盖部署路径，方便脱离 Compose 时适配其它前缀。
 */
import { fileURLToPath, URL } from 'node:url'
import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const apiTarget = env.VITE_API_PROXY_TARGET || 'http://127.0.0.1:8080'
  // 本地开发默认显示模拟支付；生产构建默认隐藏，只有明确传 true 才展示。
  const mockPayEnabled = env.VITE_MOCK_PAY_ENABLED || (mode === 'production' ? 'false' : 'true')

  return {
    // 生产构建默认部署在 /mall/；本地开发仍使用根路径，方便直接打开 5174。
    // 如需覆盖路径，可设置 VITE_BASE_PATH。
    base: env.VITE_BASE_PATH || (mode === 'production' ? '/mall/' : '/'),
    plugins: [vue()],
    resolve: {
      alias: {
        '@': fileURLToPath(new URL('./src', import.meta.url)),
      },
    },
    server: {
      host: '0.0.0.0',
      port: 5174,
      proxy: {
        '/api': {
          target: apiTarget,
          changeOrigin: true,
        },
      },
    },
    preview: {
      host: '0.0.0.0',
      port: 4174,
      proxy: {
        '/api': {
          target: apiTarget,
          changeOrigin: true,
        },
      },
    },
    define: {
      'import.meta.env.VITE_MOCK_PAY_ENABLED': JSON.stringify(mockPayEnabled),
    },
    build: {
      outDir: 'dist',
      sourcemap: false,
    },
  }
})
