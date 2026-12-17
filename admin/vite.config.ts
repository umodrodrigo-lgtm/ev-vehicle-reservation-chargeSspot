import path from 'node:path';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

// Where the built admin panel is served. ADMIN_BASE=/ for its own domain (e.g. admin.chargespot.limogo.xyz,
// which proxies /api and /ws to the API); /admin/ when it lives under the website. The installers set it.
const base = process.env.ADMIN_BASE || '/';
if (!/^\/([\w-]+\/)*$/.test(base)) throw new Error(`ADMIN_BASE must start and end with "/" (got ${base})`);

export default defineConfig(() => ({
  base,
  plugins: [react()],
  resolve: {
    alias: { '@': path.resolve(__dirname, './src') },
    dedupe: ['react', 'react-dom'],
  },
  server: {
    port: 5174,
    strictPort: true,
    proxy: {
      '/api': 'http://localhost:4000',
      '/ws': { target: 'ws://localhost:4000', ws: true },
    },
  },
}));
