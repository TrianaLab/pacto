import { test } from '@playwright/test';
import { checkRichFleet, RICH_TITLE } from '../e2e-live/richFleet';

// One demo fleet, three runtimes (#600 M11b): the WebAssembly demo's browser
// check, every count asserted. Compose and Kubernetes run the same check from
// e2e-live/rich-fleet.spec.ts against their own dashboards.
test(RICH_TITLE, async ({ page }) => {
  test.setTimeout(120_000);
  await checkRichFleet(page);
});
