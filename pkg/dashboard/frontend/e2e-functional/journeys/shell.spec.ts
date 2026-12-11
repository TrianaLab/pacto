// The EntityPage shell and permissions (#600 M16 phase 4): a nonexistent id of every kind says '<Kind> not found' with a
// back link and no button; an agent's session enables no control only a person may use, on any route; no H1 shows an
// escaped slash.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import yaml from 'js-yaml';
import { test, expect, open, settled, view, title } from './lib';
import { PERSON_ONLY } from '../../src/app/kit/agentGuard';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROUTES = ['route-map.yaml', 'extra-routes.yaml'].flatMap((f) => (yaml.load(fs.readFileSync(path.join(HERE, '..', f), 'utf8')) as { routes: { id: string; dashboard: string }[] }).routes);

const MISSING: [string, string][] = [
  ['Service', '#/services/no-such-e2e'], ['External system', '#/externals/no-such-e2e'], ['Team', '#/teams/no-such-e2e'],
  ['Domain', '#/domains/no-such-e2e'], ['Person', '#/people/no-such-e2e'], ['Cluster', '#/clusters/no-such-e2e'],
  ['Target', '#/targets/no-such/prod/Deployment/no-such-e2e'], ['Stage', '#/stages/nope/prod'], ['Decision', '#/delivery/decisions/no-such-e2e'],
  ['Offering', '#/offerings/no-such-e2e'], ['Golden path', '#/golden-paths/no-such-e2e'], ['Repository', '#/repositories/nope'],
  ['Repository', '#/repositories/github.com/nobody/no-such-e2e'], ['Data source', '#/sources/no-such-e2e'],
];

test.describe('EntityPage shell', () => {
  for (const [kind, hash] of MISSING) {
    test(`[UC-SEARCH] edge: ${hash} says ${kind} not found with a back link and no button`, async ({ page }) => {
      await open(page, hash);
      await expect(title(page)).toHaveText(`${kind} not found`);
      await expect(view(page).locator('[data-notfound] a[href^="#/"]')).toHaveCount(1);
      await expect(view(page).locator('button, a.btn, summary').filter({ visible: true }), 'a not-found page offers no action').toHaveCount(0);
      await expect(title(page)).not.toContainText('%2F');
    });
  }
});

test.describe('permissions', () => {
  test.skip(!!process.env.BASE_URL, 'the browser demo switches persona by ?as=; live Kind signs in its own user');
  test('[UC-AGENT] edge: as pay-agent, no publish, approve or reset control is enabled on any route and the badge stays', async ({ page }) => {
    test.setTimeout(600_000);
    const enabled: string[] = [];
    for (const r of ROUTES) {
      await page.goto(`?live=0&as=pay-agent&n=${r.id}${r.dashboard}`);
      await settled(page);
      await expect(page.locator('#acting-as'), r.id).toHaveText('Acting as pay-agent (agent)');
      await expect(page.locator('main h1').first(), r.id).not.toContainText('%2F');
      const names = await page.locator('main button:not([disabled]), #dlg-root button:not([disabled])').evaluateAll((bs) => bs.filter((b) => (b as HTMLElement).checkVisibility()).map((b) => (b.getAttribute('aria-label') || b.textContent || '').replace(/\s+/g, ' ').trim()));
      enabled.push(...names.filter((n) => PERSON_ONLY.test(n)).map((n) => `${r.id}: ${n}`));
    }
    expect(enabled).toEqual([]);
  });
});
