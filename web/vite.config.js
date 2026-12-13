import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// base 用相对路径：构建产物要被 Go embed 进二进制，
// 从任何挂载路径打开都必须能找到资源（需求 C1/C3：应用无状态、可迁移）。
export default defineConfig({
  plugins: [vue()],
  base: './',
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
  server: {
    port: 5173,
    // 开发时把 API 代理到本地 Go 服务，避免跨域配置。
    proxy: {
      '/api': 'http://127.0.0.1:8080',
    },
  },
})
