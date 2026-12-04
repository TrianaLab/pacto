// The blind audit's journey and invariant gaps (#600 M12c, docs: blind audit 2026-12-03, suite changes 7, 8 and 11):
// each check drives a flow to its end state, compares the same fact in two places or reads the demo's data through the
// API, and names the DEFECTS.md row of the finding it catches. Titled per use case so gate.mjs counts them.
import { type Page } from '@playwright/test';
import { test, expect, open, view, api, known, settled, title } from './lib';

const dialog = (page: Page) => page.locator('[role=dialog]:visible, dialog[open]').last();
const btn = (page: Page, name: string | RegExp) => view(page).getByRole('button', { name }).or(view(page).getByRole('link', { name })).first();
const num = (s: string | null | undefined) => +(String(s ?? '').match(/\d+/)?.[0] ?? NaN);
// slowMe: the demo serves the API inside the tab; hold /api/me back by 1.5 s at the engine's entry point
const slowMe = (page: Page) => page.addInitScript(() => {
  let real: unknown;
  Object.defineProperty(window, '__pactoServe', { configurable: true, get: () => (real ? (m: string, p: string, ...r: unknown[]) => (/^\/api\/me\b/.test(p) ? new Promise((ok) => setTimeout(ok, 1500)).then(() => (real as (...a: unknown[]) => unknown)(m, p, ...r)) : (real as (...a: unknown[]) => unknown)(m, p, ...r)) : undefined), set: (f) => { real = f; } });
});

// ---- keyboard, palette, Agents panel and the frame ----
test.describe('UC-SEARCH', () => {
  test('[UC-SEARCH] happy: the palette lists commands and Enter runs them (metrics-01)', async ({ page }) => {
    await open(page, '#/');
    await page.keyboard.press('Control+k');
    const pal = page.locator('#search .spal, #search [role=dialog]').first();
    await expect(pal).toBeVisible();
    await known('D-106', async () => {
      await expect(pal, 'an empty palette lists actions').toContainText(/Actions?/i);
      await page.keyboard.type('settings');
      await expect(pal.getByRole('option').first(), 'settings is a command').toContainText(/settings/i, { timeout: 3000 });
      await page.keyboard.press('Enter');
      await expect(page).toHaveURL(/#\/settings/, { timeout: 3000 });
    });
  });
});

test.describe('UC-AGENT', () => {
  test('[UC-AGENT] happy: the top bar Agents panel lists pacto tools on every page (metrics-04, metrics-05)', async ({ page }) => {
    const missing: string[] = [];
    for (const h of ['#/', '#/delivery', '#/build', '#/offerings', '#/sources', '#/metrics']) {
      await open(page, h);
      await page.locator('#connect-btn').click();
      const d = dialog(page);
      await expect(d).toBeVisible();
      if (!/pacto_[a-z_]+/.test(await d.innerText())) missing.push(h);
      await page.keyboard.press('Escape');
    }
    expect(missing, 'pages whose Agents panel names no pacto_* tool').toEqual([]);
    await open(page, '#/');
    // the panel's tools are the server's (/api/agent-tools), never a list of the UI's own
    const served: string[] = (await api(page, 'GET', '/api/agent-tools')).body.tools ?? [];
    await page.locator('#connect-btn').click();
    expect(served.length, 'the server registers its MCP tools').toBeGreaterThan(20);
    await expect(dialog(page).locator('.agt .t1').first()).toBeVisible();
    for (const t of await dialog(page).locator('.agt .t1').allInnerTexts()) expect(served, `${t} is a tool the server registers`).toContain(t.trim());
    const urls = [...(await dialog(page).innerText()).matchAll(/https?:\/\/[^\s]+\/(llms\.txt|mcp)\b/g)].map((m) => m[0]);
    await known('D-108', async () => {
      for (const u of urls) expect((await page.request.get(u)).status(), `${u} answers, or the panel says it is not there offline`).toBe(200);
    });
  });
});

test.describe('UC-HOME', () => {
  test('[UC-HOME] happy: j and k walk the queue and say where you are (home-02)', async ({ page }) => {
    await open(page, '#/');
    await known('D-109', async () => {
      await page.keyboard.press('j'); await page.keyboard.press('j'); await page.keyboard.press('k');
      await expect(page.locator(':focus'), 'j and k focus a queue item').toHaveClass(/prob-row|mq-i/, { timeout: 2000 });
      await expect(page.locator('#live-sum, [role=status]').filter({ hasText: /\b1 of \d+/ }).first(), 'the status line says "n of N"').toBeAttached({ timeout: 2000 });
    });
  });
  test('[UC-HOME] happy: Full screen hides the sidebar and Escape leaves it (home-05)', async ({ page }) => {
    await open(page, '#/');
    await page.locator('#map-fs').click();
    await settled(page);
    await known('D-110', async () => {
      await expect(page.locator('#side'), 'the sidebar is hidden in full screen').toBeHidden({ timeout: 3000 });
      await page.keyboard.press('Escape');
      await expect(page, 'Escape leaves full screen').not.toHaveURL(/#\/graph/, { timeout: 3000 });
    });
  });
  test('[UC-HOME] edge: a slow sign-in still opens Home on your team (home-01)', async ({ page }) => {
    await slowMe(page);
    await open(page, '#/');
    await known('D-111', async () => {
      await expect(view(page).getByText(/Showing: .*\(your team\)/).first(), 'Showing names your team').toBeVisible({ timeout: 5000 });
      expect(page.url(), 'the address does not fall back to show=all').not.toMatch(/show=all/);
    });
  });
  test('[UC-HOME] edge: a chunk that fails to load says so and offers a retry (home-19)', async ({ page }) => {
    await open(page, '#/');
    test.info().annotations.push({ type: 'allow-console', description: 'ERR_CONNECTION_RESET|Failed to fetch dynamically imported module|Importing a module script failed' }, { type: 'allow-lint', description: 'lint:not-on-dashboard$' });
    // every lazily loaded view chunk now fails, as an interrupted connection does
    await page.route(/\/assets\/.*\.js(\?.*)?$/, (r) => r.abort('connectionreset'));
    await page.evaluate(() => { location.hash = '#/delivery/published'; });
    await page.waitForTimeout(2500);
    await expect(page.locator('#app'), 'the page says it could not load').toContainText(/could not load|did not load|failed to load|try again/i, { timeout: 3000 });
    await expect(page.getByRole('button', { name: /retry|try again|reload/i }).first(), 'with a retry').toBeVisible({ timeout: 2000 });
  });
  test('[UC-HOME] edge: a domain from search filters the map (home-06)', async ({ page }) => {
    await open(page, '#/');
    const stats = async () => (await view(page).locator('.map-stats, .stats, [data-live="stats"]').first().innerText().catch(() => '')) + page.url();
    const before = await stats();
    await page.keyboard.press('Control+k');
    await page.keyboard.type('payments');
    const dom = page.locator('#search [role=option]').filter({ hasText: /domain/i }).first();
    await known('D-137', async () => {
      await dom.click({ timeout: 3000 });
      await settled(page);
      await expect.poll(stats, { timeout: 3000, message: 'the map and its stats line follow the domain' }).not.toBe(before);
      await expect(page, 'the map shows the domain').toHaveURL(/payments/);
    });
  });
});

// ---- writes driven to their signed end (the demo signs in as a person, boot.js) ----
test.describe('UC-DECLARE', () => {
  test('[UC-DECLARE] happy: save a draft, accept it and declare signed (contracts-07, contracts-08, contracts-09)', async ({ page }) => {
    await open(page, '#/services/legacy-billing?declare=1&drafts=1');
    const waiting = async () => num(await view(page).locator('summary').filter({ hasText: /^Drafts/ }).first().innerText().catch(() => ''));
    const n0 = await waiting();
    await known('D-117', async () => {
      await view(page).getByRole('button', { name: 'Save draft' }).click({ timeout: 3000 });
      await expect(page.locator('#toast'), 'Save draft says what it saved').toContainText(/Saved draft-\d+/, { timeout: 5000 });
      await open(page, '#/services/legacy-billing?declare=1&drafts=1');
      expect(await waiting(), 'the Drafts count goes up').toBe(n0 + 1);
    });
    await open(page, '#/services/legacy-billing?declare=1&drafts=1');
    await view(page).getByRole('button', { name: 'Accept' }).first().click({ timeout: 3000 });
    await expect(page.locator('#toast'), 'accepting a draft signs it').toContainText(/Declared legacy-billing/, { timeout: 5000 });
    await known('D-119', async () => {
      await open(page, '#/services/legacy-billing?declare=1');
      const d = view(page).getByRole('button', { name: /^Declare legacy-billing/ });
      await expect(d, 'Declare is enabled for a person').toBeEnabled({ timeout: 3000 });
      await d.click();
      await expect(page.locator('#toast'), 'Declare publishes signed').toContainText(/Declared legacy-billing .*@sha256:/, { timeout: 5000 });
    });
  });
});

test.describe('UC-OFFER-ACCEPT', () => {
  test('[UC-OFFER-ACCEPT] happy: Accept and sign ends signed (catalog-14)', async ({ page }) => {
    await open(page, '#/offerings/xbucket?accept=1');
    await known('D-120', async () => {
      for (const [l, v] of [[/version/i, '1.0.0'], [/owner|team/i, 'payments']] as const) { const f = view(page).getByLabel(l).first(); if (await f.count()) await f.fill(v); }
      await view(page).getByRole('button', { name: /Accept and sign/ }).click({ timeout: 3000 });
      const s = page.locator('#pacto-signin');
      if (await s.isVisible().catch(() => false)) await s.getByRole('button', { name: /^Sign in again/ }).click();
      await expect(page.locator('#toast, #app'), 'the acceptance is signed').toContainText(/Accepted xbucket as version|signed by you/, { timeout: 8000 });
    });
  });
});

test.describe('UC-GP-CREATE', () => {
  test('[UC-GP-CREATE] happy: publish from the golden path, then the zip downloads and the result survives a reload (catalog-16, catalog-17)', async ({ page }) => {
    await open(page, '#/golden-paths/http-service/create');
    const fill = async (l: RegExp, v: string) => { const f = view(page).getByLabel(l).first(); if (await f.count()) await f.fill(v); };
    await fill(/^Name/, 'invoice-runs'); await fill(/^Owner/, 'billing'); await fill(/^Namespace/, 'team-billing');
    await known('D-121', async () => {
      await view(page).getByRole('button', { name: /^Publish/ }).first().click({ timeout: 3000 });
      const s = page.locator('#pacto-signin');
      if (await s.isVisible({ timeout: 3000 }).catch(() => false)) await s.getByRole('button', { name: /^Sign in again/ }).click();
      await expect(view(page).getByText(/is declared/).first(), 'the service is declared').toBeVisible({ timeout: 8000 });
      const dl = page.waitForEvent('download', { timeout: 5000 });
      await view(page).getByRole('button', { name: 'Download zip' }).click();
      await dl;
    });
    await known('D-122', async () => {
      await expect(page, 'the result has its own address').toHaveURL(/step=done/, { timeout: 2000 });
      await page.reload(); await settled(page);
      await expect(view(page).getByText(/is declared/).first(), 'the result survives a reload').toBeVisible({ timeout: 5000 });
    });
  });
});

test.describe('UC-OFFER-REQUEST', () => {
  test('[UC-OFFER-REQUEST] happy: every step of a request leads to the next, to its end (catalog-01)', async ({ page }) => {
    const stubs: string[] = [];
    for (const s of [2, 3, 4, 5, 6]) {
      await open(page, `#/offerings/postgresql/create?step=${s}&svc=payments-service`);
      const t = await view(page).innerText();
      const fwd = view(page).locator('a.btn.primary, button.btn.primary').filter({ hasText: /Next|Continue|Review|Request|Submit|Publish|Sign|Done|Open/ }).filter({ visible: true });
      if (/arrives? with/i.test(t) || !(await fwd.count())) stubs.push(`step ${s}`);
    }
    await known('D-113', async () => expect(stubs, 'steps that are stubs or have no way forward').toEqual([]));
  });
});

test.describe('UC-ADD-CLUSTER', () => {
  test('[UC-ADD-CLUSTER] happy: approving a found cluster ends joined (catalog-31)', async ({ page }) => {
    await open(page, '#/sources/add-cluster?how=found&cl=ap-dev&js=4');
    await known('D-114', async () => {
      await view(page).getByRole('link', { name: 'Approve', exact: true }).click({ timeout: 8000 });
      await settled(page);
      const d = dialog(page);
      if (await d.isVisible().catch(() => false)) await d.getByRole('button', { name: /^Approve/ }).click({ timeout: 3000 });
      await expect(page.locator('#app'), 'the cluster ends joined').toContainText(/ap-dev[^]*Joined|Joined[^]*ap-dev/, { timeout: 8000 });
    });
  });
});

test.describe('UC-CONNECT-SOURCE', () => {
  test('[UC-CONNECT-SOURCE] happy: connecting Argo CD reaches an enabled Publish (catalog-20)', async ({ page }) => {
    await open(page, '#/sources/connect?kind=argocd&step=3');
    await known('D-115', async () => {
      await expect(view(page), 'step 3 is no stub').not.toContainText(/arrives? with/i);
      await expect(view(page).getByRole('button', { name: /^Publish/ }).first(), 'Publish is there and enabled').toBeEnabled({ timeout: 3000 });
    });
  });
  test('[UC-CONNECT-SOURCE] edge: an endpoint outside the allowed hosts is refused with its code (catalog-21)', async ({ page }) => {
    await open(page, '#/sources/connect?kind=argocd&step=2');
    await known('D-116', async () => {
      const f = view(page).getByRole('textbox').filter({ visible: true }).first();
      await f.fill('https://evil.example.org', { timeout: 3000 });
      await f.blur();
      await expect(view(page), 'the field says why it is refused').toContainText(/ParameterOutOfRange/, { timeout: 4000 });
    });
  });
});

test.describe('UC-VERSION-HISTORY', () => {
  test('[UC-VERSION-HISTORY] happy: the default Compare draws a diff (contracts-03)', async ({ page }) => {
    await open(page, '#/services/payments-service/contract');
    await known('D-123', async () => {
      await btn(page, /^Compare/).click({ timeout: 3000 });
      await settled(page);
      await expect(view(page).getByRole('heading', { name: /What changed from/ }), 'a compare heading').toBeVisible({ timeout: 4000 });
      await expect(view(page).locator('.diff, pre.code.diff, [data-diff], .dlt, ins, del').first(), 'and a diff under it').toBeVisible({ timeout: 4000 });
    });
  });
});

// ---- Delivery: the decision dialog, its end state and the counts ----
test.describe('UC-APPROVE', () => {
  test('[UC-APPROVE] happy: the approve dialog names the change, its impact, consumers and signer (home-03, delivery-12)', async ({ page }) => {
    // the first change in Needs you that a person approves
    await open(page, '#/delivery');
    await view(page).getByRole('button', { name: /^Approve/ }).first().click({ timeout: 8000 });
    const d = dialog(page);
    await expect(d).toBeVisible();
    const t = (await d.locator('h2, h3, header').first().innerText()).trim();
    expect(t, 'the dialog title is words, not a raw id').not.toMatch(/^[a-z-]+:[a-z0-9-]+/);
    await known('D-126', async () => { for (const s of ['Impact', 'Consumers', 'Signer']) await expect(d, `the dialog has a ${s} row`).toContainText(s, { timeout: 1000 }); });
  });
});

test.describe('UC-PROMOTE', () => {
  test('[UC-PROMOTE] happy: Confirm perf ends confirmed, not copied (delivery-02)', async ({ page }) => {
    await open(page, '#/delivery');
    const c = view(page).getByRole('button', { name: /Confirm perf/ }).first();
    await known('D-124', async () => {
      await c.click({ timeout: 3000 });
      await expect(page.locator('#toast'), 'it does not copy a command instead').not.toContainText(/Copied the command/, { timeout: 2000 });
      await expect(page.locator('#app, #toast'), 'the confirmation is recorded').toContainText(/confirmed/i, { timeout: 4000 });
    });
  });
  test('[UC-PROMOTE] edge: the sidebar badge equals the changes that need you (delivery-20)', async ({ page }) => {
    await open(page, '#/delivery');
    const badge = num(await page.locator('#side a[href="#/delivery"]').innerText());
    const page_ = num((await view(page).getByText(/\d+ need you/).first().innerText().catch(() => '')));
    await known('D-127', async () => { expect(badge, 'the sidebar shows a count').not.toBeNaN(); expect(badge).toBe(page_); });
  });
});

// ---- Metrics: a percentage agrees with its fraction ----
test.describe('UC-METRICS', () => {
  test('[UC-METRICS] edge: every percentage agrees with the fraction beside it (metrics-07)', async ({ page }) => {
    await open(page, '#/metrics');
    const t = await view(page).innerText();
    // the fraction may sit on the line under its percentage (a tile: "75%" over "39 of 111 fully described")
    const bad = [...t.matchAll(/(\d+)%(?:(?!\d+%)[\s\S]){0,40}?\b(\d+) of (\d+)\b/g)].filter(([, p, a, b]) => +b > 0 && Math.abs(+p - Math.round((100 * +a) / +b)) > 1).map((m) => m[0]);
    expect(t, 'the tiles draw a percentage over its fraction').toMatch(/\d+%\s+\d+ of \d+/);
    await known('D-247', async () => expect(bad, 'percentages that disagree with their fraction').toEqual([]));
  });
});

// ---- the demo's data (suite change 11), read through the API the dashboard reads ----
test.describe('UC-OWNERS', () => {
  test('[UC-OWNERS] edge: each team has one name in the demo (home-22, delivery-21, metrics-17)', async ({ page }) => {
    await open(page, '#/');
    const r = await api(page, 'GET', '/api/fleet/entities?kinds=owner&limit=500');
    const names: string[] = (r.body?.items ?? r.body?.entities ?? []).map((e: { name?: string; label?: string }) => e.name ?? e.label ?? '').filter(Boolean);
    const norm = (n: string) => n.replace(/^team[-/]|-team$/g, '');
    const groups = new Map<string, string[]>(); for (const n of names) groups.set(norm(n), [...(groups.get(norm(n)) ?? []), n]);
    const aliases = [...groups.values()].filter((g) => g.length > 1).map((g) => g.join(' = '));
    expect(names.length, 'the demo lists its owners').toBeGreaterThan(0);
    await known('D-130', async () => expect(aliases, 'one team under several names').toEqual([]));
  });
});

test.describe('UC-PUBLISH', () => {
  test('[UC-PUBLISH] edge: published versions are real versions, never synthetic refs (delivery-26, delivery-28)', async ({ page }) => {
    let t = '';
    for (const h of ['#/delivery/published', '#/audit']) { await open(page, h); t += await view(page).innerText(); }
    await known('D-131', async () => expect(t.match(/@ref-[\w.-]+|\bref-\d+\.\d+\.\d+-\d+\b/g) ?? [], 'synthetic refs').toEqual([]));
  });
});

// ---- lifecycle dialogs have their confirm button ----
test.describe('UC-SERVICE-LIFECYCLE', () => {
  for (const [id, at, act, confirm] of [
    ['D-133', '#/services/payments-service', /^Deprecate service/, /^Deprecate/],
    ['D-134', '#/services/payments-service', /^Request: remove|^Remove/, /^Request: remove/],
  ] as const) {
    test(`[UC-SERVICE-LIFECYCLE] edge: ${String(act).slice(2, 22)} opens a dialog with its confirm button (contracts-16, contracts-17)`, async ({ page }) => {
      await open(page, at);
      const more = view(page).locator('summary[aria-label="More actions"]').filter({ visible: true }).first();
      if (await more.count()) await more.click();
      await known(id, async () => {
        await view(page).locator('button, a, [role=menuitem]').filter({ hasText: act }).filter({ visible: true }).first().click({ timeout: 3000 });
        const d = dialog(page);
        await expect(d.getByRole('button', { name: confirm }), 'the dialog can confirm, or refuses with a code').toBeVisible({ timeout: 3000 });
      });
    });
  }
});

test.describe('UC-OFFER-AUTHOR', () => {
  test('[UC-OFFER-AUTHOR] edge: Retire offering opens a confirm that can retire (catalog-13)', async ({ page }) => {
    await open(page, '#/offerings/postgresql');
    const more = view(page).locator('summary[aria-label="More actions"]').filter({ visible: true }).first();
    if (await more.count()) await more.click();
    await known('D-135', async () => {
      await view(page).locator('button, [role=menuitem]').filter({ hasText: /^Retire offering/ }).first().click({ timeout: 3000 });
      await expect(dialog(page).getByRole('button', { name: /^Retire/ }), 'a Retire button, not Close only').toBeVisible({ timeout: 3000 });
    });
  });
  test('[UC-OFFER-AUTHOR] edge: every offering card can be requested or reviewed (catalog-07)', async ({ page }) => {
    await open(page, '#/offerings');
    const cards = view(page).locator('article');
    const lacking = await cards.evaluateAll((as) => as.filter((a) => !/Request|Review and accept/.test(a.textContent || '')).map((a) => (a.querySelector('h3, h2')?.textContent || '?').trim()));
    await known('D-139', async () => expect(lacking, 'offering cards with no Request').toEqual([]));
  });
});

// ---- the audit's last text, layout and dialog gaps (each red on the demo first) ----
test.describe('UC-AUTONOMY', () => {
  test('[UC-AUTONOMY] edge: a raise the plan refuses names the level in words and cannot be asked (delivery-06)', async ({ page }) => {
    await open(page, '#/delivery?show=all');
    const chips = view(page).locator('[data-tok]');
    let found = false;
    for (let i = 0; i < await chips.count() && !found; i++) {
      await chips.nth(i).click();
      const raise = dialog(page).locator('button[data-act^="raise:"]');
      if (await raise.count()) { await raise.first().click(); found = true; } else await page.keyboard.press('Escape');
    }
    expect(found, 'a chip offers its next step up').toBe(true);
    const d = dialog(page);
    await expect(d).toContainText(/refused/i);
    await known('D-226', async () => {
      await expect(d.locator('h2, h3').first(), 'the title names the level in words').not.toContainText(/auto-nonbreaking|autonomous|observe|advise/);
      await expect(d.getByRole('button', { name: /^Ask$/ }), 'a refused plan cannot be asked').toBeDisabled({ timeout: 2000 });
    });
  });
});

test.describe('UC-FEED', () => {
  test('[UC-FEED] edge: a ladder chip names its state, not the whole question (delivery-14)', async ({ page }) => {
    await open(page, '#/delivery?show=all');
    const caps = await view(page).locator('[data-tok]').allInnerTexts();
    expect(caps.length).toBeGreaterThan(0);
    await known('D-227', async () => expect(caps.filter((c) => /\?|^\s*,|\n\s*,/m.test(c)).map((c) => c.replace(/\s+/g, ' ').slice(0, 80)), 'chips captioned with a leading comma or a question').toEqual([]));
  });
  test('[UC-FEED] edge: the delivery Code dialog names the files and the OCI reference it publishes (delivery-22)', async ({ page }) => {
    await open(page, '#/delivery');
    await view(page).getByRole('button', { name: /Code/ }).first().click();
    const d = dialog(page);
    await expect(d).toContainText(/environments\.yaml/);
    await known('D-231', async () => expect(d, 'an oci:// reference or registry path to pull it from').toContainText(/oci:\/\/|ghcr\.io\/|\bregistry\.[\w.-]+\//, { timeout: 2000 }));
  });
});

test.describe('UC-GP-ACCEPT', () => {
  test('[UC-GP-ACCEPT] edge: an inferred golden path the list shows opens its own page (catalog-19)', async ({ page }) => {
    await open(page, '#/offerings?tab=golden-paths');
    await expect(view(page)).toContainText('springboot-service');
    await open(page, '#/golden-paths/springboot-service');
    const t = await view(page).innerText();
    await known('D-228', async () => {
      expect(t, 'the page draws the golden path the list shows').not.toMatch(/No golden path named/);
      expect(t, 'a sentence ends before the next starts').not.toMatch(/\b[a-z]{2,}\.[A-Z][a-z]/);
    });
  });
});

test.describe('UC-METRICS', () => {
  test('[UC-METRICS] edge: the Showing filter sits in the page header row (metrics-13)', async ({ page }) => {
    await open(page, '#/metrics');
    const show = view(page).getByRole('button', { name: /^Showing:/ }).first();
    const [s, h] = [await show.boundingBox(), await title(page).boundingBox()];
    await known('D-229', async () => expect(s!.y, 'Showing starts above the bottom of the page title').toBeLessThan(h!.y + h!.height));
  });
  test('[UC-METRICS] edge: the publish-to-promotion chart has an axis (metrics-12)', async ({ page }) => {
    await open(page, '#/metrics');
    const sec = view(page).locator('section, .card').filter({ has: page.getByText('How long from publish to promotion?', { exact: true }) }).last();
    await expect(sec).toBeVisible();
    await known('D-230', async () => expect(await sec.locator('svg text, .axis, [class*=tick]').count(), 'tick labels on the hours axis').toBeGreaterThanOrEqual(2));
  });
});

test.describe('UC-CONNECT-SOURCE', () => {
  test('[UC-CONNECT-SOURCE] edge: the source inspectors read as sentences and count one unit (catalog-28)', async ({ page }) => {
    await open(page, '#/sources?focus=src%3Apacto');
    const pacto = await page.locator('main').innerText();
    await open(page, '#/sources?focus=src%3Acloud');
    const cloud = await page.locator('main').innerText();
    const kinds = (await view(page).innerText()).match(/(\d+) of (\d+) kinds connected/);
    const side = (await page.locator('nav, aside').filter({ hasText: 'Data sources' }).first().innerText()).match(/(\d+) of (\d+)/);
    expect(kinds && side, 'the page and the sidebar both count sources').toBeTruthy();
    await known('D-232', async () => {
      expect(pacto, 'plural subject, plural verb').not.toMatch(/\binstallations is\b/);
      expect(cloud, 'no chart value path in a sentence').not.toMatch(/\bcontroller\.[a-z]\w*/);
      expect(side?.slice(1), 'the sidebar counts what the page counts').toEqual(kinds?.slice(1));
    });
  });
});

test.describe('UC-AGENT', () => {
  test('[UC-AGENT] edge: each Agent prompt on Home names its own item (catalog-38)', async ({ page }) => {
    await open(page, '#/');
    const labels = await view(page).getByRole('button', { name: /^Agent prompt:/ }).evaluateAll((bs) => bs.filter((b) => (b as HTMLElement).offsetParent || b.getClientRects().length).map((b) => b.getAttribute('aria-label') || ''));
    expect(labels.length).toBeGreaterThan(1);
    await known('D-233', async () => expect([...new Set(labels.filter((l, i) => labels.indexOf(l) !== i))], 'two prompts with the same label').toEqual([]));
  });
});

test.describe('UC-EXPLAIN-CAUSE', () => {
  test('[UC-EXPLAIN-CAUSE] edge: the cause drill names owner and provider and counts its rows (home-08)', async ({ page }) => {
    await open(page, '#/?drill=checks%3Aorders-service%3Aruntime');
    const dr = page.locator('.drill');
    await expect(dr.locator('a.fn-drill').first()).toBeVisible({ timeout: 10000 });
    const t = await dr.innerText();
    const said = num(t.match(/(\d+) findings? fail/)?.[1]);
    const rows = await dr.locator('a.fn-drill').count();
    await known('D-234', async () => {
      expect(t, 'an Owner column').toMatch(/\bOwner\b/);
      expect(t, 'a Provider column').toMatch(/\bProvider\b/);
      expect(said, '"N findings fail" counts the rows it lists').toBe(rows);
      expect(t, 'a space before the environment').not.toMatch(/ in(?:prod|staging|test)\b/);
    });
  });
});

test.describe('UC-HOME', () => {
  test('[UC-HOME] edge: a heading that appears twice in one view gives one count (home-11)', async ({ page }) => {
    await open(page, '#/?show=payments');
    await expect(view(page).getByRole('heading', { name: /^Waiting for you/ }).first()).toBeVisible();
    const hs = (await view(page).locator('h2, h3').allInnerTexts()).map((h) => h.replace(/\s+/g, ' ').trim());
    const counts = new Map<string, Set<string>>();
    for (const h of hs) { const m = h.match(/^(\D+?)\s*\(?(\d+)\)?$/); if (m) counts.set(m[1], (counts.get(m[1]) ?? new Set()).add(m[2])); }
    await known('D-235', async () => expect([...counts].filter(([, n]) => n.size > 1).map(([h, n]) => `${h}: ${[...n].join(' vs ')}`), 'one heading, one count').toEqual([]));
  });
});

test.describe('UC-DECLARE', () => {
  test('[UC-DECLARE] edge: the header names each control once and the CLI hint matches its MCP tool (contracts-12)', async ({ page }) => {
    await open(page, '#/services/legacy-billing?declare=1&drafts=1');
    await expect(btn(page, /^Declare it$/)).toBeVisible();
    expect(await view(page).locator('.ph-actions').count(), 'the page header has its action row').toBeGreaterThan(0);
    const head = await view(page).locator('.ph-actions').first().locator('button:visible, a:visible').allInnerTexts();
    const shown = head.map((t) => t.replace(/\s+/g, ' ').trim()).filter(Boolean);
    const hints = (await view(page).innerText()).split('\n').map((t) => t.match(/Agent pacto (\w+) (\w+).*· MCP (pacto_\w+)/)).filter(Boolean) as RegExpMatchArray[];
    expect(hints.length).toBeGreaterThan(0);
    await known('D-236', async () => {
      expect([...new Set(shown.filter((t, i) => shown.indexOf(t) !== i))], 'two header controls read the same').toEqual([]);
      expect(hints.filter(([, a, b, tool]) => tool !== `pacto_${a}` && !tool.endsWith(`_${b}`)).map((m) => m[0].slice(0, 120)), 'the MCP tool runs what the CLI command runs').toEqual([]);
    });
  });
  test('[UC-DECLARE] edge: the proposal drawing keeps the space after a key (contracts-13)', async ({ page }) => {
    await open(page, '#/services/legacy-billing?declare=1&drafts=1');
    const labels = await view(page).locator('svg text').evaluateAll((ts) => ts.map((t) => t.textContent || ''));
    expect(labels.some((l) => /dependencies\./.test(l))).toBe(true);
    await known('D-237', async () => expect(labels.filter((l) => /\b[a-z][\w.-]*\.[\w-]+:[^\s/]/.test(l)), 'a "key: value" label with no space').toEqual([]));
  });
});

test.describe('UC-CHECK-CHANGE', () => {
  test('[UC-CHECK-CHANGE] edge: the impact drawing keeps its labels inside and readable (contracts-23)', async ({ page }) => {
    await open(page, '#/services/payments/changes');
    await expect(view(page).getByText(/Incompatible/).first()).toBeVisible();
    const card = view(page).locator('section, .card').filter({ hasText: /^Who does payments/ }).first();
    const box = (await card.boundingBox())!;
    const labels = await card.locator('svg text').evaluateAll((ts) => ts.map((t) => { const r = t.getBoundingClientRect(); return { t: t.textContent || '', l: r.left, r: r.right }; }));
    expect(labels.length).toBeGreaterThan(0);
    await known('D-238', async () => {
      expect(labels.filter((x) => x.l < box.x - 1 || x.r > box.x + box.width + 1).map((x) => x.t.slice(0, 60)), 'labels that spill out of the card').toEqual([]);
      expect(labels.filter((x) => /\w\.\w+\[[^\]]+\]\./.test(x.t)).map((x) => x.t.slice(0, 60)), 'a raw JSON path as a label').toEqual([]);
    });
  });
  test('[UC-CHECK-CHANGE] edge: every consumer chip names its cluster and service (contracts-24)', async ({ page }) => {
    await open(page, '#/services/payments/changes');
    const chips = (await view(page).getByRole('link').filter({ hasText: /^(?!Home$|payments$|Contract diff$|Check another$)/ }).evaluateAll((as) => as.filter((a) => /#\/services\/(?!payments\b)/.test(a.getAttribute('href') || '')).map((a) => (a.textContent || '').replace(/\s+/g, ' ').trim())));
    expect(chips.length).toBeGreaterThan(1);
    await known('D-239', async () => expect(chips.filter((c) => !/\S \/ \S/.test(c)), 'a consumer chip without "cluster / service"').toEqual([]));
  });
});

// ---- the audit's last C gaps (M12c fix): the history strip, the revision pickers, the canvas map, a deep link and an
// engine or chunk that fails to load on Build and on an offering ----
const HIST = '#/services/payments-service/contract';
const day = (s: string | null) => String(s ?? '').match(/\d{4}-\d\d-\d\d/)?.[0] ?? '';
test.describe('UC-VERSION-HISTORY', () => {
  test('[UC-VERSION-HISTORY] edge: revisions are in date order and the strip agrees with the history (contracts-06)', async ({ page }) => {
    await open(page, HIST);
    const sec = view(page).locator('figure').filter({ hasText: 'How has this contract changed over time?' }).first();
    // the groups list newest first: each group's dates do not run past the group above it
    const groups = (await sec.locator('.vgh').allInnerTexts()).map((g) => [...g.matchAll(/\d{4}-\d\d-\d\d/g)].map((m) => m[0]));
    expect(groups.length, 'the history groups its revisions').toBeGreaterThan(1);
    const ends = groups.map((g) => g.at(-1)!);
    expect(ends, 'the groups run newest first').toEqual([...ends].sort().reverse());
    expect(groups.filter((g) => g[0] > g.at(-1)!), 'a group whose first date is after its last').toEqual([]);
    const win = (await sec.getByText(/^Window \d{4}/).first().innerText()).match(/\d{4}-\d\d-\d\d/g) ?? [];
    expect(win[1], 'the window ends on the newest revision').toBe(ends[0]);
    await known('D-240', async () => {
      expect(day(await sec.getByRole('slider', { name: 'Start of the range' }).getAttribute('aria-valuetext')), 'the strip starts where the window starts').toBe(win[0]);
      expect(day(await sec.getByRole('slider', { name: 'End of the range' }).getAttribute('aria-valuetext')), 'the strip ends where the window ends').toBe(win[1]);
    });
  });
  test('[UC-VERSION-HISTORY] edge: the jump field suggests on an empty focus (contracts-26)', async ({ page }) => {
    await open(page, HIST);
    const j = view(page).locator('input[name=j]').first();
    await j.click();
    await known('D-241', async () => expect(page.locator('[role=listbox]:visible [role=option]').first(), 'an empty Jump to a version lists versions to pick').toBeVisible({ timeout: 2000 }));
  });
  test('[UC-VERSION-HISTORY] edge: Enter keeps the typed versions in ?compare= (contracts-27)', async ({ page }) => {
    await open(page, HIST);
    for (const [n, v] of [['a', '1.1.0'], ['b', '2.0.1']]) { const f = view(page).locator(`input[name=${n}]`).first(); await f.fill(''); await f.pressSequentially(v, { delay: 30 }); }
    await view(page).locator('input[name=b]').first().press('Enter');
    await expect.poll(() => page.evaluate(() => decodeURIComponent(location.hash)), { message: 'the typed pair is the compare' }).toContain('compare=1.1.0..2.0.1');
    await expect(view(page).locator('h2').filter({ hasText: 'What changed from 1.1.0 to 2.0.1' })).toBeVisible();
    for (const [n, v] of [['a', '1.1.0'], ['b', '2.0.1']]) await expect(view(page).locator(`input[name=${n}]`).first(), `${n} keeps what was typed`).toHaveValue(v);
  });
});

// mapFrames: record what the fleet map canvas draws in its latest frame: each dot (arc) and each label (fillText), in
// CSS pixels. A frame starts with the full-canvas background fill.
type Frame = { t: { s: string; l: number; r: number; y: number }[]; d: { x: number; y: number; r: number }[] };
const mapFrames = (page: Page) => page.addInitScript(() => {
  const P = CanvasRenderingContext2D.prototype as unknown as Record<string, (...a: number[]) => unknown>, w = window as unknown as { __fr: unknown };
  let cur = { t: [] as unknown[], d: [] as unknown[] }; w.__fr = cur;
  const on = (c: CanvasRenderingContext2D) => c.canvas?.id === 'cv';
  const fr = P.fillRect, ft = P.fillText as unknown as (s: string, x: number, y: number) => void, arc = P.arc;
  P.fillRect = function (this: CanvasRenderingContext2D, x: number, y: number, ww: number) { if (on(this) && x === 0 && y === 0 && ww >= this.canvas.clientWidth - 1) w.__fr = cur = { t: [], d: [] }; return fr.apply(this, [x, y, ww, arguments[3]]); };
  (P as unknown as { fillText: unknown }).fillText = function (this: CanvasRenderingContext2D, s: string, x: number, y: number) {
    if (on(this)) { const m = this.measureText(s).width, a = this.textAlign; const l = a === 'center' ? x - m / 2 : a === 'right' || a === 'end' ? x - m : x; cur.t.push({ s, l, r: l + m, y }); }
    return ft.call(this, s, x, y);
  };
  P.arc = function (this: CanvasRenderingContext2D, x: number, y: number, r: number) { if (on(this)) cur.d.push({ x, y, r }); return arc.apply(this, [...arguments] as number[]); };
});
const frame = async (page: Page): Promise<Frame> => { await page.waitForTimeout(1200); return page.evaluate(() => (window as unknown as { __fr: Frame }).__fr); };
const step = (page: Page) => page.locator('#ladder [aria-current="step"]').textContent();

test.describe('UC-MAP', () => {
  test('[UC-MAP] edge: every service dot on the Names level has its name (home-16)', async ({ page }) => {
    await mapFrames(page);
    await open(page, '#/');
    await page.locator('#ladder button', { hasText: 'Names' }).click();
    await expect.poll(() => step(page)).toBe('Names');
    const f = await frame(page);
    // a service dot is the commonest small radius; a name sits beside its dot, above it or under it
    const rs = f.d.filter((d) => d.r > 1.5 && d.r < 15).map((d) => d.r.toFixed(1));
    const rpx = +[...new Set(rs)].sort((a, b) => rs.filter((x) => x === b).length - rs.filter((x) => x === a).length)[0];
    const dots = f.d.filter((d) => Math.abs(d.r - rpx) < 0.05 && d.x > 0 && d.y > 0);
    expect(dots.length, 'the Names level draws service dots').toBeGreaterThan(3);
    const near = (d: Frame['d'][0]) => f.t.some((t) => Math.max(t.l - d.x, 0, d.x - t.r) <= d.r + 24 && Math.abs(t.y - d.y) <= d.r + 24);
    const bare = dots.filter((d) => !near(d)).length;
    await known('D-242', async () => expect(bare, `service dots with no name of ${dots.length}`).toBe(0));
  });
  test('[UC-MAP] edge: Group by Team returns to Groups and draws whole group titles (home-18)', async ({ page }) => {
    await mapFrames(page);
    await open(page, '#/');
    await expect.poll(() => step(page), { message: 'Home opens on the highlighted item' }).toBe('Names');
    await view(page).locator('button[data-v=team]').click();
    await expect(page).toHaveURL(/group=team/);
    await known('D-243', async () => expect.poll(() => step(page), { timeout: 3000, message: 'a new grouping starts on Groups' }).toBe('Groups'));
    // the whole fleet by team, fitted: each team bubble carries its whole title
    await open(page, '#/?group=team&show=all');
    await page.locator('#zfit').click();
    await expect.poll(() => step(page)).toBe('Groups');
    const drawn = (await frame(page)).t.map((t) => t.s);
    const groups: string[] = ((await api(page, 'GET', '/api/fleet/map?groupBy=team')).body?.groups ?? []).filter((g: { services: number }) => g.services > 0).map((g: { label: string }) => g.label);
    expect(groups.length, 'the fleet has teams').toBeGreaterThan(1);
    const whole = (l: string) => drawn.some((t) => t === l || t.startsWith(`${l} ·`));
    await known('D-244', async () => expect(groups.filter((l) => !whole(l)), 'team bubbles whose title is cut or missing').toEqual([]));
  });
});

test.describe('UC-METRICS', () => {
  test('[UC-METRICS] edge: a deep link and a click give the same default scope (metrics-10)', async ({ page }) => {
    await slowMe(page);
    const shown = () => view(page).getByText(/^Showing:/).first().innerText();
    await open(page, '#/');
    await page.waitForTimeout(2000);
    await page.locator('#side a[href="#/metrics"]').first().click();
    await expect(view(page).locator('h1')).toHaveText(/Metrics/);
    const clicked = await shown();
    await open(page, '#/metrics');
    await known('D-245', async () => expect(await shown(), 'a deep link opens on the scope a click opens').toBe(clicked));
  });
});

// an engine or a chunk that fails to load says so with a retry, on Build and on an offering (as home-19)
test.describe('UC-BUILD-WRITE', () => {
  test('[UC-BUILD-WRITE] edge: an engine that fails to load on Build says so and offers a retry (build-33)', async ({ page }) => {
    test.info().annotations.push({ type: 'allow-console', description: 'Pacto engine (failed to load|stopped: it did not load)|ERR_CONNECTION_RESET|Failed to load resource|WebAssembly' }, { type: 'allow-lint', description: 'lint:' });
    await page.route(/\/app\.wasm(\?.*)?$/, (r) => r.abort('connectionreset'));
    await page.goto(`?live=0#/build`);
    await page.waitForTimeout(4000);
    await known('D-246', async () => {
      await expect(page.locator('body'), 'the page says the engine did not load').toContainText(/could not load|did not load|failed to load|try again/i, { timeout: 3000 });
      await expect(page.getByRole('button', { name: /retry|try again|reload/i }).first(), 'with a retry').toBeVisible({ timeout: 2000 });
    });
  });
});
test.describe('UC-OFFER-AUTHOR', () => {
  test('[UC-OFFER-AUTHOR] edge: a chunk that fails to load on an offering says so and offers a retry (catalog-39)', async ({ page }) => {
    await open(page, '#/');
    test.info().annotations.push({ type: 'allow-console', description: 'ERR_CONNECTION_RESET|Failed to fetch dynamically imported module|Importing a module script failed' }, { type: 'allow-lint', description: 'lint:not-on-dashboard$' });
    await page.route(/\/assets\/.*\.js(\?.*)?$/, (r) => r.abort('connectionreset'));
    await page.evaluate(() => { location.hash = '#/offerings/postgresql'; });
    await page.waitForTimeout(2500);
    await expect(page.locator('#app'), 'the page says it could not load').toContainText(/could not load|did not load|failed to load|try again/i, { timeout: 3000 });
    await expect(page.getByRole('button', { name: /retry|try again|reload/i }).first(), 'with a retry').toBeVisible({ timeout: 2000 });
  });
});
