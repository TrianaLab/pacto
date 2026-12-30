// The EntityPage shell and permissions (#600 M16 phase 4): a nonexistent id of every kind says '<Kind> not found' with a
// back link and no button; an agent's session enables no control only a person may use, on any route; no H1 shows an
// escaped slash.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import * as yaml from 'js-yaml';
import { test, expect, open, settled, view, title, api, codeOf, publishes, acceptGates } from './lib';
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
    test(`[UC-SEARCH] edge: ${hash} says ${kind} not found with the same two ways out, a back link and Search for it (W30)`, async ({ page }) => {
      await open(page, hash);
      await expect(title(page)).toHaveText(`${kind} not found`);
      await expect(view(page).locator('[data-notfound] a[href^="#/"]')).toHaveCount(1);
      await expect(view(page).locator('button, a.btn, summary').filter({ visible: true }), 'a not-found page offers one action, the same everywhere').toHaveText(['Search for it']);
      await expect(title(page)).not.toContainText('%2F');
    });
  }
});

test.describe('search hands focus to the page', () => {
  test('[UC-SEARCH] edge: a page search opens takes the focus, so the search box keeps no focus ring (cold test 2, M9)', async ({ page }) => {
    await open(page, '#/');
    await page.locator('#top-search').click();
    await page.locator('#sq').fill('payments-webhooks');
    const opts = page.locator('#sres [role=option]');
    await expect.poll(async () => (await opts.first().innerText().catch(() => '')).trim(), { timeout: 10_000 }).toMatch(/^payments-webhooks\b/);
    await opts.first().click();
    await expect(page).toHaveURL(/#\/services\/payments-webhooks$/);
    await expect(view(page).locator('h1')).toHaveText('payments-webhooks', { timeout: 20_000 });
    await expect.poll(() => page.evaluate(() => document.activeElement?.id ?? '')).toBe('main');
  });
});

test.describe('permissions', () => {
  test.skip(!!process.env.BASE_URL, 'the browser demo switches persona by ?as=; live Kind signs in its own user');
  // every route, in four parts: each page boots the demo's engine, and half of them ran past a test's budget on a loaded CI runner
  for (const half of [0, 1, 2, 3]) test(`[UC-AGENT] edge: as pay-agent, no publish, approve or reset control is enabled on any route and the badge stays (part ${half + 1} of 4)`, async ({ page }) => {
    test.setTimeout(600_000);
    const enabled: string[] = [];
    for (const r of ROUTES.filter((_, i) => i % 4 === half)) {
      await page.goto(`?live=0&as=pay-agent&n=${r.id}${r.dashboard}`);
      await settled(page);
      await expect(page.locator('#acting-as'), r.id).toHaveText('Acting as pay-agent (agent)');
      await expect(page.locator('main h1').first(), r.id).not.toContainText('%2F');
      const names = await page.locator('main button:not([disabled]), #dlg-root button:not([disabled])').evaluateAll((bs) => bs.filter((b) => (b as HTMLElement).checkVisibility()).map((b) => (b.getAttribute('aria-label') || b.textContent || '').replace(/\s+/g, ' ').trim()));
      enabled.push(...names.filter((n) => PERSON_ONLY.test(n)).map((n) => `${r.id}: ${n}`));
    }
    expect(enabled).toEqual([]);
  });
  // the platform's objects are team platform's (lib/session.svelte.ts canChange): alice is on team payments
  const PLATFORM_PAGE = /^#\/(offerings|golden-paths|build|clusters|sources|settings)\b/;
  test('[UC-AGENT] edge: as alice, no Delete, Remove or Retire on any platform-object route, and the owner line asks instead', async ({ page }) => {
    test.setTimeout(900_000); // a page per platform route, each a full engine boot that runs past 15 s on a busy hosted runner
    const found: string[] = [];
    let asks = 0;
    for (const r of ROUTES.filter((x) => PLATFORM_PAGE.test(x.dashboard))) {
      await open(page, r.dashboard);
      // every button in the page, folded menus included: a hidden item is still one a person could open
      const names = await page.locator('main button').evaluateAll((bs) => bs.map((b) => (b.getAttribute('aria-label') || b.textContent || '').replace(/\s+/g, ' ').trim()));
      found.push(...names.filter((n) => /^(delete|remove|retire)\b/i.test(n)).map((n) => `${r.id}: ${n}`));
      asks += await view(page).locator('.owner-line').count();
    }
    expect(found).toEqual([]);
    expect(asks, 'the owner line stands where the removals were').toBeGreaterThan(0);
  });
  test('[UC-AGENT] edge: the plan endpoint refuses alice a forged removal of a platform object, and pat plans it', async ({ page }) => {
    const del = { kind: 'golden-path', name: 'http-service', action: 'delete' };
    await open(page, '#/golden-paths/http-service');
    const a = await api(page, 'POST', '/api/block/plan', del);
    expect(codeOf(a.body), JSON.stringify(a.body)).toBe('NotAllowed');
    await open(page, '#/golden-paths/http-service', { as: 'pat' });
    const p = await api(page, 'POST', '/api/block/plan', del);
    expect(codeOf(p.body), JSON.stringify(p.body)).not.toBe('NotAllowed');
  });
  test('[UC-AGENT] happy: as alice, Ask for this change keeps the removal as a draft in the Review group', async ({ page }) => {
    await open(page, '#/build/golden-paths/http-service');
    // R13-22 (RC63): the ask for a removal sits under the header's More
    await view(page).locator('.ph-more > button').click();
    await page.locator('[data-del-ask]').filter({ visible: true }).first().click();
    const item = page.locator('[data-ask]:visible, .ovm-ask:visible');
    if (await item.count()) await item.first().click();
    await expect(page.locator('[role=status]').filter({ hasText: "It waits in the platform team's Review." }).first()).toBeVisible({ timeout: 15_000 });
    const l = await api(page, 'GET', '/api/block/drafts');
    expect(l.body.drafts.some((d: { actorClass: string; kind: string }) => d.actorClass === 'person' && d.kind === 'golden-path'), JSON.stringify(l.body)).toBe(true);
  });
  test('[UC-AGENT] happy: as alice, Path to production drafts a new environment and Ask for this change keeps it in the platform team\'s Review', async ({ page }) => {
    await open(page, '#/build/path?focus=new:env');
    await view(page).locator('[data-envc-name]').fill('perf-e2e');
    await view(page).locator('[data-envc-add]').click();
    // R5-04 (RC50): the ask opens the one Review and publish, whose verb sends the change to team platform after a fresh sign-in
    const bar = page.locator('.bk-bar');
    await bar.locator('[data-cf-review]').click();
    await publishes(page, page.locator('[data-cf-drawer] [data-cf-publish]', { hasText: /^Send to team platform for review/ }));
    await expect(page.locator('[data-bk-asked]')).toHaveText("Proposed. It waits in team platform's Review.", { timeout: 15_000 });
    const l = await api(page, 'GET', '/api/block/drafts');
    expect(l.body.drafts.some((d: { actorClass: string; kind: string; name: string }) => d.actorClass === 'person' && d.kind === 'ladder' && d.name === 'platform-map'), JSON.stringify(l.body)).toBe(true);
  });
  // R18-05 (RC46): a sent map change is drawn as proposed, across a reload, and a withdrawal restores the published view
  test('[UC-AGENT] edge: as alice, staging sent onto main draws as proposed and Withdraw restores the published map', async ({ page }) => {
    await open(page, '#/build/path');
    await expect(view(page).locator('[data-mseg-new]'), 'the published map draws nothing proposed').toHaveCount(0);
    await view(page).locator('[data-mins="test>prod|1"]').click();
    await view(page).locator('[data-envc-name]').fill('staging');
    await view(page).locator('[data-envc-use="staging"]').click();
    await view(page).locator('[data-envc-useadd="staging"]').click();
    await expect(view(page).locator('[data-mseg-new="draft"]').first(), 'the unsent step is the draft\'s').toBeAttached();
    await page.locator('.bk-bar [data-cf-review]').click();
    await publishes(page, page.locator('[data-cf-drawer] [data-cf-publish]', { hasText: /^Send to team platform for review/ }));
    await expect(view(page).locator('[data-mseg-new="proposed"]').first(), 'the sent step is drawn as proposed').toBeAttached({ timeout: 15_000 });
    await page.reload();
    await expect(view(page).locator('[data-mseg-new="proposed"]').first(), 'and still after a reload').toBeAttached({ timeout: 30_000 });
    await expect(view(page).locator('[data-bk-proposal]'), 'the map says what it draws is proposed').toBeVisible();
    await page.goto(page.url().replace(/#.*/, '#/build'));
    const w = view(page).locator('.pend-drafts [data-act^="draft-withdraw:"]').filter({ visible: true }).first();
    await w.click();
    const d = page.locator('[role=dialog]:visible, dialog[open]').last();
    await acceptGates(d);
    await d.locator('[data-confirm]').click();
    await expect(page.locator('#toast')).toContainText('withdrawn', { timeout: 15_000 });
    await page.goto(page.url().replace(/#.*/, '#/build/path'));
    await expect(view(page).locator('[data-mst="prod"]').first()).toBeAttached({ timeout: 30_000 });
    await expect(view(page).locator('[data-mseg-new]'), 'the withdrawn change is drawn no more').toHaveCount(0);
    await expect(view(page).locator('[data-bk-proposal]')).toHaveCount(0);
    expect(await page.evaluate(() => Object.keys(localStorage).filter((k) => k.startsWith('pacto.draft:') && k.includes('platform-map'))), 'no kept map draft').toEqual([]);
  });
});
