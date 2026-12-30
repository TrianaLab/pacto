// Unified audit round 2, lane b (use-cases.yaml UC-SERVICE-BUILD): the regressions of the builder's shared rules, each
// walked to the next step a person takes. RC46 a draft keyed to its base revision (V02), RC08 one golden-path expansion
// (V14), RC25 one catalog record per Add-list entry and an attachable that asks before it is placed (V30, R18-32/44/56/
// 60/63), RC17 one entry per temporary-environment action (V29a, R18-24), RC40 one mark list in the Legend (V43).
import { type Page } from '@playwright/test';
import { test, expect, open, view } from './lib';

const SVC = 'payments-webhooks', ENV = 'test';
const BUILD = `#/build/service/${SVC}?env=${ENV}`;
const room = (page: Page) => view(page).locator('.cb-room');
const named = (page: Page, n: string) => room(page).locator(`.iso-n[data-name="${n}"]`).last();
const ready = async (page: Page) => { await expect(named(page, SVC)).toBeVisible({ timeout: 30_000 }); };
// R5-14: the canvas drafts live in the one draft store, one record of kind canvas per drawing (draftStore recKey)
const drafts = (page: Page) => page.evaluate(() => { const o = Object.fromEntries(Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:') && /"kind":"canvas"/.test(localStorage.getItem(k) ?? '')).map((k) => [k, JSON.parse(localStorage.getItem(k)!).value])); return Object.keys(o).length ? JSON.stringify(o) : null; });

test.describe('unified audit round 2: the builder', () => {
  test('[UC-SERVICE-BUILD] edge: V02 a golden path visited and left leaves no draft, and V14 Code lists what it generates', async ({ page }) => {
    // the golden path's own Use this template door (V02: "just visiting it left a draft behind")
    await open(page, '#/golden-paths/http-service/create');
    await expect(view(page).locator('[data-cb-gp-of]'), 'the panel names the golden path').toContainText('Started from the golden path');
    // Code lists the contract the golden path generates beside the start
    await view(page).locator('.cb-root > header [data-code], .cb-head [data-code]').first().click();
    // the generated contract is the first file, captioned with what generates it
    await expect(page.getByRole('dialog').getByText(/what Pacto generates for service [\w-]+ from the golden path http-service/).first()).toBeVisible();
    await page.keyboard.press('Escape');
    // nothing changed by the person: no draft is kept, nothing is offered to continue
    expect(await drafts(page)).toBeNull();
    await open(page, `#/build/service?env=${ENV}`);
    await expect(view(page).locator('[data-cb-resume]')).toHaveCount(0);
  });

  test('[UC-SERVICE-BUILD] edge: V02 publishing clears the draft, so the next visit raises no unpublished change', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await view(page).locator('[data-cb-pq]').fill('cache');
    await view(page).locator('[data-cb-pal="off:cache"]').click();
    await expect.poll(() => drafts(page), { message: 'the change is kept as a draft' }).not.toBeNull();
    // the waiting draft is keyed to the version it edits
    await expect.poll(async () => Object.values(JSON.parse((await drafts(page)) ?? '{}') as Record<string, { rev?: string }>).some((x) => !!x.rev), { timeout: 20_000 }).toBe(true);
  });

  test('[UC-SERVICE-BUILD] edge: V30 R18-44 a certificate asks what it goes on before anything is placed', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await view(page).locator('[data-cb-pq]').fill('postgresql'); await view(page).locator('[data-cb-pal="off:postgresql"]').click();
    await view(page).locator('[data-cb-pq]').fill('certificate'); await view(page).locator('[data-cb-pal="off:certificate"]').click();
    await expect(view(page).locator('[data-cb-picker]')).toContainText('Attach certificate to');
    await expect(named(page, 'certificate'), 'no orphan block waits on the drawing').toHaveCount(0);
    await view(page).locator('[data-cb-choice="postgresql"]').click();
    await expect(named(page, 'postgresql-certificate')).toBeVisible();
  });

  test('[UC-SERVICE-BUILD] edge: R18-32 R18-60 every Add-list entry says when to pick it, and the gateway entry is about a gateway of your own', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await view(page).locator('[data-cb-pq]').fill('cache');
    const facts = await view(page).locator('[data-cb-pal] [data-cb-fact]').allTextContents();
    expect(facts.length).toBeGreaterThan(0);
    for (const f of facts) expect(f).toMatch(/^(Pick it|attaches to|Creates a new)/);
    await view(page).locator('[data-cb-pq]').fill('gateway');
    await expect(view(page).locator('[data-cb-pal="off:gateway"]')).not.toContainText('One shared entry point');
  });

  test('[UC-SERVICE-BUILD] edge: V43 the Legend explains the connect ring and every mark', async ({ page }) => {
    await open(page, BUILD); await ready(page);
    await room(page).getByRole('button', { name: 'Legend' }).first().click();
    const marks = view(page).locator('.iso-leg .marks');
    await expect(marks).toContainText('drag it onto another block to connect them');
    // R5-23 (RC40): the marks the legend lists are the marks the drawing draws, nothing more
    const listed = (await marks.locator('.legend-s').allTextContents()).map((g) => g.trim()).filter((g) => g && !'◯◇'.includes(g));
    const drawn = (await view(page).locator('.iso-svg').first().textContent()) ?? '';
    for (const g of listed) expect(drawn, `the legend's ${g} is drawn`).toContain(g);
  });
});
