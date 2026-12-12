import { resolve } from 'node:path';
import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

export default defineConfig({
  plugins: [react()],
  build: { outDir: resolve('dist/frontend'), emptyOutDir: true },
  server: {
    host: '127.0.0.1', port: 23110,
    proxy: Object.fromEntries(['/api', '/health'].map((path) => [path, {
      target: 'http://127.0.0.1:23100',
      configure(proxy) {
        proxy.on('proxyReq', (request) => {
          if (request.hasHeader('origin')) request.setHeader('Origin', 'http://localhost:23100');
        });
      },
    }])),
  },
});
