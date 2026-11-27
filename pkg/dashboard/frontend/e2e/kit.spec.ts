import { test, expect } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { existsSync } from 'node:fs';
import { KIT_ORIGIN } from './ports';
import { controlProblems } from './layoutGate';

// The primitive kit (#600 P22b, amendment 26f addendum): every shared control in every
// state, in both themes at 390, 1024 and 1440px. Axe and the cohesion control rules run
// on it, and a pixel snapshot catches a primitive that drifts. A snapshot is compared
// where its baseline exists for the platform (npx playwright test e2e/kit.spec.ts
// --update-snapshots writes one); elsewhere the test says so and still runs the rest.

const kit = (theme: string) => `${KIT_ORIGIN}/#/__kit?theme=${theme}`;

for (const theme of ['dark', 'light']) {
  for (const width of [390, 1024, 1440]) {
    test(`kit ${theme} ${width}px: axe clean, themed controls, unchanged pixels`, async ({ page }, info) => {
      await page.setViewportSize({ width, height: 900 });
      await page.emulateMedia({ reducedMotion: 'reduce' });
      await page.goto(kit(theme));
      await expect(page.getByRole('heading', { level: 1, name: 'Primitive kit' })).toBeVisible();
      await page.evaluate(() => document.fonts.ready);
      const axe = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze();
      expect(axe.violations.map((v) => `${v.id}: ${v.nodes.slice(0, 3).map((n) => n.target.join(' ')).join(', ')}`)).toEqual([]);
      expect(await controlProblems(page)).toEqual([]);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
      // The open state: a searchable listbox with its field focused.
      await page.getByRole('combobox', { name: 'Owner', exact: true }).click();
      await expect(page.getByRole('combobox', { name: 'Search: Owner' })).toBeFocused();
      const name = `kit-${theme}-${width}.png`;
      if (existsSync(info.snapshotPath(name)) || ['all', 'changed'].includes(info.config.updateSnapshots)) {
        await expect(page).toHaveScreenshot(name, { fullPage: true, maxDiffPixelRatio: 0.01, animations: 'disabled' });
      } else {
        info.annotations.push({ type: 'no-baseline', description: `${name} has no baseline on ${process.platform}` });
      }
    });
  }
}

test('the Listbox works from the keyboard and closes on a click outside', async ({ page }) => {
  await page.goto(kit('dark'));
  const trigger = page.getByRole('combobox', { name: 'Window', exact: true });
  await expect(trigger).toHaveText(/Last 7 days/);
  await trigger.focus();
  await page.keyboard.press('ArrowDown');
  const list = page.getByRole('listbox');
  await expect(list).toBeVisible();
  await expect(trigger).toBeFocused();
  await page.keyboard.press('End');
  await page.keyboard.press('Enter');
  await expect(trigger).toHaveText(/Last 30 days/);
  await expect(trigger).toBeFocused();
  await trigger.click();
  await expect(list).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(list).toBeHidden();
  await trigger.click();
  await page.mouse.click(5, 5);
  await expect(list).toBeHidden();
  // A long list searches anywhere in a label.
  await page.getByRole('combobox', { name: 'Owner', exact: true }).click();
  await page.keyboard.type('-3');
  await expect(page.getByRole('option')).toHaveCount(11);
  await page.keyboard.press('Enter');
  await expect(page.getByRole('combobox', { name: 'Owner', exact: true })).toHaveText(/team-3/);
});

test('the control rules catch a stretched group and an unthemed field', async ({ page }) => {
  await page.goto(kit('dark'));
  await expect(page.getByRole('heading', { level: 1, name: 'Primitive kit' })).toBeVisible();
  await page.evaluate(() => {
    const host = document.querySelector('main')!;
    host.insertAdjacentHTML('beforeend', `
      <div role="radiogroup" aria-label="Probe group" style="display:flex;border:1px solid red;inline-size:600px">
        <button role="radio" aria-checked="true">A</button><button role="radio" aria-checked="false">B</button>
      </div>
      <div role="tablist" aria-label="Probe tabs" style="display:flex;border:1px solid red;inline-size:max-content">
        <button role="tab">One</button><button role="tab">Two</button><button role="tab" style="inline-size:400px">Three</button>
      </div>
      <input type="text" aria-label="Probe raw input" style="all:revert">`);
  });
  const got = await controlProblems(page);
  expect(got.some((p) => p.startsWith('stretchedGroup: <div role=radiogroup "Probe group">'))).toBe(true);
  expect(got.some((p) => p.startsWith('stretchedGroup: <button role=tab> "Three"'))).toBe(true);
  expect(got.some((p) => p.startsWith('unthemedField: <input "Probe raw input">'))).toBe(true);
});
