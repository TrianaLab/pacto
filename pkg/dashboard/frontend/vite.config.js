import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

export default defineConfig(({ mode }) => ({
  plugins: [svelte()],
  // The embedded bundle (../ui) serves two pages until the port replaces the Svelte views (#600, M12): index.html and the
  // ported dashboard, next.html. `--mode next` builds the port alone into .next/ for the e2e-mockup suite.
  build: mode === 'next'
    ? { outDir: '.next', emptyOutDir: true, rollupOptions: { input: { next: 'next.html' } } }
    : { outDir: '../ui', emptyOutDir: true, rollupOptions: { input: { index: 'index.html', next: 'next.html' } } },
  server: {
    proxy: {
      '/api': 'http://localhost:8080',
      '/health': 'http://localhost:8080',
      '/metrics': 'http://localhost:8080',
    },
  },
  test: {
    environment: 'jsdom',
    // jsdom has no Web Animations API and no matchMedia; Svelte's transitions,
    // animate:flip and prefersReducedMotion all need them. See src/test-setup.ts.
    setupFiles: ['./src/test-setup.ts'],
    // The demo story's chrome checks its touch targets by computed style, so its
    // component CSS reaches jsdom; every other component's CSS stays out of the run.
    css: { include: [/src\/story\//] },
    // e2e/, e2e-functional/, e2e-live/, e2e-docs-site/ and e2e-screenshots/ hold Playwright browser specs (*.spec.ts)
    // driven by a real browser, not vitest/jsdom — exclude them from the unit run.
    exclude: ['e2e/**', 'e2e-functional/**', 'e2e-live/**', 'e2e-docs-site/**', 'e2e-screenshots/**', '**/node_modules/**', '**/dist/**'],
  },
  ...(mode === 'test' ? { resolve: { conditions: ['browser'] } } : {}),
}));
