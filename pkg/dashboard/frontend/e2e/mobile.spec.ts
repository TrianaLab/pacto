import { test, expect, type Page } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import {
  boot,
  canonicalKeys,
  runAnalysis,
  sampleRoles,
  normalBody,
  assertPageHierarchy,
  assertRoleCoherence,
  type RoleSample,
} from './typographyChecks';

// mobileReady opens the Overview once the wasm engine answers and the page title is
// up. appReady waits on the Operational Graph link, which the collapsed drawer hides.
async function mobileReady(page: Page) {
  await page.goto('/#/fleet');
  await page.evaluate(() => (window as unknown as { __pactoReady?: Promise<void> }).__pactoReady);
  await expect(page.locator('main h1')).toBeVisible({ timeout: 20_000 });
}

// Mobile-layout E2E (runs only on the mobile project, see playwright.config.ts):
// at a narrow viewport the desktop nav is hidden and the primary navigation
// collapses into an accessible hamburger drawer. This asserts the section A rules:
// hidden navigation is ABSENT from the accessibility tree until opened, the toggle
// exposes aria-expanded, and Escape closes the overlay.
test('the navbar collapses into an accessible hamburger drawer on mobile', async ({ page }) => {
  await mobileReady(page);

  // Collapsed: the drawer's navigation is not in the DOM/accessibility tree, and
  // the toggle reports collapsed. The desktop nav is display:none (also absent),
  // so the Home link resolves to exactly zero accessible matches.
  const hamburger = page.getByRole('button', { name: 'Menu' });
  await expect(hamburger).toBeVisible();
  await expect(hamburger).toHaveAttribute('aria-expanded', 'false');
  await expect(page.locator('#mobile-drawer')).toHaveCount(0);
  await expect(page.getByRole('navigation', { name: 'Primary' }).getByRole('link', { name: /^Home/ })).toHaveCount(0);

  // Open: the drawer appears, the toggle reports expanded, and the primary nav
  // (a single landmark) is now reachable.
  await hamburger.click();
  const drawer = page.locator('#mobile-drawer');
  await expect(drawer).toBeVisible();
  await expect(hamburger).toHaveAttribute('aria-expanded', 'true');
  await expect(drawer.getByRole('link', { name: /^Home/ })).toBeVisible();

  // Escape closes the overlay and the navigation leaves the accessibility tree.
  await page.keyboard.press('Escape');
  await expect(page.locator('#mobile-drawer')).toHaveCount(0);
  await expect(hamburger).toHaveAttribute('aria-expanded', 'false');
});

// WCAG A/AA axe gate over the mobile navigation open state; contrast
// is measured separately, so it is the only disabled rule.
test('mobile navigation open passes the WCAG A/AA axe gate', async ({ page }) => {
  await mobileReady(page);
  await page.getByRole('button', { name: 'Menu' }).click();
  await expect(page.locator('#mobile-drawer')).toBeVisible();
  const results = await new AxeBuilder({ page })
    .withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'])
    .disableRules(['color-contrast'])
    .analyze();
  expect(results.violations, JSON.stringify(results.violations.map((v) => v.id))).toEqual([]);
});

/**
 * Mobile typography acceptance, from COMPUTED styles.
 *
 * Not a copy of the desktop sweep for symmetry's sake: at 393px the page title is the
 * element most likely to be shrunk by a responsive override, and the section titles are
 * the ones most likely to be left alone -- which is exactly how a hierarchy collapses to
 * flat on the screen where the reader has the least context. Fewer routes than desktop
 * (each is a full WASM boot on a throttled mobile profile), but the same three claims.
 */
test.describe('typography hierarchy on mobile', () => {
  test('the ramp survives a 393px viewport', async ({ page }) => {
    test.setTimeout(240_000);
    const k = await canonicalKeys(page);
    const e = encodeURIComponent;

    const routes: Array<[string, string]> = [
      ['Overview', '#/fleet'],
      ['Service detail', `#/fleet/services/${e(k.service)}`],
      ['Revision detail', `#/fleet/revisions/${e(k.revision)}`],
      ['Target detail', `#/fleet/targets/${e(k.target)}`],
      ['Change analysis', `#/fleet/changes/${e(k.service)}`],
      // Its empty picker titles a placeholder with a p in the section role, beside the
      // h2 sections: the one non-h2 section title the tag-independence check needs.
      ['Change analysis (unscoped)', '#/fleet/changes'],
      ['Fleet map', '#/fleet/graph'],
    ];

    const all: RoleSample[] = [];
    for (const [label, hash] of routes) {
      await boot(page, hash);
      if (label === 'Change analysis') await runAnalysis(page);
      if (label === 'Change analysis (unscoped)')
        await expect(page.getByTestId('changes-discovery-placeholder')).toBeAttached({ timeout: 20_000 });
      const s = await sampleRoles(page, label);
      assertPageHierarchy(s, `mobile ${label}`, await normalBody(page));
      all.push(...s);
    }
    assertRoleCoherence(all, 'mobile');

    // Body text still has to be readable, not merely smaller than the headings: a ramp
    // can be perfectly ordered and entirely unreadable. 12px is the floor below which
    // this stops being a design choice.
    const body = all.filter((x) => x.role === 't-body' || x.role === 't-body-2');
    expect(body.length).toBeGreaterThan(0);
    for (const b of body) {
      expect(b.size, `${b.route}: body text at ${b.size}px "${b.text}"`).toBeGreaterThanOrEqual(12);
    }
  });
});

/**
 * A ranked bar row is a label, its number, and a bar under both. At a narrow viewport
 * the bar drops to a line of its own, and grid auto-flow used to push the NUMBER down
 * with it onto a third line -- so every row was half again as tall and the value sat
 * separated from the label it belonged to by the bar between them.
 */
test('a ranked bar keeps its number beside its label at 393px', async ({ page }) => {
  test.setTimeout(240_000);
  await boot(page, '#/fleet/services');
  // The rankings sit behind the per-owner disclosure, which is where a figure that costs
  // ten touch-sized rows belongs on a phone.
  await page.locator('.sv-inv-more summary').click();
  await expect(page.locator('.hb-row .hb-inner').first()).toBeVisible();

  const m = await page.evaluate(() => {
    const row = document.querySelector('.hb-row .hb-inner')!;
    const box = (sel: string) => {
      const b = row.querySelector(sel)!.getBoundingClientRect();
      return {
        top: Math.round(b.top),
        bottom: Math.round(b.bottom),
        left: Math.round(b.left),
        width: Math.round(b.width),
      };
    };
    return {
      row: Math.round(row.getBoundingClientRect().width),
      label: box('.hb-label'),
      value: box('.hb-value'),
      track: box('.hb-track'),
    };
  });

  // Same line, number to the right of the name.
  expect(m.value.top, `label at y=${m.label.top}, value at y=${m.value.top}`).toBe(m.label.top);
  expect(m.value.left).toBeGreaterThan(m.label.left);
  // The bar is under both, and spans the row -- proving this ran at the narrow layout
  // and not at the desktop one, where the track sits between label and value.
  expect(m.track.top).toBeGreaterThanOrEqual(m.label.bottom);
  expect(m.track.width).toBe(m.row);
});

/**
 * The data source page at 393px.
 *
 * Its facts are a definition list that was, in an earlier shape, four items on one row:
 * fine at 1440px and, on a phone, a Records label pushed off the right edge. And the
 * body takes the whole viewport.
 */
test('a data source fits the phone: facts stack, and nothing sits in a gutter', async ({ page }) => {
  test.setTimeout(240_000);
  await boot(page, '#/fleet/sources/edge-cluster');
  await expect(page.locator('.ev-body')).toBeVisible();

  const m = await page.evaluate(() => {
    const rect = (el: Element) => {
      const b = el.getBoundingClientRect();
      return {
        top: Math.round(b.top),
        left: Math.round(b.left),
        right: Math.round(b.right),
        width: Math.round(b.width),
      };
    };
    const facts = [...document.querySelectorAll('.se-fact')].map((f) => ({
      ...rect(f),
      label: f.querySelector('.se-k')!.textContent!.trim(),
    }));
    const main = document.querySelector('.ev-body')!;
    return {
      facts,
      viewport: window.innerWidth,
      main: rect(main),
      overflow: document.documentElement.scrollWidth,
    };
  });

  // Every fact is on its own row, in order, and none of them runs off the screen.
  expect(m.facts.length).toBeGreaterThanOrEqual(3);
  for (let i = 1; i < m.facts.length; i++) {
    expect(m.facts[i].top, `"${m.facts[i].label}" beside "${m.facts[i - 1].label}"`).toBeGreaterThan(
      m.facts[i - 1].top,
    );
  }
  for (const f of m.facts) expect(f.right, `"${f.label}" right edge`).toBeLessThanOrEqual(m.viewport);
  expect(m.overflow, 'the page scrolls sideways').toBeLessThanOrEqual(m.viewport);

  // The body gets the full column.
  expect(m.main.width).toBeGreaterThan(m.viewport * 0.85);
});
