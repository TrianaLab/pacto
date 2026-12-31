// The UI goldens harness (redesign spec 6.5): e2e-goldens/index.html served with the app's Svelte plugin, so the
// harness mounts the app's own components over its own stylesheet. Served only; nothing is built from it.
import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

export default defineConfig({
  root: 'e2e-goldens',
  publicDir: false,
  plugins: [svelte()],
  server: { fs: { allow: ['..'] } },
});
