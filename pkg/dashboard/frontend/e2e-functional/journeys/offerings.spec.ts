// Offerings and golden paths: request an offering with edited values, accept an inferred one, author and retire,
// create a service from a golden path, accept a template (#600 M12b; use-cases.yaml UC-OFFER-*, UC-GP-*).
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import yaml from 'js-yaml';
import type { Locator } from '@playwright/test';
import { test, expect, open, view, title, api, ctl, act, unknownEntity, refusedWithReason, codeOf, settled, fx, signInAgain, publishes } from './lib';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROUTES = ['route-map.yaml', 'extra-routes.yaml'].flatMap((f) => (yaml.load(fs.readFileSync(path.join(HERE, '..', f), 'utf8')) as { routes: { id: string; dashboard: string }[] }).routes);

const SVC = fx('payments-service'); // a service that uses PostgreSQL already (J3b)
const OFFER = 'postgresql'; // a declared offering with tunable parameters (names.mjs: postgresql)
const INFERRED = 's3-bucket'; // the inferred offering waiting for review (names.mjs: kafka-topic)
const GP = 'http-service'; // the demo's golden path (names.mjs: go-http-postgres)

test.describe('UC-OFFER-REQUEST', () => {
  // the journeys count clicks on visible navigation from a cold Home (#600 M16 phase 10)
  const counter = () => { let n = 0; return { n: () => n, click: async (l: Locator) => { n++; await l.click(); } }; };
  const NO_PG = 'payments-webhooks'; // the seeded payments-team service that uses no PostgreSQL (seed_spec_test.go)
  // the demo seeds every starter catalog offering (#600 M16 phase 13b-2): Offerings lists them with their categories,
  // each named as from the Pacto starter catalog, and Build names them the same way
  test('[UC-OFFER-REQUEST] edge: the starter catalog offerings are listed with their own categories, from the Pacto starter catalog', async ({ page }) => {
    await open(page, '#/offerings');
    await expect(view(page).locator('[data-starter="agent-sandbox"]'), 'agent-sandbox is from the starter catalog').toHaveText(/from the Pacto starter catalog/);
    await expect(view(page).getByRole('link', { name: 'ai', exact: true }), 'its category ai is a filter').toBeVisible();
    // what you can choose folds on each card (13c), and what you cannot request folds under the grid, counted whole (13e)
    // each offering draws its family's model (13c): an agent sandbox is drawn as its own model, not as an environment
    await expect(view(page).locator('[data-ent="off:agent-sandbox"] [data-model]')).toHaveAttribute('data-model', 'offering-sandbox');
    const choose = view(page).locator('[data-ent="off:agent-sandbox"] details.ocard-ch > summary');
    await expect(choose).toHaveText('What you can choose');
    await choose.click(); await expect(view(page).locator('[data-ent="off:agent-sandbox"] details.ocard-ch .shape')).toBeVisible();
    await expect(view(page).locator('[data-not-available] > summary')).toHaveText(/^Not available to you \(\d+\)$/);
    await open(page, '#/build/catalog');
    await expect(view(page).locator('[data-bk-off="agent-sandbox"]'), 'Build names it the same way').toContainText('from the Pacto starter catalog');
  });
  // Request opens the service builder with the offering added (cold test 1, R3): one flow, one review, what the app receives
  test('[UC-OFFER-REQUEST] happy: REQUEST A DATABASE from Home to its result page in 7 clicks or fewer, through the service builder, then J3 reads it on the service and How it is built', async ({ page }) => {
    await open(page, '#/');
    const c = counter();
    await c.click(page.locator('.side a[href="#/offerings"]').first());
    await c.click(view(page).locator(`[data-request="${OFFER}"]`));
    await expect(page, 'Request opens Build a service with the offering to add').toHaveURL(/#\/build\/service\?add=postgresql/);
    await view(page).locator('[data-cb-pick]').fill(NO_PG); // a name that names a service opens its builder as it is typed
    await expect(page).toHaveURL(new RegExp(`#/services/${NO_PG}\\?edit=1`));
    await expect(view(page).locator(`.cb-room .iso-n[data-name^="${OFFER}"]`), 'the offering is added at once').toBeVisible({ timeout: 30_000 });
    // what the app receives opens on request from the connection listed under Your changes (cold test 2 M2)
    await c.click(view(page).locator(`[data-cb-conn="${NO_PG} uses ${OFFER}"]`));
    await expect(view(page).locator('[data-cb-secret]'), 'what the app receives, with the real Secret name').not.toContainText('{name}');
    await c.click(view(page).locator('[data-cf-review]'));
    const d = page.locator('[data-cf-drawer]');
    // cold test 5 C14: the new database and its connection are two steps, the connection with the environments
    await expect(d.locator('.cf-sents'), 'Review and publish says the request, with the environments').toContainText(`Add a ${OFFER} database`);
    await expect(d.locator('.cf-sents'), 'the block and its connection are one change (cold test 11 C17)').toContainText(`Add a ${OFFER} database for ${NO_PG} in`);
    await expect(d.locator('[data-cf-version]'), 'and the version it goes to').toContainText(/ follows \d|first version/, { timeout: 20_000 });
    await expect(d.locator('pre.code').filter({ visible: true }), 'the YAML stays folded').toHaveCount(0);
    const pub = d.locator('[data-cf-publish]');
    await expect(pub).toBeEnabled({ timeout: 15_000 });
    await expect(pub, 'cold test 13 M3: the button names the version the publish makes').toHaveText(new RegExp(`^Publish ${NO_PG} \\d+\\.\\d+\\.\\d+$`));
    await c.click(pub); await signInAgain(page);
    await expect(view(page).locator('[data-cb-bar]'), 'the service and its version are named, once').toContainText(new RegExp(`${NO_PG} \\d+\\.\\d+\\.\\d+ (is )?published`), { timeout: 30_000 });
    await c.click(view(page).locator(`[data-cb-follow-off="${OFFER}"]`));
    await expect(page, 'the result has its own address').toHaveURL(new RegExp(`#/offerings/requests/${NO_PG}\\.${OFFER}`), { timeout: 15_000 });
    await expect(view(page).locator('.rq-steps li')).toHaveText(['Requested', 'Approved', 'Creating', 'Ready']);
    await expect(view(page).locator('[data-rq-at]'), 'a published request is creating until the provider reports Ready').toHaveAttribute('data-rq-at', /Creating|Ready/);
    expect(c.n(), 'REQUEST A DATABASE in 7 clicks or fewer').toBeLessThanOrEqual(7);
    // J3: the service uses it at once, as a data box with its own page (cold test 3, M11), which names its offering; How it
    // is built answers how without #/interfaces or #/adapters
    await c.click(view(page).locator('[data-rq-open]'));
    const box = view(page).getByRole('region', { name: /^Data/ }).locator(`a[href="#/services/${NO_PG}/data/${OFFER}"]`).first();
    await expect(box, `${NO_PG} uses PostgreSQL, as a data box`).toBeVisible({ timeout: 30_000 });
    await c.click(box);
    await expect(page).toHaveURL(new RegExp(`#/services/${NO_PG}/data/`));
    await c.click(view(page).locator(`a[href="#/offerings/${OFFER}"]`).first());
    await expect(title(page)).toHaveText(OFFER);
    await c.click(view(page).locator('.tabs a', { hasText: 'How it is built' }));
    await expect(view(page).locator('#impl-h'), 'one interface and its adapters').toContainText(/1 interface · \d+ adapters?/);
    expect(page.url()).not.toMatch(/#\/(interfaces|adapters)\//);
  });
  test('[UC-OFFER-REQUEST] edge: J3b on a service that uses it already selects it to change its settings, an unknown offering is said so and a value outside its range is refused at its field', async ({ page }) => {
    await open(page, `#/offerings/${OFFER}/request?for=${SVC}`);
    await expect(page, 'the old Request address opens the service\'s builder').toHaveURL(new RegExp(`#/services/${SVC}\\?edit=1`));
    await expect(view(page).locator('[data-cb-msg]')).toContainText(`${SVC} already uses ${OFFER}`, { timeout: 30_000 });
    // its settings are on the right, the form checked as it is typed
    await expect(view(page).locator('.cb-side'), 'the one it has is shown').toContainText(OFFER, { timeout: 10_000 });
    await expect(view(page).locator('[data-cb-bar]'), 'never added a second time').toHaveAttribute('data-cb-bar', '0');
    // the optional settings fold under More settings (cold test 5 M15)
    const more = view(page).locator('.cb-side [data-sf-more]:not([open]) > summary');
    // one click per fold, each waited open: a second click on a fold still opening closes it again
    for (let c = await more.count(); c > 0; c--) { await more.first().click(); await expect(more).toHaveCount(c - 1); }
    // judged once the builder has read who may change what: a field this reader may not change is never typed into
    await expect(view(page).locator('.cb-app[aria-busy="true"]')).toHaveCount(0, { timeout: 30_000 });
    const n = view(page).locator('.cb-side fieldset.ci-envv input[type=number]:not([disabled]):not([readonly])').filter({ visible: true }).first();
    if (await n.count()) {
      await n.fill('999999'); await n.blur();
      await expect(view(page).locator('.cb-side fieldset.ci-envv').first(), 'the out-of-range value is refused at the field').toContainText(/ParameterOutOfRange|out of range|between|at most|from \d+ to/i);
    }
    await open(page, `#/offerings/no-such-offering-e2e/request?for=${NO_PG}`);
    await expect(view(page).locator('[data-cb-msg]')).toContainText('no-such-offering-e2e is not in the catalog you can add from', { timeout: 30_000 });
  });
  test('[UC-OFFER-REQUEST] edge: every Request opens the builder with no refusal, and no YAML shows outside its fold', async ({ page }) => {
    await open(page, `#/offerings?tab=add&for=${NO_PG}`);
    const hrefs = await view(page).locator('[data-request]').evaluateAll((as) => as.map((a) => a.getAttribute('href') ?? ''));
    expect(hrefs.length, 'Add to a service shows the offerings you can request').toBeGreaterThan(0);
    for (const h of hrefs) expect(h, 'each Request opens the service\'s builder with it added').toMatch(new RegExp(`^#/services/${NO_PG}\\?edit=1&add=`));
    for (const h of hrefs.slice(0, 3)) {
      await open(page, h);
      await expect(view(page).locator('.cb-root'), `${h} opens the builder`).toBeVisible({ timeout: 30_000 });
      await expect(view(page).locator('[data-cb-pverr]'), `${h} is refused nowhere`).toHaveCount(0);
      await expect(view(page).locator('pre.code').filter({ visible: true }), `${h} shows no YAML outside its fold`).toHaveCount(0);
    }
  });
});

test.describe('UC-OFFER-ACCEPT', () => {
  test('[UC-OFFER-ACCEPT] happy: review an inferred offering and see the plan before signing', async ({ page }) => {
    await open(page, `#/build/offer/${INFERRED}?accept=1`, { as: 'pat' }); // team platform offers it (flow audit C1)
    await expect(title(page)).toContainText(INFERRED);
    // the one Declare dialog opens with the proposed fields; Plan it shows the server's plan before anything signs
    const d = page.getByRole('dialog');
    await expect(d).toContainText(`Declare ${INFERRED}`);
    await d.locator('[data-declare-plan]').click();
    await expect(d.getByRole('button', { name: /Declare and sign|Save draft/ }).or(d.locator('[role=alert]')).first()).toBeVisible({ timeout: 8000 });
    await expect(d, 'the plan says what publishing writes').toContainText(/What will happen|[A-Z][a-z]+[A-Z]/);
  });
  test('[UC-OFFER-ACCEPT] edge: accepting an unknown service or executing without the planned intent is refused with a code', async ({ page }) => {
    await open(page, '#/offerings');
    refusedWithReason(await api(page, 'POST', '/api/fleet/accept', { serviceKey: 'service:no-such-e2e' }));
    refusedWithReason(await api(page, 'POST', '/api/fleet/accept/execute', { serviceKey: 'service:no-such-e2e', intentDigest: 'sha256:00', mode: 'sign' }));
  });
});

test.describe('UC-OFFER-AUTHOR', () => {
  // the three doors (maintainer, 2026-12-17): Offer to teams > Your own > No, build it here lists what the clusters can
  // create, never a dead end; an old Offer something address keeps its import and lands on The catalog
  test('[UC-OFFER-AUTHOR] edge: No, build it here lists what your clusters can create, and an old Offer something import lands on The catalog with its dialog open', async ({ page }) => {
    await open(page, '#/build/new?goal=offer&step=1');
    await expect(view(page).locator('.crumb')).toContainText('The catalog');
    await view(page).locator('[data-cftab="own"]').click();
    await view(page).locator('[data-cfownmode="build"]').click();
    await expect(view(page).locator('[data-cfbuild] [data-cfpick]').first(), 'a kind the demo clusters can create').toBeVisible({ timeout: 10_000 });
    await open(page, '#/build/offer?import=interface');
    await expect(page).toHaveURL(/#\/build\/catalog\?import=interface/);
    await expect(page.getByRole('dialog')).toContainText('Import an interface', { timeout: 8000 });
  });
  test('[UC-OFFER-AUTHOR] happy: start a new offering from Build > The catalog and reach its choices', async ({ page }) => {
    await open(page, '#/build');
    await view(page).locator('[data-bk-door="catalog"]').click();
    await expect(page).toHaveURL(/#\/build\/catalog$/);
    await expect(view(page).locator('[data-bk-level="2"]'), 'the catalog names its level').toContainText('Level 2: offering');
    await ctl(page, 'Offer to teams').click();
    await expect(page).toHaveURL(/#\/build\/new/);
    await open(page, '#/build/new?goal=offer&step=2');
    await expect(view(page)).toContainText('What do you want to offer?');
    await expect(ctl(page, /^Continue/)).toBeVisible();
  });
  test('[UC-OFFER-AUTHOR] edge: retiring or deleting an offering shows who it affects first, and its history pages', async ({ page }) => {
    await open(page, `#/build/offer/${OFFER}`, { as: 'pat' });
    await act(page, 'Delete offering');
    const d = page.locator('[role=dialog]:visible, dialog[open], .dlg:visible').last();
    await expect(d, 'Delete offering opens a confirm').toBeVisible({ timeout: 3000 });
    await expect(d, 'the confirm names its impact').toContainText(/consumer|uses|affect|impact|cannot|refus/i, { timeout: 3000 });
    await open(page, `#/build/offer/${OFFER}`, { as: 'pat' });
    await act(page, 'Retire offering');
    await expect(d, 'Retire offering opens a confirm').toBeVisible({ timeout: 3000 });
  });
});

test.describe('UC-GP-CREATE', () => {
  // D2 (path-coverage baseline): Start from it opens the one place a service starts, Build a service with the golden path
  // picked, so creating one is that builder's Review and publish (five clicks: the review is one of them)
  test('[UC-GP-CREATE] happy: start a new service from the HTTP template in 5 clicks or fewer, through Build a service, landing on the new service', async ({ page }) => {
    const name = `e2e-gp-${Date.now().toString(36)}`;
    await open(page, '#/');
    let n = 0; const click = async (l: Locator) => { n++; await l.click(); };
    await click(page.locator('.side a[href="#/offerings"]').first());
    await click(view(page).locator('.tabs a', { hasText: 'Start a new service' }));
    await click(view(page).locator(`[data-gp-start="${GP}"]`));
    await expect(page).toHaveURL(new RegExp(`#/build/service\\?gp=${GP}`));
    const side = view(page).locator('.cb-side');
    await expect(side.locator('[name="svc.name"]')).toBeVisible({ timeout: 30_000 });
    await side.locator('[name="svc.name"]').fill(name); await side.locator('[name="svc.name"]').press('Tab');
    const owner = side.locator('[name="svc.owner"]');
    if (await owner.count() && !(await owner.inputValue())) { await owner.fill('payments'); await owner.press('Tab'); }
    await click(view(page).locator('[data-cf-review]'));
    const d = page.locator('[data-cf-drawer]');
    await expect(d.locator('[data-cf-verdict="ok"], [data-cf-verdict="warn"]')).toBeVisible({ timeout: 20_000 });
    n++; await publishes(page, d.locator('[data-cf-publish]'));
    await expect(view(page).locator('[data-cf-result="Published"]')).toBeVisible({ timeout: 30_000 });
    await view(page).locator('[data-cf-home]').click();
    await expect(page, 'the new service resolves at once').toHaveURL(new RegExp(`#/services/${name}$`), { timeout: 15_000 });
    await expect(view(page).locator('h1')).toHaveText(name);
    expect(n, 'in 5 clicks or fewer').toBeLessThanOrEqual(5);
  });
  test('[UC-GP-CREATE] edge: the form reads in plain words, marks what is required and shows what the service comes with (cold test 2, C11)', async ({ page }) => {
    await open(page, `#/golden-paths/${GP}/create`);
    await expect(view(page).locator('h1')).toHaveText(`Start from ${GP}`);
    for (const w of ['signature Unknown', 'ladder ', 'rules on the platform map', 'right to create']) await expect(view(page).locator('.card').first(), w).not.toContainText(w);
    await expect(view(page).getByLabel('Name (required)')).toBeVisible();
    await expect(view(page).getByLabel('Repository (optional)')).toHaveAttribute('placeholder', /registry\.example\.com\//);
    await expect(view(page).locator('[data-gp-comes]')).toBeVisible();
  });
  test('[UC-GP-CREATE] edge: M24 the golden paths heading sits on its sentence, the name starts empty with an example, the repository example fits and the environments note is no fourth column', async ({ page }) => {
    await open(page, '#/offerings?tab=start');
    const gap = await view(page).locator('.gp-h').evaluate((h) => h.querySelector('p')!.getBoundingClientRect().top - h.querySelector('h2')!.getBoundingClientRect().bottom);
    expect(gap, 'no large gap under the heading').toBeLessThan(12);
    await open(page, `#/golden-paths/${GP}/create`);
    const nm = view(page).getByLabel('Name (required)');
    await expect(nm).toHaveValue('');
    await expect(nm).toHaveAttribute('placeholder', 'e.g. orders-api');
    const repo = view(page).getByLabel('Repository (optional)');
    const fits = await repo.evaluate((i: HTMLInputElement) => { const c = document.createElement('canvas').getContext('2d')!; const st = getComputedStyle(i); c.font = `${st.fontSize} ${st.fontFamily}`; return c.measureText(i.placeholder).width <= i.clientWidth - parseFloat(st.paddingLeft) - parseFloat(st.paddingRight); });
    expect(fits, 'the repository example is shown whole').toBe(true);
    const note = view(page).locator('.gp-ladder');
    await expect(note).toBeVisible();
    const [nb, fb] = await Promise.all([note.boundingBox(), view(page).locator('.card .form').first().boundingBox()]);
    expect(nb!.y, 'the environments note sits under the fields').toBeGreaterThanOrEqual(fb!.y + fb!.height - 1);
  });
  test('[UC-GP-CREATE] happy: the golden path\'s database is an option, turned off before creating (cold test 2, C11)', async ({ page }) => {
    await open(page, `#/golden-paths/${GP}/create`);
    const keep = view(page).locator('[data-gp-comes] input[data-gp-keep="postgresql"]');
    await expect(keep, 'on by default').toBeChecked();
    await keep.uncheck();
    await view(page).getByLabel(/^Name/).first().fill('e2e-no-db');
    const owner = view(page).getByLabel(/^Owner/).first();
    if (await owner.count()) await owner.fill('payments');
    await view(page).locator('[data-gpub]').click();
    await expect(page.locator('#pacto-signin'), 'planned with no refusal, ready to sign').toBeVisible({ timeout: 10_000 });
    await expect(view(page).locator('[role=alert]')).toHaveCount(0);
    const off = await api(page, 'POST', '/api/fleet/services', { path: GP, name: 'e2e-no-db', namespace: 'e2e-no-db', owner: 'payments', without: ['postgresql'] });
    const on = await api(page, 'POST', '/api/fleet/services', { path: GP, name: 'e2e-no-db', namespace: 'e2e-no-db', owner: 'payments' });
    expect(on.body?.plan?.contract?.text, 'it comes with the database').toContain('database');
    expect(off.body?.plan?.contract?.text, 'turned off, the plan creates no database').not.toContain('database');
    expect(off.body?.plan?.initCli, 'and pacto init says so').toContain('--without postgresql');
    const bad = await api(page, 'POST', '/api/fleet/services', { path: GP, name: 'e2e-no-db', namespace: 'e2e-no-db', owner: 'payments', without: ['redis'] });
    expect(codeOf(bad.body?.refusals?.[0]), 'leaving out what it does not request is refused').toBe('ArgumentInvalid');
  });
  test('[UC-GP-CREATE] edge: a taken or malformed name is refused with its code and next command', async ({ page }) => {
    await open(page, `#/golden-paths/${GP}`);
    const taken = await api(page, 'POST', '/api/fleet/services', { path: GP, name: 'payments-service', namespace: 'payments' });
    const bad = await api(page, 'POST', '/api/fleet/services', { path: GP, name: 'Bad Name!', namespace: 'payments' });
    refusedWithReason(bad);
    expect(taken.body?.plan, `a taken name is never planned: ${JSON.stringify(taken.body).slice(0, 160)}`).toBeFalsy();
    expect(codeOf(taken.body?.refusal), 'a taken name is refused with ServiceExists').toBe('ServiceExists');
  });
});

test.describe('UC-GP-ACCEPT', () => {
  test('[UC-GP-ACCEPT] edge: Your own says what a template is, with a portal and the docs as ways on', async ({ page }) => {
    await open(page, '#/build/new?goal=golden-path&step=1');
    await view(page).locator('[data-cftab="own"]').click();
    await expect(view(page).locator('[data-cfgpown]')).toContainText('a template: a starter repository');
    await expect(view(page).locator('[data-cfgpgo="portal"]')).toHaveAttribute('href', '#/sources/connect?step=1');
    // a golden path's planner takes no starter catalog start (round 9 B4): no Starters tab and no link to one
    await expect(view(page).locator('[data-cftab="starter"], [data-cfgpgo="starter"]')).toHaveCount(0);
  });
  test('[UC-GP-ACCEPT] happy: Build > The catalog lists golden paths, saves a new one and the ones found in a catalog; the old Golden paths address lands there', async ({ page }) => {
    await open(page, '#/build/golden-paths');
    await expect(page).toHaveURL(/#\/build\/catalog\?open=golden/);
    await expect(ctl(page, 'Save as a golden path')).toBeVisible();
    await expect(view(page).locator('[data-bk-gp-found] a.btn').first(), 'a golden path found in a catalog is offered from Build').toBeVisible();
  });
  test('[UC-GP-ACCEPT] happy: offering a found template asks for a fresh sign-in before it signs, then ends signed (frontend-08)', async ({ page }) => {
    await open(page, '#/build/catalog');
    await view(page).locator('[data-bk-gp-found] a.btn').first().click();
    // the link opens the picker on the template's card (path coverage G1, G6: every way into what Pacto found lands on the
    // same draft); its card opens the Declare dialog
    const card = view(page).locator('[data-cfpick^="found|"]:focus');
    await expect(card, 'the picker opens on the found template').toBeVisible({ timeout: 8000 });
    await card.click();
    const d = page.getByRole('dialog');
    // a golden path has nothing to fill in, so the dialog plans as it opens
    await d.getByRole('button', { name: /Declare and sign/ }).click({ timeout: 8000 });
    const s = page.locator('#pacto-signin');
    await expect(s, 'the person signs in again before Pacto signs as them').toBeVisible({ timeout: 5000 });
    await s.getByRole('button', { name: /^Sign in again/ }).click();
    await expect(page).toHaveURL(/[?&]declared=/);
    await expect(page.getByRole('dialog').locator('[role=status]'), 'the declaration is signed after the sign-in').toContainText(/signed by you/, { timeout: 8000 });
  });
  test('[UC-GP-ACCEPT] edge: an unknown golden path gives an honest answer', async ({ page }) => {
    await unknownEntity(page, '#/golden-paths/no-such-path-e2e');
  });
});

// Build builds, Offerings consumes (#600 M16 phase 13b-2): every Offerings route of the route inventory only reads, and
// whoever may change an offering or golden path finds it on Build through one Edit in Build link.
test.describe('UC-OFFER-AUTHOR: Build builds, Offerings consumes', () => {
  const EDITOR = '[data-owedit], [data-del], [data-bind-edit], [data-canon], [data-declare], [data-avail-on], .pend-drafts, [data-cat-import], [data-gpb-add], [data-gpb-rm]';
  // Offer something builds an offering from an interface and an adapter per environment (#600 M16 phase 13b-2)
  test('[UC-OFFER-AUTHOR] happy: Offer something starts an offering from an interface', async ({ page }) => {
    await open(page, '#/build/new?goal=offer', { as: 'pat' });
    await view(page).locator('[data-cftab="iface"]').click();
    await expect(view(page).locator('[data-cfpick^="iface|"]').first(), 'an offering starts from an interface').toBeVisible();
  });
  test('[UC-OFFER-AUTHOR] edge: no editor on any #/offerings or #/golden-paths route, as the platform team', async ({ page }) => {
    test.setTimeout(300_000);
    const found: string[] = [];
    for (const r of ROUTES.filter((x) => /^#\/(offerings|golden-paths)\b/.test(x.dashboard) && !/\/(request|create)\b|[?&]accept=/.test(x.dashboard))) {
      await open(page, r.dashboard, { as: 'pat' });
      if (!/^#\/(offerings|golden-paths)\b/.test(new URL(page.url()).hash)) continue; // an old address that lands on Build
      found.push(...(await view(page).locator(EDITOR).evaluateAll((es) => es.map((e) => e.outerHTML.slice(0, 80)))).map((h) => `${r.id}: ${h}`));
    }
    expect(found).toEqual([]);
  });
  test('[UC-OFFER-AUTHOR] happy: Edit in Build opens the same offering on Build, and See it as teams see it comes back', async ({ page }) => {
    await open(page, `#/offerings/${OFFER}`, { as: 'pat' });
    await view(page).locator(`[data-edit-build="${OFFER}"]`).click();
    await expect(page).toHaveURL(new RegExp(`#/build/offer/${OFFER}$`));
    await expect(view(page).locator('.crumb')).toContainText('The catalog');
    await expect(view(page).locator('[data-bk-level="2"]'), 'an offering is level 2').toBeVisible();
    await view(page).locator(`[data-see-teams="${OFFER}"]`).click();
    await expect(page).toHaveURL(new RegExp(`#/offerings/${OFFER}$`));
    await open(page, `#/golden-paths/${GP}`, { as: 'pat' });
    await view(page).locator(`[data-edit-build="${GP}"]`).click();
    await expect(page).toHaveURL(new RegExp(`#/build/golden-paths/${GP}$`));
    await expect(view(page).locator('h2', { hasText: 'Bundled offerings' })).toBeVisible();
  });
});

// Combining blocks into one offering is found without help (composable blocks Phase 11, cold test B3): Build's home and the
// palette land on one flow, Offer to teams at From blocks you combined.
test.describe('UC-OFFER-AUTHOR: combine blocks', () => {
  const COMBINED = '#/build/new?goal=offer&step=1&tab=combined';
  const at = (page: import('@playwright/test').Page) => expect(page).toHaveURL(new RegExp(COMBINED.replace(/[?&]/g, '\\$&') + '$'));
  test('[UC-OFFER-AUTHOR] happy: Build home shows Combine blocks into one offering and it opens the combined flow', async ({ page }) => {
    await open(page, '#/build', { as: 'pat' });
    const q = view(page).locator('[data-bk-qs="catalog"] li').filter({ hasText: 'Combine blocks into one offering' });
    await expect(q.locator('[data-bk-qs-ex]')).toHaveText('a monitoring stack: database, bucket, routes and login in one');
    await q.getByRole('link', { name: 'Combine blocks into one offering' }).click();
    await at(page);
  });
  test('[UC-OFFER-AUTHOR] edge: the palette search bundle lands on the combined flow', async ({ page }) => {
    await open(page, '#/', { as: 'pat' });
    await page.keyboard.press('Control+k');
    const box = page.locator('[role=dialog] input, .pal input, #pal input').first();
    await box.pressSequentially('bundle', { delay: 30 });
    await expect(page.locator('#sres [role=option]').first()).toHaveAttribute('data-h', COMBINED);
    await page.keyboard.press('Enter');
    await at(page);
  });
});

// What a block needs and serves reads from block get on its page (composable blocks Phase 11, spec 7.1)
test.describe('UC-OFFER-REQUEST: needs and serves', () => {
  test('[UC-OFFER-REQUEST] edge: an offering page shows the Needs and Serves rows its block declares', async ({ page }) => {
    const name = 'lgtm'; // the starter offering made of other offerings (examples/demo/starter/offerings)
    await open(page, `#/offerings/${name}`);
    const rows = view(page).locator('[data-block-row]');
    await expect(rows.filter({ hasText: /^Needs: / })).toHaveCount(1);
    await expect(rows.filter({ hasText: /^Serves: / })).toHaveCount(1);
  });
});
