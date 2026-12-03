import { test, expect, type Page } from '@playwright/test';
import { appReady } from './ready';

// The Audit log section on every entity view (#600 amendment 2026-11-29), in the demo: it
// is on each entity route, every event it lists is about one of the objects its "Open in
// Audit log" link filters to (nothing outside the object), and that link carries the filter.

const T = 30_000;

async function viaList(page: Page, list: string, href: string) {
  await appReady(page, `/${list}`);
  const a = page.locator(`main a[href*="${href}"]`).first();
  await expect(a).toBeVisible({ timeout: T });
  await page.goto(`/${await a.getAttribute('href')}`);
}

const ROUTES: [string, (page: Page) => Promise<void>][] = [
  ['service', (p) => appReady(p, '/#/fleet/services/payments-service')],
  ['revision', (p) => viaList(p, '#/fleet/revisions?service=payments-service', '/fleet/revisions/')],
  ['target', (p) => viaList(p, '#/fleet/targets', '/fleet/targets/')],
  ['owner', (p) => appReady(p, '/#/fleet/owners/team:catalog-team')],
  ['domain', (p) => appReady(p, '/#/fleet/domains/commerce')],
  ['offering', (p) => appReady(p, '/#/fleet/offerings/messaging')],
  ['external', (p) => appReady(p, '/#/fleet/externals/parcel-carrier')],
  ['data source', (p) => appReady(p, '/#/fleet/sources/edge-cluster')],
  ['cluster', (p) => appReady(p, '/#/fleet/clusters/eu-prod')],
  ['Stage', (p) => appReady(p, '/#/delivery/stages/prod/payments')],
];

for (const [name, open] of ROUTES) {
  test(`the ${name} view carries an Audit log section about its object only`, async ({ page }) => {
    await open(page);
    const section = page.getByTestId('audit-section');
    await expect(section).toBeVisible({ timeout: T });
    await expect(section.getByText('Reading the Audit log…')).toHaveCount(0, { timeout: T });
    const href = (await section.getByTestId('audit-section-open').getAttribute('href')) ?? '';
    const objects = new URLSearchParams(href.split('?')[1] ?? '').get('object')?.split(',') ?? [];
    expect(objects.length, href).toBeGreaterThan(0);
    // Every row links to its object: none is outside the filter.
    const rows = await section.locator('[data-testid="audit-event"] a[href^="#/fleet/services/"]').evaluateAll((as) => as.map((a) => decodeURIComponent(a.getAttribute('href')!.slice('#/fleet/services/'.length))));
    for (const o of rows) expect(objects, `an event about ${o}`).toContain(o);
    // The link opens the Audit log on the same filter (its stream, or its empty answer when
    // the demo's registries hold no event about the object).
    await section.getByTestId('audit-section-open').click();
    await expect(page).toHaveURL(/#\/audit\?.*object=/, { timeout: T });
    await expect(page.getByRole('heading', { level: 1, name: 'Audit log' })).toBeVisible({ timeout: T });
    await expect(page.getByTestId('audit-stream').or(page.getByText('No event matches these filters.'))).toBeVisible({ timeout: T });
  });
}
