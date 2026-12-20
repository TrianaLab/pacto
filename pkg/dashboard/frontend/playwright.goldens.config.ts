import { defineConfig, devices } from '@playwright/test';

// The UI goldens (redesign spec 6.5): pixel snapshots of the shared components in both themes at 1440. They render only
// in the pinned Playwright container of the ui-goldens job and the goldens-refresh workflow, so fonts and antialiasing
// match on every run, and a laptop never writes one: --update-snapshots refuses to run outside CI.
const PORT = +(process.env.PW_GOLDENS_PORT || 8027);
if (process.argv.some((a) => a === '-u' || a.startsWith('--update-snapshots')) && process.env.CI !== 'true') {
  throw new Error('UI goldens are refreshed only in CI: label the pull request refresh-goldens or run the goldens-refresh workflow.');
}

export default defineConfig({
  testDir: './e2e-goldens',
  snapshotPathTemplate: '{testDir}/__goldens__/{arg}{ext}',
  timeout: 60_000,
  forbidOnly: !!process.env.CI,
  retries: 0,
  workers: process.env.CI ? 2 : 4,
  reporter: [['list']],
  updateSnapshots: 'none',
  expect: { toHaveScreenshot: { maxDiffPixels: 0, animations: 'disabled', caret: 'hide' } },
  use: {
    ...devices['Desktop Chrome'],
    baseURL: `http://127.0.0.1:${PORT}/`,
    viewport: { width: 1440, height: 900 },
    deviceScaleFactor: 1,
    // whole-tile raster, as the docs screenshots: two runs over the same build match pixel for pixel
    launchOptions: { args: ['--disable-partial-raster'] },
  },
  webServer: {
    command: `npx vite --config vite.goldens.config.js --port ${PORT} --strictPort --host 127.0.0.1`,
    url: `http://127.0.0.1:${PORT}/index.html`,
    reuseExistingServer: !process.env.CI,
    timeout: 60_000,
  },
});
