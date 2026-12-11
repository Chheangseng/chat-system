import { fileURLToPath, URL } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import { defineConfig, loadEnv } from 'vite'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const apiTarget = env.VITE_API_BASE_URL
  const wsTarget = apiTarget ? apiTarget.replace(/^http/, 'ws') : undefined

  return {
    plugins: [vue(), tailwindcss()],
    resolve: {
      alias: {
        '@': fileURLToPath(new URL('./src', import.meta.url)),
      },
    },
    server: {
      port: 5173,
      proxy: apiTarget
        ? {
            '/api': {
              target: apiTarget,
              changeOrigin: true,
            },
            '/health': {
              target: apiTarget,
              changeOrigin: true,
            },
            '/ws': {
              target: wsTarget ?? apiTarget,
              ws: true,
            },
          }
        : undefined,
    },
  }
})
