import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

export default defineConfig({
  plugins: [svelte()],
  build: {
    // The Go server embeds this folder into its binary (server/internal/webui).
    outDir: '../server/internal/webui/dist',
    emptyOutDir: true,
    assetsDir: 'assets',
  },
  server: {
    // `npm run dev` talks to a Hamstr server running on the default port.
    proxy: { '/api': 'http://localhost:4267' },
  },
});
