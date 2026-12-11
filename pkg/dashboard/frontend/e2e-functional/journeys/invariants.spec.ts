// The blind audit's remaining journey and invariant gaps (#600 M12c, docs: blind audit 2026-12-03, suite change 8):
// the same fact read in two places, counts that must add up, orders that must hold and flows walked to their end. Each
// check names the DEFECTS.md row of the audit finding it catches; titled per use case so gate.mjs counts them.
import { type Page } from '@playwright/test';
import { test, expect, open, view, api, known, act } from './lib';

const dialog = (page: Page) => page.locator('[role=dialog]:visible, dialog[open]').last();
const text = (page: Page) => view(page).innerText();
const unfold = (page: Page) => view(page).evaluate((v) => v.querySelectorAll('details').forEach((d) => { d.open = true; }));
const between = (t: string, a: string, b: string) => { const i = t.indexOf(a); if (i < 0) return ''; const j = t.indexOf(b, i + a.length); return t.slice(i + a.length, j < 0 ? undefined : j); };
// "svc 1.2.0 → env" moves read from lines of text
const moves = (t: string) => [...t.matchAll(/^([a-z][\w-]*) (\d+\.\d+\.\d+) → ([\w./-]+)/gm)].map((m) => `${m[1]} ${m[2]} → ${m[3]}`);
const semver = (v: string) => v.split('.').map(Number).reduce((a, n) => a * 1000 + n, 0);

// a History entry still in flight says so ("svc 1.2.0 → env · ⧗ not finished yet"): it is listed, never as shipped
const finished = (t: string) => t.replace(/^.* → .*\n\s*⧗\s*\n\s*not finished yet$/gm, '');
// every History row over every page; shipped: only the changes that ended
async function historyRows(page: Page, hash = '#/delivery/history', shipped = false) {
  await open(page, hash);
  const rows: string[] = [];
  for (let i = 0; i < 10; i++) {
    rows.push(...moves(shipped ? finished(await text(page)) : await text(page)));
    const next = view(page).locator('button[aria-label="Next page"]:not([disabled])').filter({ visible: true }).first();
    if (!(await next.count())) break;
    const before = await text(page);
    await next.click();
    await expect.poll(() => text(page), { timeout: 5000 }).not.toBe(before);
  }
  return rows;
}

// ---- Delivery ----
test.describe('UC-FEED', () => {
  test('[UC-FEED] edge: a change waiting in Needs you is never shown as shipped (delivery-07)', async ({ page }) => {
    await open(page, '#/delivery');
    const t = await text(page);
    const needs = moves(between(t, '\nNeeds you', '\nJust now'));
    expect(needs.length, 'Needs you lists versioned changes').toBeGreaterThan(0);
    const shipped = new Set([...moves(between(t, '\nJust now', 'All history')), ...(await historyRows(page, '#/delivery/history', true))]);
    expect(needs.filter((n) => shipped.has(n)), 'waiting changes shown as shipped in Just now or History').toEqual([]);
  });
  test('[UC-FEED] edge: the History environment filter keeps the rows of that environment (delivery-08)', async ({ page }) => {
    const all = await historyRows(page);
    const envs = [...new Set(all.map((r) => r.split(' → ')[1]))];
    expect(envs.length, 'History spans several environments').toBeGreaterThan(1);
    const lost: string[] = [];
    // the filter's first page shows that environment's newest rows, whatever page they sat on unfiltered
    for (const e of envs) {
      await open(page, `#/delivery/history?env=${encodeURIComponent(e)}`);
      const kept = moves(await text(page));
      if (!kept.length || kept.some((r) => !r.endsWith(`→ ${e}`))) lost.push(`${e}: ${all.filter((r) => r.endsWith(`→ ${e}`)).length} rows, its first page shows ${kept.length}`);
    }
    expect(lost, 'environments whose filter loses their rows').toEqual([]);
  });
  test('[UC-FEED] edge: the History pager range equals the rows on the page and counts changes (delivery-09)', async ({ page }) => {
    await open(page, '#/delivery/history');
    const t = await text(page);
    // the range alone, as the History pager reads it, or with the word it counts
    const m = t.match(/(\d+)–(\d+) of (\d+)(?: (\w+))?/);
    expect(m, 'History shows a pager range').toBeTruthy();
    const rows = moves(t).length + [...t.matchAll(/^[a-z][\w-]* → [\w./-]+/gm)].length;
    expect(rows, `the page shows the ${+m![2] - +m![1] + 1} rows its range "${m![0]}" names`).toBe(+m![2] - +m![1] + 1);
    expect(m![4] ?? '', 'the pager counts changes').not.toMatch(/Stages?/);
  });
  test('[UC-FEED] happy: the Showing scope stays when you switch Delivery tabs (delivery-19)', async ({ page }) => {
    await open(page, '#/delivery');
    // Now draws the filter (its ▾ opens it); History and Published name the same teams
    const scope = (await view(page).getByText(/^Showing:/).first().innerText()).replace('▾', '').trim();
    for (const tab of ['History', 'Published']) {
      await view(page).getByRole('link', { name: tab, exact: true }).or(view(page).getByRole('tab', { name: tab, exact: true })).first().click();
      await expect(page).toHaveURL(new RegExp(`/delivery/${tab.toLowerCase()}`));
      await expect(view(page).getByText(/^Showing:/).first(), `${tab} keeps "${scope}"`).toHaveText(new RegExp(`^${scope.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\s*▾?$`), { timeout: 3000 });
    }
  });
  test('[UC-FEED] happy: a waiting chip previews its impact, readiness and what it waits for (delivery-11)', async ({ page }) => {
    await open(page, '#/delivery?show=all');
    const n = await view(page).locator('button.tk-waiting[data-tok]').count();
    expect(n, 'the ladders show waiting changes').toBeGreaterThan(0);
    const bad: string[] = [];
    for (let i = 0; i < Math.min(n, 4); i++) {
      await open(page, '#/delivery?show=all');
      const c = view(page).locator('button.tk-waiting[data-tok]').nth(i);
      const k = await c.getAttribute('data-tok');
      await c.click();
      const d = dialog(page);
      await expect(d).toBeVisible();
      const t = await d.innerText();
      const miss = ['Impact', 'Readiness', 'Waiting for'].filter((s) => !t.includes(s));
      if (miss.length) bad.push(`${k} lacks ${miss.join(', ')}`);
      if (/As far as it goes/.test(t)) bad.push(`${k} waits yet says "As far as it goes"`);
    }
    expect(bad, 'waiting chips whose preview is incomplete or says it went as far as it goes').toEqual([]);
  });
  test('[UC-FEED] edge: Delivery names its ladder rule in words, never a raw chart path (delivery-18)', async ({ page }) => {
    await open(page, '#/delivery');
    expect((await text(page)).match(/the chart value [a-z]+(?:\.[a-zA-Z]+)+/g) ?? [], 'raw config paths').toEqual([]);
  });
});

// ---- Contracts ----
test.describe('UC-CONTRACT', () => {
  test('[UC-CONTRACT] edge: every version the Audit log names opens its revision (contracts-05)', async ({ page }) => {
    // the publishes name each version as name@version or, in the Timeline's sentences, 'name version': the newest page of every publish, which settings publishes may
    // fill, and the publishes of one service
    const seen: string[] = [];
    for (const u of ['#/audit?act=published', '#/audit?act=published&obj=payments-service']) { await open(page, u); seen.push(await text(page)); }
    const named = [...new Set(seen.flatMap((t) => [...t.matchAll(/\b([a-z][a-z0-9-]+)(?:@| )(?:ref-)?(\d+\.\d+\.\d+)\b/g)]).map((m) => `${m[1]}/v/${m[2]}`))].slice(0, 5);
    expect(named.length, 'the Audit log names versions').toBeGreaterThan(0);
    const closed: string[] = [];
    for (const n of named) { await open(page, `#/services/${n}`); const t = await text(page); if (/not found|No service named/i.test(t) || !t.includes(n.split('/v/')[1])) closed.push(n); }
    expect(closed, 'Audit log versions that do not open').toEqual([]);
  });
  test('[UC-CONTRACT] edge: the dependency filter counts add up to the dependencies (contracts-20)', async ({ page }) => {
    await open(page, '#/services/payments-service/contract');
    await unfold(page);
    const t = between(await text(page), '\nDependencies\n', 'Configuration and policies');
    const total = +(t.match(/^(\d+) ·/)?.[1] ?? NaN);
    const counts = ['in range', 'out of range', 'unknown', 'unresolved'].map((k) => +(t.match(new RegExp(`${k}\\n(\\d+)`))?.[1] ?? NaN));
    expect(total, 'the fold names its dependency count').toBeGreaterThan(0);
    expect(counts.reduce((a, b) => a + b, 0), `in range + out of range + unknown + unresolved (${counts.join(' + ')})`).toBe(total);
  });
  test('[UC-CONTRACT] edge: the contract page and the service page agree on what is observed (contracts-31)', async ({ page }) => {
    const obs = (t: string, h: string) => (between(t, h, '\n').match(/· ([^·]*?(?:observed|nothing observed))/)?.[1] ?? '').trim();
    const off: string[] = [];
    for (const s of ['payments-ledger', 'payments-service', 'checkout-web']) {
      await open(page, `#/services/${s}/contract`); const c = obs(await text(page), 'Workload, state and capabilities\n');
      await open(page, `#/services/${s}`); await view(page).locator('#s-more').evaluate((d) => { (d as HTMLDetailsElement).open = true; }); const v = obs(await text(page), 'Observed runtime\n');
      expect(v, `${s}: the service page says what is observed`).not.toBe('');
      if (c !== v) off.push(`${s}: contract "${c}", service "${v}"`);
    }
    expect(off, 'services whose two pages disagree').toEqual([]);
  });
  test('[UC-CONTRACT] happy: every option of the version picker is unique and opens a compare (contracts-04)', async ({ page }) => {
    await open(page, '#/services/payments-service/contract');
    const opts = await view(page).locator('datalist[id^="vers-"] option').evaluateAll((os) => os.map((o) => (o as HTMLOptionElement).value));
    expect(opts.length, 'the picker offers versions').toBeGreaterThan(1);
    expect(opts.filter((o, i) => opts.indexOf(o) !== i), 'duplicate options').toEqual([]);
    const dead: string[] = [];
    for (const o of opts.filter((x) => !/^\d/.test(x))) {
      await open(page, '#/services/payments-service/contract');
      const a = view(page).locator('input[name="a"]').first();
      await a.fill(o); await a.press('Enter');
      await expect(page).toHaveURL(/compare=/);
      // isVisible does not wait: the compare draws after the hash changes
      if (!(await view(page).getByText(/What changed from/).first().waitFor({ state: 'visible', timeout: 3000 }).then(() => true, () => false))) dead.push(o);
    }
    expect(dead, 'picker options that open no compare').toEqual([]);
  });
  test('[UC-CONTRACT] edge: Retire refuses with VersionInUse counting the same consumers it lists (contracts-18)', async ({ page }) => {
    await open(page, '#/services/payments-service');
    await act(page, /^Retire version/);
    // the plan is read after the dialog opens: wait for its refusal
    await expect(dialog(page), 'Retire refuses with VersionInUse').toContainText('VersionInUse');
    const t = await dialog(page).innerText();
    const listed = +(t.match(/Consumers\s+(\d+)/)?.[1] ?? NaN), refused = +(t.match(/(\d+) consumers? still accepts?/)?.[1] ?? NaN);
    // uses Pacto could not read, and none it could, are unknown: the dialog then claims no count; the consumers it did
    // read are counted even when the rest of the fleet was read in part
    if (/could not be read/.test(t) && Number.isNaN(refused)) expect(t, 'an unread list claims no count').toMatch(/Consumers\s+unknown/);
    else expect(refused, `VersionInUse counts the ${listed} consumers the dialog lists`).toBe(listed);
  });
  test('[UC-CONTRACT] happy: each infrastructure claim is pinned by digest (contracts-30)', async ({ page }) => {
    await open(page, '#/services/payments-reconciler');
    await unfold(page);
    const t = await view(page).locator('#svc-infra').innerText();
    const claims = await view(page).locator('#svc-infra li[data-claim]').count();
    expect(claims, 'the service has claims').toBeGreaterThan(0);
    expect((t.match(/sha256:[0-9a-f]{8,}/g) ?? []).length, 'every claim names the digest it is pinned to').toBeGreaterThanOrEqual(claims);
    expect(t, 'every claim names its phase').not.toMatch(/phase unknown/);
  });
});

test.describe('UC-HOME', () => {
  test('[UC-HOME] edge: the inferred lens filters Home, not only its banner (contracts-14)', async ({ page }) => {
    const strip = (t: string) => t.split('\n').filter((l) => l.trim() && !/as of|\d\d:\d\d|Showing inferred|✕ clear/.test(l)).sort().join('\n');
    await open(page, '#/?show=all'); const base = strip(await text(page));
    await open(page, '#/?show=all&lens=inferred');
    await expect(view(page).getByText('Showing inferred services')).toBeVisible();
    expect(strip(await text(page)), 'the lens changes what Home lists').not.toBe(base);
  });
});

// ---- Offerings, the map and metrics ----
test.describe('UC-OFFER-AUTHOR', () => {
  test('[UC-OFFER-AUTHOR] edge: an offering\'s revisions are in version and date order (catalog-11)', async ({ page }) => {
    await open(page, '#/offerings/postgresql');
    await unfold(page);
    const revs = [...(await text(page)).matchAll(/^postgresql@(\d+\.\d+\.\d+)\npublished · (\d{4}-\d\d-\d\d \d\d:\d\d)/gm)].map((m) => ({ v: m[1], at: m[2] }));
    expect(revs.length, 'the offering lists its revisions').toBeGreaterThan(1);
    const byDate = [...revs].sort((a, b) => a.at.localeCompare(b.at)).map((r) => r.v);
    expect(byDate, 'versions in publish order').toEqual([...byDate].sort((a, b) => semver(a) - semver(b)));
  });
});

test.describe('UC-MAP', () => {
  test('[UC-MAP] edge: the map groups services without a domain in one group (home-14)', async ({ page }) => {
    await open(page, '#/');
    const r = await api(page, 'GET', '/api/fleet/map?groupBy=domain');
    const groups: { key: string; label: string; services: number }[] = r.body?.groups ?? [];
    expect(groups.length, 'the map answers groups').toBeGreaterThan(0);
    expect(groups.reduce((a, g) => a + g.services, 0), 'the groups hold every service').toBe(r.body?.totals?.services);
    const catchAll = groups.filter((g) => /^\(/.test(g.key) && g.key !== '(external)' && g.services > 0).map((g) => g.label);
    expect(catchAll.length, `catch-all domain groups (${catchAll.join(', ')})`).toBeLessThanOrEqual(1);
  });
});

test.describe('UC-METRICS', () => {
  test('[UC-METRICS] edge: the coverage chart is not empty while its tiles show the series (metrics-11)', async ({ page }) => {
    await open(page, '#/metrics');
    const t = await text(page);
    expect(t, 'the tiles show match and completeness').toMatch(/Declared ↔ observed match\n\d+%[^]*Contract completeness\n\d+%/);
    expect(between(t, 'Is the fleet getting easier to check?', 'How long'), 'the chart has the records its tiles read').not.toMatch(/No coverage record/);
  });
  test('[UC-METRICS] edge: the table view covers every change the chart counts (metrics-15)', async ({ page }) => {
    await open(page, '#/metrics');
    const n = +((await text(page)).match(/\d+ of (\d+) changes/)?.[1] ?? NaN);
    expect(n, 'the chart names its change count').toBeGreaterThan(0);
    await view(page).getByText('Search / table view').first().click();
    const rows = await view(page).locator('table tbody tr').filter({ visible: true }).evaluateAll((trs) => trs.map((tr) => [...tr.querySelectorAll('td')].slice(1).map((td) => +(td.textContent || 0)).reduce((a, b) => a + b, 0)));
    expect(rows.length, 'the table has rows').toBeGreaterThan(0);
    expect(rows.reduce((a, b) => a + b, 0), `the table's changes equal the chart's ${n}`).toBe(n);
  });
});

// ---- Build: the offering create flow walked to its signed Publish ----
// the four steps walk a running release Pacto wraps (what Pacto found is declared in the Declare dialog instead)
async function offerTo(page: Page, step: number, owner?: string) {
  await open(page, '#/build/new?goal=offer&step=1');
  await view(page).locator('[data-cfpick="run|postgres-legacy"]').click();
  for (let s = 2; s <= step; s++) {
    if (s === 4 && owner !== undefined) { await view(page).getByLabel(/^Owner/).fill(owner); await page.keyboard.press('Escape'); }
    // a step holds its Continue while what it checks is still being read (its fields read invalid until then): press again
    // once the read lands, as a person would
    await expect(async () => {
      if (!new RegExp(`step=${s}`).test(page.url())) await view(page).locator('a.btn.primary, button.btn.primary').filter({ hasText: /^Continue/ }).filter({ visible: true }).first().click();
      await expect(page).toHaveURL(new RegExp(`step=${s}`), { timeout: 1500 });
    }).toPass({ timeout: 20_000 });
  }
}
test.describe('UC-BUILD-WRITE', () => {
  test('[UC-BUILD-WRITE] happy: Review and publish says where it signs to, what Pacto writes and the history (build-20)', async ({ page }) => {
    await offerTo(page, 4, 'payments');
    await expect(view(page).getByText('Review and publish', { exact: true }).first()).toBeVisible();
    { for (const s of ['What Pacto writes', 'History']) await expect(view(page), `step 4 has ${s}`).toContainText(s, { timeout: 1000 }); }
  });
  test('[UC-BUILD-WRITE] happy: an offering walked to Publish ends published by digest; the owner hint holds (build-24)', async ({ page }) => {
    // the Owner hint says a block published for the first time needs an owner: postgres-legacy is new, so an empty owner is
    // refused at the Owner field with the kernel's OwnerRequired before Review, never by Review and publish
    await offerTo(page, 3);
    // the owner check rests on whether the name is declared: wait for that answer, never race it
    await expect(view(page).locator('.cf-form'), 'Pacto answered that postgres-legacy is not declared yet').toHaveAttribute('data-cfdeclared', 'false');
    await view(page).getByLabel(/^Owner/).fill(''); await page.keyboard.press('Escape');
    await view(page).locator('a.btn.primary, button.btn.primary').filter({ hasText: /^Continue/ }).filter({ visible: true }).first().click();
    await expect(page, 'an empty owner on a first publish stays on Where and who').toHaveURL(/step=3/);
    await expect(view(page).locator('#cf-e-owner'), 'refused at its field with its code').toContainText('OwnerRequired');
    // the demo plans what Pacto found running: s3-bucket, declared from its card in the one Declare dialog, ends by digest
    await open(page, '#/build/new?goal=offer&step=1');
    await view(page).locator('[data-cfpick="found|s3-bucket"]').click();
    const d = page.getByRole('dialog');
    await d.locator('[data-declf="owner"]').fill('payments');
    await d.locator('[data-declare-plan]').click();
    await d.getByRole('button', { name: /Declare and sign/ }).click({ timeout: 8000 });
    const s = page.locator('#pacto-signin');
    if (await s.waitFor({ state: 'visible', timeout: 3000 }).then(() => true, () => false)) await s.getByRole('button', { name: /^Sign in again/ }).click();
    await expect(page.getByRole('dialog').locator('[data-declare-done]'), 'written by digest').toContainText(/Published \S+@sha256:[0-9a-f]{12}/, { timeout: 10_000 });
  });
});
