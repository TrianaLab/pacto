import { test } from '@playwright/test';
import { checkRichFleet, RICH_TITLE } from './richFleet';

// One demo fleet, three runtimes (#600 M11b): the WebAssembly demo, the
// Compose demo and the Kubernetes demo each open on a fleet as full as a real
// organization's. This check reads the key counts through the API the page
// itself calls, from inside the page, and opens Home to see the counts drawn
// (e2e-live/richFleet.ts). The WebAssembly demo runs the same check in its
// own suite (e2e/rich-fleet.spec.ts).
//
//   PW_RICH           set to run this check: the suite's other callers run
//                     every spec here against fixtures that hold no organization
//   PW_BASE_URL       the runtime's documented URL
//   PW_RICH_PAGE      the dashboard page under it (default index.html)
//   PW_RICH_LOGIN     a Dex user to sign in as first (the Kubernetes demo)
//   PW_RICH_SKIP      counts the runtime cannot produce, comma-separated, each
//                     reported on the test rather than quietly absent
//
// Run: PW_RICH=1 PW_BASE_URL=http://127.0.0.1:18080/ npx playwright test --config playwright.live.config.ts e2e-live/rich-fleet.spec.ts

const SKIP = new Set((process.env.PW_RICH_SKIP ?? '').split(',').map((s) => s.trim()).filter(Boolean));

test.skip(!process.env.PW_RICH, 'set PW_RICH to check a runtime\'s demo fleet');
// the Kubernetes demo signs in through Dex, which serves the demo's self-signed certificate (as delivery-journeys.spec.ts)
test.use({ ignoreHTTPSErrors: true });

test(RICH_TITLE, async ({ page }) => {
  test.setTimeout(240_000);
  await checkRichFleet(page, { at: process.env.PW_RICH_PAGE, login: process.env.PW_RICH_LOGIN, skip: SKIP });
});
