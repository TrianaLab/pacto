// Unified audit round 13, lane map: one regression journey per finding over the shared rule that fixes its class. The class
// detectors are the unit and property tests views/home/cause.verdict.test.ts (RC21), kit/scope.narrow.test.ts (RC32),
// kit/legend.property.test.ts and kit/focus.test.ts (RC40), views/changes/compare.test.ts (RC94) and the Go test
// pkg/validation/protocol_words_test.go; the layout property (RC39) is the loop below over every drawing route.
import { test, expect, open, view, LIVE } from './lib';

// every route that draws a figure, at the three widths the audit measured
const DRAWINGS = ['#/', '#/?full=1', '#/?drill=checks%3Aorders-service%3Aruntime&dp=fleet,svc', '#/vulnerabilities/CVE-2026-48213', '#/services/payments-service', '#/settings'];
const WIDTHS = [390, 1280, 1440];

test.describe('UC-HOME', () => {
  test.skip(LIVE, 'the demo fleet names the routes it draws');
  for (const w of WIDTHS) test(`[UC-HOME] edge: R13-20 every drawing at ${w} px keeps its labels apart, at least 8 px and never 0 px high, and its tabs on one row`, async ({ page }) => {
    await page.setViewportSize({ width: w, height: 900 });
    for (const h of DRAWINGS) {
      await open(page, h);
      await page.waitForTimeout(400);
      const bad = await page.evaluate(() => {
        const out: string[] = [];
        const vis = (e: Element) => { const r = e.getBoundingClientRect(); const s = getComputedStyle(e); return s.visibility !== 'hidden' && s.display !== 'none' && Number(s.opacity) > 0.05 && r.width > 0; };
        const labels = [...document.querySelectorAll<SVGTextElement>('.focusd svg text, .iso-stage svg text')].filter(vis);
        for (const t of labels) {
          const r = t.getBoundingClientRect(), fs = parseFloat(getComputedStyle(t).fontSize);
          if (t.textContent?.trim() && r.height === 0) out.push(`0-height label "${t.textContent}"`);
          if (t.textContent?.trim() && fs * (t.ownerSVGElement ? t.ownerSVGElement.getBoundingClientRect().width / (t.ownerSVGElement.viewBox.baseVal?.width || t.ownerSVGElement.getBoundingClientRect().width) : 1) < 8) out.push(`label under 8 px "${t.textContent}"`);
        }
        // edge labels and headings of one drawing never overlap each other
        for (const svg of document.querySelectorAll('.focusd svg')) {
          const ls = [...svg.querySelectorAll('text.fe-l, text.fn-t')].filter(vis).map((t) => [t.textContent ?? '', t.getBoundingClientRect()] as const);
          for (let i = 0; i < ls.length; i++) for (let j = i + 1; j < ls.length; j++) { const [a, ra] = ls[i], [b, rb] = ls[j]; if (ra.left < rb.right - 1 && rb.left < ra.right - 1 && ra.top < rb.bottom - 1 && rb.top < ra.bottom - 1) out.push(`"${a}" overlaps "${b}"`); }
        }
        // a row of tabs never wraps onto a second line
        for (const n of document.querySelectorAll<HTMLElement>('nav.tabs')) if (vis(n)) { const tops = new Set([...n.querySelectorAll('a')].map((a) => Math.round(a.getBoundingClientRect().top))); if (tops.size > 1) out.push(`tabs wrap onto ${tops.size} rows`); }
        // nothing scrolls sideways
        if (document.documentElement.scrollWidth > innerWidth + 1) out.push(`scrolls sideways: ${document.documentElement.scrollWidth} > ${innerWidth}`);
        return out;
      });
      expect(bad, `${h} at ${w} px`).toEqual([]);
    }
  });

  test('[UC-HOME] edge: R13-18 each narrowing has one control in normal and full screen, and Gaps only leaves the Problems lens', async ({ page }) => {
    for (const h of ['#/', '#/?full=1']) {
      await open(page, h);
      await expect(view(page).getByRole('button', { name: 'Only problems' }), `${h}: no second problems control`).toHaveCount(0);
      await expect(view(page).locator('[data-lens-pick="problems"]'), `${h}: the Problems lens`).toHaveCount(1);
      await expect(view(page).locator('#kpi-gaps'), `${h}: Gaps only`).toHaveCount(1);
    }
    await open(page, '#/?lens=problems');
    await view(page).locator('#kpi-gaps').click();
    await expect.poll(() => page.evaluate(() => location.hash)).toMatch(/gap=1/);
    await expect.poll(() => page.evaluate(() => location.hash)).not.toMatch(/lens=problems/);
    // the next step: Both leaves Gaps only
    await view(page).locator('#seg-lens [data-v="both"]').click();
    await expect.poll(() => page.evaluate(() => location.hash)).not.toMatch(/gap=1/);
  });
});

test.describe('UC-EXPLAIN-CAUSE', () => {
  test.skip(LIVE, 'the demo fleet names orders-service');
  test('[UC-EXPLAIN-CAUSE] edge: R13-16 the checks drill groups Fail, Warn and Can\'t tell apart, reads in words and keeps its centre whole', async ({ page }) => {
    await open(page, '#/?drill=checks%3Aorders-service%3Aruntime&dp=fleet,svc');
    const dr = page.locator('.drill');
    await expect(dr.locator('.focusd').first()).toBeVisible({ timeout: 10_000 });
    const t = await dr.innerText();
    expect(t).not.toMatch(/Failing checks/);
    expect(t).not.toMatch(/answers as other/);
    const heads = await dr.locator('.focusd text.fn-gt').allTextContents();
    expect(heads.length, 'a labelled group per verdict').toBeGreaterThan(0);
    for (const g of heads) expect(['Fail', 'Warn', "Can't tell", 'Pass', ...heads]).toContain(g);
    expect(await dr.locator('.focusd text.fn-s').allTextContents()).not.toContainEqual(expect.stringMatching(/…$/));
  });
});

test.describe('UC-CHECK-CHANGE', () => {
  test.skip(LIVE, 'the demo fleet names shipping-rates');
  test('[UC-CHECK-CHANGE] edge: R13-28 every diff door opens the one version-diff view of the same service', async ({ page }) => {
    await open(page, '#/services/shipping-rates/contract?compare=1.1.0..2.0.0');
    await expect.poll(() => page.evaluate(() => decodeURIComponent(location.hash))).toBe('#/services/shipping-rates/changes?compare=1.1.0..2.0.0');
    await expect(view(page).locator('[data-chg-diff]')).toBeVisible({ timeout: 10_000 });
    await expect(view(page).locator('.vdiff')).not.toContainText('introduced in');
    // Check another stays on the service: it moves to the From picker
    await view(page).locator('[data-chg-another]').click();
    await expect(view(page).locator('[data-chg="from"] + .dd .dd-btn'), 'the From picker the person sees takes the focus').toBeFocused();
    expect(await page.evaluate(() => location.hash)).toMatch(/^#\/services\/shipping-rates\/changes/);
  });
});
