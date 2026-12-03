import { defineConfig, devices } from '@playwright/test';

// The M12b journey specs (#600): one or more Playwright tests per use case of e2e-functional/use-cases.yaml, each
// titled "[<use case id>] happy: ..." or "[<use case id>] edge: ...". They run against the built WASM demo (the
// default: examples/demo/dist served on PW_FUNCTIONAL_PORT, 8026) or, with BASE_URL and PACTO_TOKEN, against the
// live kind dashboard (no server is started then; the token goes as a bearer on every request).
const PORT = +(process.env.PW_FUNCTIONAL_PORT || 8026);
const LIVE = !!process.env.BASE_URL;
const BASE = process.env.BASE_URL || `http://127.0.0.1:${PORT}/next.html`;

export default defineConfig({
  testDir: './e2e-functional/journeys',
  timeout: 90_000,
  expect: { timeout: 20_000 },
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: 0,
  workers: process.env.CI ? 3 : 4,
  reporter: [['list']],
  use: {
    baseURL: BASE,
    actionTimeout: 5_000, // a missing control fails its known() check in seconds, not at the test timeout
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    ...(process.env.PACTO_TOKEN ? { extraHTTPHeaders: { Authorization: `Bearer ${process.env.PACTO_TOKEN}` } } : {}),
  },
  webServer: LIVE || process.env.PW_FUNCTIONAL_LIST ? undefined : {
    command: `python3 e2e/serve.py ${PORT} ../../../examples/demo/dist`,
    url: `http://127.0.0.1:${PORT}/next.html`,
    reuseExistingServer: true,
    timeout: 30_000,
  },
  projects: [{ name: 'desktop', use: { ...devices['Desktop Chrome'], viewport: { width: 1440, height: 900 } } }],
});
