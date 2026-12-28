import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

export default defineConfig(({ mode }) => ({
  plugins: [svelte()],
  build: { outDir: '../ui', emptyOutDir: true },
  server: {
    proxy: {
      '/api': 'http://localhost:8080',
      '/health': 'http://localhost:8080',
      '/metrics': 'http://localhost:8080',
    },
  },
  test: {
    environment: 'jsdom',
    // the architecture rules read and parse the whole source tree (sources() in arch.testkit.ts and the tests that walk src):
    // a worker's first TypeScript parse runs cold (about 14 s under a full parallel run), far past vitest's 5 s default.
    // One timeout for every test, the one the full local run uses, so a rule never passes alone and times out in CI.
    testTimeout: 60_000,
    // jsdom has no Web Animations API and no matchMedia; Svelte's transitions,
    // animate:flip and prefersReducedMotion all need them. See src/test-setup.ts.
    setupFiles: ['./src/test-setup.ts'],
    // The demo story's chrome checks its touch targets by computed style, so its
    // component CSS reaches jsdom; every other component's CSS stays out of the run.
    css: { include: [/src\/story\//] },
    // e2e/, e2e-functional/, e2e-live/, e2e-docs-site/ and e2e-screenshots/ hold Playwright browser specs (*.spec.ts)
    // driven by a real browser, not vitest/jsdom — exclude them from the unit run.
    exclude: ['e2e/**', 'e2e-functional/**', 'e2e-live/**', 'e2e-docs-site/**', 'e2e-screenshots/**', 'e2e-goldens/**', '**/node_modules/**', '**/dist/**'],
  },
  ...(mode === 'test' ? { resolve: { conditions: ['browser'] } } : {}),
}));
