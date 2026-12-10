import { test, expect } from '@playwright/test';
import { appReady } from './page';
import { whitespaceCheck, oneOfEachFamily } from './whitespace';
import { FAMILY, itemPk } from '../src/app/data/api/findings';

// Explain cause answers on open and uses the screen (#600 M15o). For every finding family the demo fleet holds (the
// finding catalog, data/api/findings.ts), the drill of one of its findings opens at 1440 and 390 with the cause in
// words and the next step on screen, no click needed, the code only as secondary text, and no drawing or panel that is
// mostly empty space (e2e/whitespace.ts).
for (const vp of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
  test(`every finding family's drill opens explained and uses its space at ${vp.width}`, async ({ page }) => {
    test.setTimeout(240_000);
    await page.setViewportSize(vp);
    await appReady(page, '/index.html?live=0#/');
    const fams = await oneOfEachFamily(page);
    expect(fams.length, 'the demo holds findings of several families').toBeGreaterThan(8);
    const problems: string[] = [];
    for (const it of fams) {
      const key = itemPk(it);
      await page.evaluate((k) => { location.hash = `#/?drill=${encodeURIComponent(k)}`; }, key);
      const why = page.locator('.drill .dcause .dc-why').first();
      await expect(why, `${key}: the cause is open`).toBeVisible({ timeout: 15_000 });
      await expect(why, `${key}: the cause is on screen`).toBeInViewport();
      await expect(page.locator('.drill .dcause .dc-next').first(), `${key}: the next step is on screen`).toBeInViewport();
      if (it.code) expect(await why.innerText(), `${key}: the cause is in words, not a code`).not.toContain(it.code);
      await page.waitForTimeout(300); // the neighbourhood read redraws the evidence once
      for (const p of await whitespaceCheck(page)) problems.push(`${FAMILY[it.category]} ${key}: ${p}`);
    }
    expect(problems, problems.join('\n')).toEqual([]);
  });
}

test('the drill is a panel sized to its content, full screen on request', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await appReady(page, '/index.html?live=0#/');
  const [it] = await oneOfEachFamily(page);
  await page.evaluate((k) => { location.hash = `#/?drill=${encodeURIComponent(k)}`; }, itemPk(it));
  const drill = page.locator('.drill');
  await expect(drill.locator('.dcause')).toBeVisible({ timeout: 15_000 });
  const box = (await drill.boundingBox())!;
  expect(box.width, 'narrower than the screen').toBeLessThan(1440);
  const full = drill.getByRole('button', { name: 'Full screen' });
  await full.click();
  await expect(full).toHaveAttribute('aria-pressed', 'true');
  expect((await drill.boundingBox())!.width, 'full screen spans the window').toBeGreaterThanOrEqual(1430);
});
