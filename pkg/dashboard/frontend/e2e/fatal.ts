import { test as base, expect } from '@playwright/test';

/*
 * The one `test` every Playwright spec of the dashboard imports (browser specs, journeys, live Kind, goldens, screenshots;
 * src/app/views/arrives/eachKeys.detector.test.ts holds every spec to it). A keyed list that keys two rows alike throws
 * each_key_duplicate and the part it draws stops answering (the Delivery map's held change opened nothing, round 19), so a
 * test fails on it on any page of its context, whatever it checks itself and with no annotation or known-defects row to
 * waive it. The detector jobs hold the same rule (e2e-functional/serve-mem.mjs keyGuard).
 */
export const KEY_DUP = /each_key_duplicate/;
export * from '@playwright/test';
export const test = base.extend<{ keyGuard: void }>({
  keyGuard: [async ({ context }, use) => {
    const errs: string[] = [];
    const on = (p: import('@playwright/test').Page) => p.on('pageerror', (e) => { if (KEY_DUP.test(e.message)) errs.push(`${p.url()}: ${e.message}`); });
    context.pages().forEach(on);
    context.on('page', on);
    await use();
    expect(errs, 'no keyed list keys two rows alike (each_key_duplicate): key it on the rows\' identity').toEqual([]);
  }, { auto: true }],
});
