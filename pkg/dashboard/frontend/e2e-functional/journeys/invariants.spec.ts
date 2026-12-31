// The blind audit's remaining journey and invariant gaps (#600 M12c, docs: blind audit 2026-12-03, suite change 8):
// the same fact read in two places, counts that must add up, orders that must hold and flows walked to their end. Each
// check names the DEFECTS.md row of the audit finding it catches; titled per use case so gate.mjs counts them.
import { type Page } from '@playwright/test';
import { test, expect, open, view, api, known, act, signInAgain, offerFound } from './lib';

const dialog = (page: Page) => page.locator('[role=dialog]:visible, dialog[open]').last();
const text = (page: Page) => view(page).innerText();
const unfold = (page: Page) => view(page).evaluate((v) => v.querySelectorAll('details').forEach((d) => { d.open = true; }));
const between = (t: string, a: string, b: string) => { const i = t.indexOf(a); if (i < 0) return ''; const j = t.indexOf(b, i + a.length); return t.slice(i + a.length, j < 0 ? undefined : j); };
// "svc 1.2.0 → env" moves read from lines of text
const moves = (t: string) => [...t.matchAll(/^(?:Approve )?([a-z][\w-]*) (\d+\.\d+\.\d+) (?:→|to) ([\w./-]+)/gm)].map((m) => `${m[1]} ${m[2]} → ${m[3]}`);
const semver = (v: string) => v.split('.').map(Number).reduce((a, n) => a * 1000 + n, 0);

// every History row over at most max pages: who did what to which version, where
type HRow = { act: string; move: string; env: string };
async function historyRows(page: Page, hash = '#/delivery/history', max = 10) {
  await open(page, hash);
  const rows: HRow[] = [];
  for (let i = 0; i < max; i++) {
    for (const l of await view(page).locator('.aud-e .aud-l1').allInnerTexts()) {
      const m = l.replace(/\s+/g, ' ').match(/ (\w+) ([a-z][\w-]*)(?: (\d+\.\d+\.\d+))?(?: · ([\w./-]+))?$/);
      if (m) rows.push({ act: m[1], move: `${m[2]} ${m[3] ?? ''} → ${m[4] ?? ''}`, env: m[4] ?? '' });
    }
    const next = view(page).locator('button[aria-label="Next page"]:not([disabled])').filter({ visible: true }).first();
    if (i === max - 1 || !(await next.count())) break;
    const before = await text(page);
    await next.click();
    await expect.poll(() => text(page), { timeout: 5000 }).not.toBe(before);
  }
  return rows;
}

// ---- Delivery ----
test.describe('UC-FEED', () => {
  // History is the Timeline filtered to promotions (#600 M16 phase 8): its rows read "<who> promoted <svc> <ver> · <env>"
  test('[UC-FEED] edge: a change waiting in To decide is never shown as shipped (delivery-07)', async ({ page }) => {
    await open(page, '#/delivery');
    const needs = moves((await view(page).locator('#todo-rail .mq-t').allInnerTexts()).join('\n'));
    expect(needs.length, 'To decide lists versioned changes').toBeGreaterThan(0);
    const shipped = new Set((await historyRows(page)).filter((r) => r.act === 'promoted').map((r) => r.move));
    expect(needs.filter((n) => shipped.has(n)), 'waiting changes shown as shipped in History').toEqual([]);
  });
  test('[UC-FEED] edge: the History environment filter keeps the rows of that environment (delivery-08)', async ({ page }) => {
    const all = await historyRows(page);
    const envs = [...new Set(all.map((r) => r.env).filter(Boolean))];
    expect(envs.length, 'History spans several environments').toBeGreaterThan(1);
    const lost: string[] = [];
    for (const e of envs) {
      const kept = await historyRows(page, `#/delivery/history?env=${encodeURIComponent(e)}`, 1);
      if (!kept.length || kept.some((r) => r.env !== e)) lost.push(`${e}: its first page shows ${kept.length} rows, ${kept.filter((r) => r.env !== e).length} of another environment`);
    }
    expect(lost, 'environments whose filter loses their rows').toEqual([]);
  });
  test('[UC-FEED] edge: the History pager range equals the rows on the page (delivery-09)', async ({ page }) => {
    await open(page, '#/delivery/history');
    const t = await text(page);
    const m = t.match(/(\d+)–(\d+) of ([\d,]+)/);
    test.skip(!m, 'History fits on one page');
    expect(await view(page).locator('.aud-e').count(), `the page shows the rows its range "${m![0]}" names`).toBe(+m![2] - +m![1] + 1);
  });
  test('[UC-FEED] happy: the Showing scope stays when you switch Delivery tabs (delivery-19)', async ({ page }) => {
    await open(page, '#/delivery');
    // Now draws the filter (its ▾ opens it); Published names the same teams. History reads the decisions through the same
    // Showing scope (R12-17, RC33), so it draws the same control, and its tabs carry the scope back: Now shows the same teams after a visit to it
    const scope = (await view(page).getByText(/^Showing:/).first().innerText()).replace('▾', '').replace(/\s+/g, ' ').trim();
    const keeps = (tab: string) => expect(view(page).getByText(/^Showing:/).first(), `${tab} keeps "${scope}"`).toHaveText(new RegExp(`^${scope.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/ /g, '\\s+')}\\s*▾?$`), { timeout: 3000 });
    for (const tab of ['History', 'Now', 'Published']) {
      await view(page).getByRole('link', { name: tab, exact: true }).or(view(page).getByRole('tab', { name: tab, exact: true })).first().click();
      await expect(page).toHaveURL(new RegExp(tab === 'Now' ? '/delivery(\\?|$)' : `/delivery/${tab.toLowerCase()}`));
      if (tab === 'History') await expect(view(page).getByText('of the teams shown above', { exact: false }).first(), 'History says whose decisions it reads').toBeVisible();
      await keeps(tab);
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
      const miss = ['Consumers', 'Readiness', 'Waiting for'].filter((s) => !t.includes(s));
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
    test.setTimeout(240_000); // it opens a page per version it names, each a full engine boot that runs past 15 s on a busy hosted runner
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
    // filter segments count nothing (8ab60f0bd9, one figure, one place): each segment's own list is counted instead, and
    // the rows the four range filters keep add up to the served contract.dependencies list, every row on its one page
    const rowsAt = async (dpf: string) => {
      await open(page, `#/services/payments-service/contract${dpf ? `?dpf=${dpf}` : ''}`);
      await unfold(page);
      const sec = view(page).locator('#c-deps');
      await expect(sec).not.toContainText('Reading dependencies', { timeout: 20_000 });
      await expect(sec.locator('.pager'), 'one page holds every dependency').toHaveCount(0);
      return sec.locator('li[data-dep]').count();
    };
    const total = await rowsAt('');
    const counts: number[] = [];
    for (const k of ['in-range', 'out-of-range', 'unknown', 'unresolved']) counts.push(await rowsAt(k));
    expect(total, 'the contract lists its dependencies').toBeGreaterThan(0);
    expect(counts.reduce((a, b) => a + b, 0), `in range + out of range + unknown + unresolved (${counts.join(' + ')})`).toBe(total);
  });
  test('[UC-CONTRACT] edge: the contract page and the service page agree on what is observed (contracts-31)', async ({ page }) => {
    test.setTimeout(240_000); // it opens a page per contract and service, each a full engine boot that runs past 15 s on a busy hosted runner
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
    test.slow(); // five cold loads (or one per picker option): past the default budget on a loaded CI runner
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
    await expect(dialog(page).locator('[data-refusal]').first(), 'Retire refuses with VersionInUse').toHaveAttribute('data-code', 'VersionInUse');
    const t = await dialog(page).innerText();
    // the dialog states no count of its own (every figure is served): the consumers it lists are its rows, the first 8 and
    // "and more" past them
    const rows = dialog(page).locator('.del-uses li');
    const listed = await rows.filter({ hasNotText: /^and more$/ }).count(), more = (await rows.filter({ hasText: /^and more$/ }).count()) > 0;
    const refused = +(t.match(/(\d+) consumers? that still accepts?/)?.[1] ?? NaN);
    // uses Pacto could not read, and none it could, are unknown: the dialog then claims no count; the consumers it did
    // read are counted even when the rest of the fleet was read in part
    if (/could not be read/.test(t) && Number.isNaN(refused)) expect(t, 'an unread list claims no count').toMatch(/Consumers\s+unknown/);
    else if (more) expect(refused, `VersionInUse counts more than the ${listed} consumers the dialog shows before "and more"`).toBeGreaterThan(listed);
    else expect(refused, `VersionInUse counts the ${listed} consumers the dialog lists`).toBe(listed);
  });
  test('[UC-CONTRACT] happy: each infrastructure claim is pinned by digest (contracts-30)', async ({ page }) => {
    await open(page, '#/services/payments-reconciler');
    // cold test 13 B6: Uses lists once the one read that sorts the blocks answered, and says it is reading until then
    await expect(view(page).locator('[data-svc-uses-reading]')).toHaveCount(0, { timeout: 30_000 });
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
    const strip = (t: string) => t.split('\n').filter((l) => l.trim() && !/as of|\d\d:\d\d|Found running lens|Leave the Found running lens|✕ clear/.test(l)).sort().join('\n');
    await open(page, '#/?show=all'); const base = strip(await text(page));
    await open(page, '#/?show=all&lens=inferred');
    // R5-18 (RC32): the one lens banner names the lens, what it narrows and its one exit
    await expect(view(page).locator('[data-lens="inferred"]')).toContainText('Found running lens. Showing services found running with no contract');
    expect(strip(await text(page)), 'the lens changes what Home lists').not.toBe(base);
  });
});

// ---- Offerings, the map and metrics ----
test.describe('UC-OFFER-AUTHOR', () => {
  test('[UC-OFFER-AUTHOR] edge: an offering\'s revisions are in version and date order (catalog-11)', async ({ page }) => {
    await open(page, '#/offerings/postgresql?tab=history');
    await unfold(page);
    // a revision reads "name version", never the raw name@version (5282ed2182: no raw form outside kit/Identifier)
    const revs = [...(await text(page)).matchAll(/^postgresql (\d+\.\d+\.\d+)\npublished · (\d{4}-\d\d-\d\d \d\d:\d\d)/gm)].map((m) => ({ v: m[1], at: m[2] }));
    expect(revs.length, 'the offering lists its revisions').toBeGreaterThan(1);
    const byDate = [...revs].sort((a, b) => a.at.localeCompare(b.at)).map((r) => r.v);
    expect(byDate, 'versions in publish order').toEqual([...byDate].sort((a, b) => semver(a) - semver(b)));
  });
});

test.describe('UC-MAP', () => {
  // home-14, as amended by relation services.error=domains (R18 integration, an intended product change): services of no
  // domain are one group and services whose domain Pacto cannot tell another, each group the population its domain filter
  // counts on its page, so a group's figure is its page's
  test('[UC-MAP] edge: the map groups services without a domain in one group, and those of an unknown domain in another (home-14)', async ({ page }) => {
    await open(page, '#/');
    const r = await api(page, 'GET', '/api/fleet/map?groupBy=domain');
    const groups: { key: string; label: string; services: number }[] = r.body?.groups ?? [];
    expect(groups.length, 'the map answers groups').toBeGreaterThan(0);
    expect(groups.reduce((a, g) => a + g.services, 0), 'the groups hold every service').toBe(r.body?.totals?.services);
    const catchAll = groups.filter((g) => /^\(/.test(g.key) && g.key !== '(external)' && g.services > 0);
    expect(catchAll.map((g) => g.key).every((k) => k === '(none)' || k === '(unknown)'), `catch-all domain groups (${catchAll.map((g) => g.label).join(', ')})`).toBe(true);
    expect(new Set(catchAll.map((g) => g.key)).size, 'each catch-all once').toBe(catchAll.length);
    for (const g of catchAll as { key: string; label: string; attention?: { errors: number } }[]) {
      const a = await api(page, 'GET', `/api/fleet/attention?limit=1&businessDomain=${encodeURIComponent(g.key)}`);
      expect(g.attention?.errors ?? 0, `${g.label}: its erring services are the ones its page counts`).toBe(a.body?.services?.errors ?? 0);
    }
  });
});

test.describe('UC-METRICS', () => {
  test('[UC-METRICS] edge: the coverage chart is not empty while its tiles show the series (metrics-11)', async ({ page }) => {
    await open(page, '#/metrics');
    const t = await text(page);
    // the chart's legend states each series' newest point (W1: the answer says what the chart draws, the legend the figures)
    expect(between(t, 'Is the fleet getting easier to check?', 'How long'), 'the coverage chart says match and completeness').toMatch(/Match \d+%[\s\S]*Completeness \d+%/);
    expect(between(t, 'Is the fleet getting easier to check?', 'How long'), 'the chart has the records its tiles read').not.toMatch(/No coverage record/);
  });
  test('[UC-METRICS] edge: the table view covers every change the chart counts (metrics-15)', async ({ page }) => {
    await open(page, '#/metrics');
    // the legend states the served metric.changes once it lands (it reads "Reading the changes…" until then, never 0)
    await expect(view(page)).toContainText(/\d+ changes in all/);
    const n = +((await text(page)).match(/(\d+) changes in all/)?.[1] ?? NaN);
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
    // round 3 W10 (RC33): the item's events are its page's one Audit section, so What Pacto writes links to no second History
    await expect(view(page), 'step 4 has What Pacto writes').toContainText('What Pacto writes', { timeout: 1000 });
  });
  test('[UC-BUILD-WRITE] happy: an offering walked to Publish ends published by digest; the owner hint holds (build-24)', async ({ page }) => {
    // the owner a block published for the first time needs is the plan's to know (R15-forms: only the server judges it):
    // postgres-legacy is new, so an empty owner is the plan's OwnerRequired, in words, at the Owner field of step 3: the
    // draft's plan runs as it is typed (R16-08), so step 3's Continue holds there and never sends the mistake to Review
    await offerTo(page, 3);
    await expect(view(page).locator('.cf-form'), 'Pacto answered that postgres-legacy is not declared yet').toHaveAttribute('data-cfdeclared', 'false');
    await view(page).getByLabel(/^Owner/).fill(''); await page.keyboard.press('Escape');
    await expect(view(page).locator('.cf-form'), 'the plan refuses the empty owner of a first publish, in words, at the Owner field').toContainText(/name the team that owns postgres-legacy/i, { timeout: 20_000 });
    await view(page).locator('[data-cfnext]').filter({ visible: true }).first().click().catch(() => {});
    await expect(page, 'step 3 holds while its owner is refused').toHaveURL(/step=3/);
    // the demo plans what Pacto found running: s3-bucket, declared from its card in the one Declare dialog, ends by digest
    // its one accept path, its Build page behind The catalog door (U42): the drawer opens at once
    // R17-12 (RC101): offered through the offer wizard with it picked, the one flow
    const pub = await offerFound(page, 's3-bucket', { as: 'pat', owner: 'payments' }); // team platform declares an offering (R6-12)
    await pub.click({ timeout: 15_000 });
    await signInAgain(page);
    // written by digest: the result reads in words and its Audit log link carries the digest (U31: never a raw sha256 in copy)
    await expect(view(page).locator('[data-cf-result="Published"]')).toContainText(/\S+ (is published|[0-9.]+ is in your teams' catalog)/, { timeout: 10_000 }); // an offering's result names the catalog it joins
    await expect(view(page).locator('[data-cf-audit]'), 'written by digest').toHaveAttribute('href', /sha256(%3A|:)[0-9a-f]{12}/);
  });
});
