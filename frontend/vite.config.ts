import { defineConfig, type Plugin } from 'vite'
import vue from '@vitejs/plugin-vue'
import AutoImport from 'unplugin-auto-import/vite'
import Components from 'unplugin-vue-components/vite'
import { ElementPlusResolver } from 'unplugin-vue-components/resolvers'
import { fileURLToPath, URL } from 'node:url'

// 仅开发模式：把环境变量 QUERYNEST_TOKEN 注入首页，配合 scripts/dev.sh 使用。
function devTokenPlugin(): Plugin {
  return {
    name: 'querynest-dev-token',
    apply: 'serve',
    transformIndexHtml(html) {
      return html.replace('__APP_TOKEN__', process.env.QUERYNEST_TOKEN || '')
    },
  }
}

export default defineConfig({
  plugins: [
    vue(),
    AutoImport({ resolvers: [ElementPlusResolver()], dts: 'src/auto-imports.d.ts' }),
    Components({ resolvers: [ElementPlusResolver()], dts: 'src/components.d.ts' }),
    devTokenPlugin(),
  ],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  build: {
    outDir: '../backend/internal/web/dist',
    emptyOutDir: true,
    target: 'es2020',
    chunkSizeWarningLimit: 8000,
  },
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:18080',
        changeOrigin: true,
        configure(proxy) {
          proxy.on('proxyReq', (req) => {
            req.setHeader('origin', 'http://127.0.0.1:18080')
          })
        },
      },
    },
  },
})
