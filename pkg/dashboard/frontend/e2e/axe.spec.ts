import { test, expect } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
// @ts-expect-error js-yaml ships no type declarations
import { load } from 'js-yaml';
import { appReady, loaded, settle } from './page';

// axe on every route of the route map (e2e-functional/route-map.yaml, the demo's names) in both themes at 1280x800
// (#600 M16 phase 13). One test per theme and slice of routes, so the routes spread over the workers.
const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa'];
const SLICES = 8;
const ROUTES = (load(readFileSync(join(process.cwd(), 'e2e-functional', 'route-map.yaml'), 'utf8')) as { routes: { id: string; dashboard: string }[] }).routes;

for (const theme of ['dark', 'light'] as const) {
  for (let s = 0; s < SLICES; s++) {
    test(`axe finds nothing on routes slice ${s + 1} of ${SLICES} (${theme})`, async ({ page }) => {
      test.setTimeout(600_000);
      await page.setViewportSize({ width: 1280, height: 800 });
      if (theme === 'light') await page.addInitScript(() => { try { localStorage.setItem('pacto-theme', 'light'); } catch { /* private mode */ } });
      await appReady(page);
      const problems: string[] = [];
      for (const r of ROUTES.filter((_, i) => i % SLICES === s)) {
        await page.evaluate((h) => { location.hash = h; }, r.dashboard);
        await loaded(page);
        await settle(page);
        const res = await new AxeBuilder({ page }).withTags(TAGS).include('main').analyze();
        for (const v of res.violations) problems.push(`${r.id} ${r.dashboard}: ${v.id} on ${v.nodes.slice(0, 3).map((n) => n.target.join(' ')).join(', ')}`);
      }
      expect(problems, problems.join('\n')).toEqual([]);
    });
  }
}
