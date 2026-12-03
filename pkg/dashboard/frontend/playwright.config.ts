import { defineConfig, devices } from '@playwright/test';
import { APP_PORT, DOC_PORT, KIT_PORT } from './e2e/ports';

// Browser E2E for the dashboard, run against the BUILT WASM demo (the real Svelte
// bundle + the real Huma dashboard compiled to wasm, serving from embedded data).
// This is the closest thing to the operator-managed dashboard that runs with no
// cluster: the same frontend, the same API surface, deterministic data.
//
// A second server carries the offline `pacto doc --format html` export, which is a
// NON-Fleet host and the only place the retained legacy views are ever served.
//
// Both must be built first: `make -C examples/demo build doc-export`
// (the `make e2e-dashboard-wasm` target does this, then runs these tests).
const DIST = '../../../examples/demo/dist';
const DOC_DIST = '../../../examples/demo/.doc-export';

// PW_LEG splits the suite by weight for CI (make test-browser PW_LEG=...): the layout
// matrix (with the G1 gate it carries) is about 80% of the browser minutes, so sharding
// by test count put slow layout tests next to fast ones and left the shards unbalanced.
// `layout` runs only the layout matrix, `scale` only the fleet map at real sizes and the demo
// story's timing (desktop and iPhone WebKit) with their time budgets asserted, alone on one
// worker (wall-clock budgets do not survive a neighbour), and `rest` runs everything else;
// unset runs the whole suite (the story's timing on desktop only).
// The three legs partition the suite, so every spec runs exactly once.
const LAYOUT = /[\\/]layout-matrix\.spec\.ts$/;
const SCALE = /[\\/](fleet-map-scale|scale-views|story-timing)\.spec\.ts$/;
const TIMING = /[\\/]story-timing\.spec\.ts$/;
const MOBILE = /mobile\.spec\.ts/;
// The WebKit demo run: the engine has to boot in Safari's smaller worker stack and the
// main pages have to work by touch, on a phone (webkit) and a tablet (webkit-tablet, which
// also turns to landscape inside the spec).
const WEBKIT = /[\\/]webkit\.spec\.ts$/;
// The demo story (#640) walks on desktop Chromium and again on the iPhone and the iPad.
const STORY = /[\\/]story\.spec\.ts$/;
const leg = process.env.PW_LEG;
if (leg && leg !== 'layout' && leg !== 'rest' && leg !== 'scale')
  throw new Error(`PW_LEG=${leg}: want layout, scale or rest`);
// The legs that open neither the doc export nor a phone or WebKit page.
const desktopOnly = leg === 'layout' || leg === 'scale';

export default defineConfig({
  testDir: './e2e',
  timeout: 30_000,
  expect: { timeout: 10_000 },
  fullyParallel: true,
  // Half the cores, stated rather than left to the default so the reasoning is on the
  // page: each worker is a whole Chromium whose main thread also runs the Go engine, so
  // a worker needs more than one core to itself. That is 6 on a 12-core laptop and 2 on
  // GitHub's 4-vCPU ubuntu-latest, which is what keeps the CI job fast without starving it.
  workers: leg === 'scale' ? 1 : '50%',
  forbidOnly: !!process.env.CI,
  // No retry on a PR or a push: a retry turns a flake green and hides it. Only the
  // scheduled nightly keeps one, where Playwright still reports the test as flaky.
  retries: process.env.GITHUB_EVENT_NAME === 'schedule' ? 1 : 0,
  reporter: process.env.CI ? [['github'], ['list']] : [['list']],
  use: {
    baseURL: `http://127.0.0.1:${APP_PORT}/`,
    // A returning reader: the first-visit Start here strip (#600 P37a) is dismissed, so it
    // never shifts the pages every other spec measures. frame.spec.ts opens it on purpose.
    storageState: { cookies: [], origins: [{ origin: `http://127.0.0.1:${APP_PORT}`, localStorage: [{ name: 'pacto-hint-scope', value: '1' }] }] },
    trace: 'on-first-retry',
    screenshot: 'only-on-failure',
  },
  projects: [
    {
      name: 'desktop',
      use: { ...devices['Desktop Chrome'] },
      ...(leg === 'layout'
        ? { testMatch: LAYOUT }
        : leg === 'scale'
          ? { testMatch: SCALE }
          : { testIgnore: leg === 'rest' ? [MOBILE, LAYOUT, WEBKIT, SCALE] : [MOBILE, WEBKIT] }),
    },
    ...(leg === 'scale'
      ? [{ name: 'webkit', use: { ...devices['iPhone 13'] }, testMatch: TIMING }]
      : leg === 'layout'
        ? []
        : [
          { name: 'mobile', use: { ...devices['Pixel 5'] }, testMatch: MOBILE },
          { name: 'webkit', use: { ...devices['iPhone 13'] }, testMatch: [WEBKIT, STORY] },
          { name: 'webkit-tablet', use: { ...devices['iPad (gen 7)'] }, testMatch: [WEBKIT, STORY] },
        ]),
  ],
  webServer: [
    {
      command: `python3 e2e/serve.py ${APP_PORT} ${DIST}`,
      url: `http://127.0.0.1:${APP_PORT}/index.html`,
      reuseExistingServer: !process.env.CI,
      timeout: 60_000,
    },
    // The layout and scale legs open no doc export page, and make test-browser builds none for them.
    ...(desktopOnly
      ? []
      : [
          {
            command: `python3 e2e/serve.py ${DOC_PORT} ${DOC_DIST}`,
            url: `http://127.0.0.1:${DOC_PORT}/index.html`,
            reuseExistingServer: !process.env.CI,
            timeout: 60_000,
          },
          // The dev-only primitive kit (#/__kit): production builds leave it out, so
          // e2e/kit.spec.ts reads it from the Vite dev server.
          {
            command: `npx vite --port ${KIT_PORT} --strictPort --host 127.0.0.1`,
            url: `http://127.0.0.1:${KIT_PORT}/`,
            reuseExistingServer: !process.env.CI,
            timeout: 60_000,
          },
        ]),
  ],
});
