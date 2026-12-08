import react from '@vitejs/plugin-react'
import { defineConfig, loadEnv } from 'vite'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  return {
    plugins: [react()],
    server: {
      ...(env.VITE_USE_POLLING === 'true' ? { watch: { usePolling: true } } : {}),
      proxy: {
        '/api/v1': {
          target: env.VITE_API_PROXY_TARGET || 'http://localhost:8080',
          changeOrigin: true,
          rewrite: (path) => path.replace(/^\/api\/v1/, ''),
          cookiePathRewrite: { '/auth': '/api/v1/auth' },
        },
      },
    },
  }
})
