// The demo story's build (plan #640, Decision 1): one ES file story.js plus story.css,
// for the demo only. The caller passes --outDir; pkg/dashboard/ui is never written here.
import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

export default defineConfig({
  plugins: [svelte()],
  // The app's public/ files ship with the app build, never twice.
  publicDir: false,
  build: {
    emptyOutDir: true,
    lib: {
      entry: 'src/story/main.ts',
      formats: ['es'],
      fileName: 'story',
      cssFileName: 'story',
    },
  },
});
