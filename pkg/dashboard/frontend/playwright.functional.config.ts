import { defineConfig, devices } from '@playwright/test';
import os from 'os';
import path from 'path';

// The M12b journey specs (#600): one or more Playwright tests per use case of e2e-functional/use-cases.yaml, each
// titled "[<use case id>] happy: ..." or "[<use case id>] edge: ...". They run against the built WASM demo (the
// default: examples/demo/dist served on PW_FUNCTIONAL_PORT, 8026) or, with BASE_URL and PACTO_TOKEN, against the
// live kind dashboard (no server is started then; the token goes as a bearer on every request). With PW_LOGIN as well,
// e2e-functional/login.ts signs that Dex user in first and every journey runs in the session it leaves.
const PORT = +(process.env.PW_FUNCTIONAL_PORT || 8026);
const LIVE = !!process.env.BASE_URL;
const BASE = process.env.BASE_URL || `http://127.0.0.1:${PORT}/index.html`;
const LOGIN = LIVE && !!process.env.PW_LOGIN;

export default defineConfig({
  testDir: './e2e-functional/journeys',
  // every open() boots the demo's engine again, a full boot that runs past 25 s on a busy hosted runner: a journey of
  // five or six pages took past 90 s on a slow runner
  timeout: process.env.CI ? 180_000 : 150_000,
  expect: { timeout: 20_000 },
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: 0,
  // each page boots its own WebAssembly engine: three at once on a two-core runner slowed a journey of four page loads past
  // its 90 s, so CI runs two (and more shards)
  workers: process.env.CI ? 2 : 4,
  reporter: [['list']],
  ...(LOGIN ? { globalSetup: './e2e-functional/login.ts' } : {}),
  use: {
    baseURL: BASE,
    actionTimeout: 5_000, // a missing control fails its known() check in seconds, not at the test timeout
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    ...(LOGIN ? { storageState: path.join(os.tmpdir(), 'pacto-functional-login.json') } : {}),
    ...(process.env.PACTO_TOKEN ? { extraHTTPHeaders: { Authorization: `Bearer ${process.env.PACTO_TOKEN}` } } : {}),
  },
  webServer: LIVE || process.env.PW_FUNCTIONAL_LIST ? undefined : {
    command: `python3 e2e/serve.py ${PORT} ../../../examples/demo/dist`,
    url: `http://127.0.0.1:${PORT}/index.html`,
    reuseExistingServer: true,
    timeout: 30_000,
  },
  projects: [{ name: 'desktop', use: { ...devices['Desktop Chrome'], viewport: { width: 1440, height: 900 } } }],
});
