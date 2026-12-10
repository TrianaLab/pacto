import { test, expect } from '@playwright/test';
import { openPort, view, noErrors } from './vulnPort';

// The Audit log's evidence words (515-S15 P10, #600 M10c): the SBOM, scan and VEX statement the demo's CI identity
// attaches to an image read as "SBOM attached", "scan attached" and "VEX statement recorded", with their kind in words, never
// as a raw action id or media type.
test.describe.configure({ timeout: 120_000 });

for (const [id, word, kind] of [['sbomAttached', 'SBOM attached', 'SBOM'], ['scanAttached', 'scan attached', 'scan'], ['vexAttached', 'VEX statement recorded', 'VEX statement']]) {
  test(`the Audit log names ${id} as ${word}`, async ({ page }) => {
    const errs = await openPort(page, `#/audit?act=${id}&range=90d`);
    const row = view(page).locator('.aud-e').first();
    await expect(row.locator('.tag').first()).toHaveText(word);
    await expect(row).toContainText(`${kind} · ghcr.io/acme/`);
    await expect(view(page).locator('.aud-e .tag', { hasText: new RegExp(`^${id}$`) })).toHaveCount(0);
    noErrors(errs);
  });
}
