// The unfinished paths (#600 M12b, 2026-12-02): every control and behaviour a route that is a stub or only partly built
// still owes. Each missing control or behaviour is its
// own known('<DEFECTS.md id>', ...) check, so a fix turns exactly one check green, and everything that already works
// on the same route is asserted outside known(), so a regression there fails at once.
// Use cases: UC-DAY2-OP, UC-BREAK-GLASS, UC-DECLARE, UC-SERVICE-LIFECYCLE, UC-ASK-OWNER, UC-VERSION-HISTORY,
// UC-EXPLAIN-CAUSE, UC-SEARCH-SUGGEST, UC-SETTINGS, UC-REPO-BADGE, UC-SECURITY-LENS, UC-BUILD-WRITE, UC-ENVIRONMENTS,
// UC-SHARE-CATALOG, UC-WELCOME.
import fs from 'fs';
import path from 'path';
import { fileURLToPath } from 'url';
import * as yaml from 'js-yaml';
import { type Page, type Locator } from '@playwright/test';
import { test, expect, open, view, title, known, draws, unknownEntity, ctl, act, suggest, api, publishes } from './lib';

// every check here may wait for a control that is not there yet: give the specs room for all of their known() checks
test.beforeEach(() => test.setTimeout(240_000));

const SVC = 'payments-service'; // declared, with a postgresql claim and consumers
const INF = 'legacy-billing'; // inferred, with saved drafts
const STAGED = 'payments-reconciler'; // the Showcase: a Stage in production, whose namespace quota the dialogs read
const dlg = (page: Page) => page.locator('[role=dialog]:visible, dialog[open], .dlg:visible').last();
const btn = (scope: Locator, name: string | RegExp) => scope.getByRole('button', { name }).or(scope.getByRole('link', { name })).first();
const changes = async (page: Page, l: Locator, fn: () => Promise<unknown>) => { const b = await l.innerText(); await fn(); await expect.poll(() => l.innerText(), { timeout: 3000 }).not.toBe(b); };
const navigates = async (page: Page, fn: () => Promise<unknown>) => { const h = await page.evaluate(() => location.hash); await fn(); await expect.poll(() => page.evaluate(() => location.hash), { timeout: 3000 }).not.toBe(h); };
// a field of a dialog or form, by its visible label: the control a person uses (a themed select hides its native one)
const fld = (scope: Locator, label: string | RegExp) => scope.getByLabel(label).filter({ visible: true }).first();
const selects = async (s: Locator) => { await expect(s).toBeEnabled({ timeout: 3000 }); const tag = await s.evaluate((x) => x.tagName); if (tag === 'SELECT') { const o = await s.evaluate((x: HTMLSelectElement) => [...x.options].filter((p) => !p.disabled && p.value !== x.value).map((p) => p.value)); expect(o.length, 'the select offers another choice').toBeGreaterThan(0); await s.selectOption(o[0]); await expect(s).toHaveValue(o[0]); } else { const b = await s.innerText(); await s.click(); const lb = await s.getAttribute('aria-controls'); await s.page().locator(lb ? `[id="${lb}"]:visible [role=option]:not([aria-selected=true]):not([aria-disabled=true])` : '[role=option]:visible:not([aria-selected=true]):not([aria-disabled=true])').first().click(); await expect.poll(() => s.innerText()).not.toBe(b); } };
const edits = async (f: Locator, v: string) => { await expect(f).toBeEditable({ timeout: 3000 }); await f.fill(v); await expect(f).toHaveValue(v); };
// an agent identity is a chip: typed by name, Enter adds it (CfOther's Agent identities)
const addId = async (page: Page) => { const f = view(page).getByRole('textbox', { name: /^Agent identities: add one by name/ }); await f.fill('system:serviceaccount:agents:e2e'); await f.press('Enter'); await expect(view(page).getByRole('list', { name: 'Agent identities' }), 'the chip names the agent').toContainText('e2e (agent)'); };
const toggles = async (t: Locator) => { await expect(t).toBeEnabled({ timeout: 3000 }); const b = await t.isChecked(); await t.click(); await expect(t).toBeChecked({ checked: !b }); };

// ---- day-2 operations: the dialogs, field by field, on the Stage page (their only home since #600 M16 phase 7) ----
// Restore acts on one data box, so it opens from that box's page (Restore…), never from a Stage (#452 Lane M item 9)
const BOXED = 'subscriptions'; // its database has a backup policy and a PostgreSQL that restores snapshots and points in time
async function day2(page: Page, op: string, svc = SVC) {
  if (op === 'Restore') {
    await open(page, `#/services/${BOXED}/data/database`);
    await view(page).locator('[data-db-restore]').click();
  } else {
    await open(page, `#/stages/${svc}/prod`);
    await act(page, new RegExp(`^${op}$`));
  }
  const d = dlg(page);
  await expect(d, `${op} opens its dialog`).toBeVisible();
  await expect(d).toContainText(op);
  return d;
}
test.describe('UC-DAY2-OP', () => {
  for (const op of ['Restart', 'Scale', 'Rotate secret', 'Restore', 'Emergency access']) {
    test(`[UC-DAY2-OP] happy: ${op} names the service and environment, its impact, who may run it and the level, then plans`, async ({ page }) => {
      const d = await day2(page, op);
      const svc = op === 'Restore' ? BOXED : SVC;
      await expect(d, `${op}: the dialog title names the service and its environment`).toContainText(new RegExp(op === 'Restore' ? `Restore database \\(${svc}, \\w+\\)` : `${op} ${svc} in \\w+`), { timeout: 3000 });
      await expect(d, `${op}: an impact line names what happens to the consumers`).toContainText(/impact[\s\S]*\b(callers?|consumers?)\b/i, { timeout: 3000 });
      await expect(d, `${op}: who approves and how it runs`).toContainText(/who approves[\s\S]*how it runs/i, { timeout: 3000 });
      // the button says what happens: the operation itself, or Send for approval where a person always approves (cold test 3, C6)
      { await expect(d).not.toContainText('does not run this operation yet', { timeout: 3000 }); const go = btn(d, op === 'Emergency access' ? 'Send for approval' : new RegExp(`^(${op}|Send for approval|Ask for restore)$`)); await expect(go).toBeVisible({ timeout: 3000 });
        // a field the operation needs (a reason, a replica count) holds the button with its reason beside it (prevent, never report)
        if (await go.isDisabled()) await expect(d.locator(`#${await go.getAttribute('aria-describedby')}`), `${op}: a held button says why`).toHaveText(/\S{3}/, { timeout: 3000 }); }
      await expect(d.getByRole('button', { name: 'Ask an agent', exact: true }).and(d.locator(`[title^="A prompt for your coding agent: ${op} ${svc} in "]`)), `${op}: the dialog offers its agent prompt`).toBeVisible({ timeout: 3000 });
      await expect(btn(d, 'Cancel'), `${op}: the dialog can be cancelled`).toBeVisible();
      await btn(d, 'Cancel').click();
      await expect(dlg(page)).toHaveCount(0);
    });
  }
  test('[UC-DAY2-OP] edge: Scale asks for replicas within the contract and the namespace quota, a revert time and a reason', async ({ page }) => {
    const d = await day2(page, 'Scale', STAGED);
    const r = fld(d, /^Replicas/);
    await edits(r, '4');
    await selects(fld(d, /Reverts after/));
    await edits(fld(d, /^Reason/), 'load test e2e');
    // the field names the bound the namespace ResourceQuota leaves (delivery.NamespaceQuota) inside the promoter's
    await expect(d, 'replicas are bounded').toContainText(/Replicas\s*From \d+ to \d+: ResourceQuota \S+ leaves room for \d+ more pods? \(\d+ run now\)/, { timeout: 5000 });
  });
  test('[UC-DAY2-OP] edge: Rotate secret offers to restart the consumers that read it', async ({ page }) => {
    const d = await day2(page, 'Rotate secret');
    await toggles(fld(d, /Restart the .*(callers|consumers)/)); // the count says the fact's own noun (service.callers)
  });
  test('[UC-DAY2-OP] edge: Restore picks one of the box\'s backups or a point in time inside the claim retention', async ({ page }) => {
    const d = await day2(page, 'Restore');
    // the backups to pick from are the box's own runs (cold test 2, B4); the list hides once a point in time is picked (r5 M5)
    await selects(fld(d, /^Backup/));
    { const pit = d.getByRole('radio', { name: /point in time/i }); await toggles(pit); }
    await expect(d.getByLabel(/^Backup/).visible(), 'r5 M5: a point in time hides the Backup list').toHaveCount(0);
    { const t = d.locator('input[type=datetime-local]').first(); await expect(t, 'the point in time is a date-time inside the retention').toBeVisible({ timeout: 3000 }); await expect(d, 'cold test 11 B3: the recovery record in words').toContainText(/You can return to any moment from .+ to now/); }
    await expect(d, 'the current data is snapshotted first').toContainText(/snapshotted before anything changes/i, { timeout: 3000 });
  });
});
test.describe('UC-BREAK-GLASS', () => {
  test('[UC-BREAK-GLASS] edge: break-glass asks for a duration and a reason and points at the setting that enables it', async ({ page }) => {
    const d = await day2(page, 'Emergency access');
    await selects(fld(d, /^For/));
    await edits(fld(d, /^Reason/), 'incident e2e');
    { await expect(d).toContainText('Needs Emergency access turned on in Settings', { timeout: 3000 }); await expect(d.getByRole('link', { name: 'Settings' })).toHaveAttribute('href', /#\/settings/); }
  });
});

// ---- declare drafts (#/services/<inferred>?drafts=1) ----
test.describe('UC-DECLARE', () => {
  test('[UC-DECLARE] happy: the declare panel lists saved drafts that can be withdrawn or accepted, field by field', async ({ page }) => {
    await open(page, `#/services/${INF}`);
    // Describe it in a contract adopts the running workload in Build a service (D3)
    { const d = ctl(page, /^Describe it in a contract$/); await expect(d, 'an inferred service offers Describe it in a contract').toBeVisible({ timeout: 3000 }); await d.click(); await expect(page).toHaveURL(/#\/build\/service/); }
    await open(page, `#/services/${INF}?drafts=1`);
    await expect(view(page).locator('[data-declare-fold]'), 'Declare this service opens only from a draft').toHaveCount(0);
    await expect(view(page), 'the Drafts fold says how many wait and from whom').toContainText(/Drafts\s*waiting/, { timeout: 3000 }); // one figure, one place: the fold counts nothing
    { await act(page, 'Withdraw draft'); await expect(dlg(page)).toContainText(/the draft closes; the running workload stays inferred/); }
    await open(page, `#/services/${INF}?drafts=1`);
    { const a = view(page).getByRole('button', { name: 'Accept', exact: true }).first(); await expect(a, 'a draft can be accepted whole').toBeEnabled({ timeout: 3000 }); }
    // Edit on a draft opens the one Declare dialog (M15l services P3) beside the field picks
    await view(page).locator('[data-draftedit]').first().click();
    await expect(view(page).locator('[data-declare-fold] [data-declare]'), 'Declare opens the one dialog').toBeVisible();
    { const t = view(page).getByRole('checkbox', { name: /^Accept service\./ }).first(); await toggles(t); }
    { const t = view(page).getByRole('checkbox', { name: /^Accept [a-z]+\.[a-z]/ }).nth(1); await toggles(t); }
  });
});

// ---- Delete claim, Message owner ----
test.describe('UC-SERVICE-LIFECYCLE', () => {
  test('[UC-SERVICE-LIFECYCLE] edge: Delete claim shows the deletion policy of a stateful claim and can be cancelled', async ({ page }) => {
    await open(page, `#/services/${SVC}`);
    // its postgresql claim names no configuration in the current revision, so Data lists it, not Uses (U08)
    await expect(view(page).locator('#svc-infra [data-claim], [data-svc-claimed]').first(), 'Uses or Data lists its claims').toBeVisible();
    { await act(page, /^Remove request/); await expect(dlg(page)).toBeVisible({ timeout: 3000 }); }
    await expect(dlg(page), 'a stateful claim says its data stays (deletionPolicy: Orphan)').toContainText(/deletion policy: Orphan/, { timeout: 3000 });
    // delDialog dismisses with Close
    { await btn(dlg(page), /^(Cancel|Close)$/).click({ timeout: 3000 }); await expect(dlg(page)).toHaveCount(0); }
  });
});
test.describe('UC-ASK-OWNER', () => {
  test('[UC-ASK-OWNER] edge: a runtime problem offers Message owner, which opens the owning team', async ({ page }) => {
    // a team page lists only the problems its to do rail does not (#600 M16 phase 13d), and the rail's card has Why? and
    // Fix; Home's Problems fold keeps every problem row, each runtime one with Message owner
    await open(page, '#/');
    await view(page).locator('#ov-needs > summary').click({ timeout: 3000 });
    // an owned service's row opens its team (an unowned one's opens the services that declare no owner)
    const m = view(page).locator('#ov-needs a[href^="#/teams/"]', { hasText: 'Message owner' }).first();
    await expect(m, 'a runtime problem line offers Message owner').toBeVisible({ timeout: 3000 });
  });
});

// ---- version history filters, section pagers, ?compare= (contract, revision, compare) ----
const HIST: [string, string][] = [['contract', `#/services/${SVC}/contract`], ['revision', '#/services/shipping-rates/v/2.0.0']];
test.describe('UC-VERSION-HISTORY', () => {
  for (const [id, hash] of HIST) {
    test(`[UC-VERSION-HISTORY] happy: ${id} filters its version history by signer, range, jump and breaking`, async ({ page }) => {
      await open(page, hash);
      await expect(view(page)).toContainText('How has this contract changed over time?');
      const sec = view(page).locator('figure').filter({ hasText: 'How has this contract changed over time?' }).first();
      // the signer is a machine string: it copies whole from the Details fold under the header
      await view(page).locator('details.fold > summary', { hasText: /^Details/ }).first().click();
      await expect(view(page).getByRole('button', { name: /^Copy https:\/\/github\.com\// }).first(), 'the Details fold names the signer, copyable').toBeVisible();
      await selects(view(page).getByRole('combobox', { name: 'Signed by' }));
      const s = view(page).getByRole('slider', { name: 'Start of the range' }); await expect(s).toBeVisible({ timeout: 3000 }); const v = await s.getAttribute('aria-valuenow'); await s.focus(); await page.keyboard.press('ArrowRight'); await expect(s).not.toHaveAttribute('aria-valuenow', v ?? ''); await expect.poll(() => page.evaluate(() => location.hash)).toContain('hw=');
      await expect(view(page).getByRole('slider', { name: 'End of the range' }), 'the window has an end grip').toBeVisible();
      await edits(view(page).locator('input[name=j]'), '1.');
      await page.keyboard.press('Escape'); // the jump's suggestions close, as a person closes them before the next control
      await changes(page, sec, () => toggles(view(page).getByRole('checkbox', { name: /^Only breaking and/ })));
      for (const l of ['from', 'to']) await expect(view(page).locator(`input[data-hd=${l}]`), `the window has a ${l} date`).toBeEditable();
    });
  }
  test('[UC-VERSION-HISTORY] edge: "Since my last visit" jumps to the first revision read after this browser last looked, and a first visit draws none', async ({ page }) => {
    await open(page, `#/services/${SVC}/contract`);
    await expect(view(page)).toContainText('How has this contract changed over time?');
    // the demo's reader always last looked ten days ago (boot.js), so a first visit is the history read with no last visit
    const first = await api(page, 'GET', `/api/fleet/history?service=${SVC}`);
    expect(first.status).toBe(200);
    expect(first.body.anchors?.sinceVisit, 'a first visit has no last visit').toBeUndefined();
    await page.evaluate(() => localStorage.setItem('pacto.lastVisit', new Date(Date.now() - 60 * 864e5).toISOString()));
    await open(page, `#/services/${SVC}/contract`);
    const chip = view(page).getByRole('link', { name: 'Since my last visit', exact: true });
    await expect(chip, 'a returning reader gets the chip').toBeVisible({ timeout: 3000 });
    await expect(chip).toHaveAttribute('href', /[?&]j=\d/);
  });
  test('[UC-VERSION-HISTORY] edge: the contract pages its keys and its environments', async ({ page }) => {
    await open(page, `#/services/${SVC}/contract`);
    // the pagers sit in a fold; a contract whose keys fit one page links each pager to page 1
    // a closed fold hides its content from the accessibility tree, so the pager is found hidden, then its fold opened
    const pager = (name: string) => view(page).getByRole('link', { name, exact: true, includeHidden: true }).first();
    const shown = async (name: string, q: RegExp) => { const l = pager(name); if (!(await l.isVisible())) await l.locator('xpath=ancestor::details[1]/summary').click(); await expect(l, `${name} is shown`).toBeVisible({ timeout: 3000 }); await expect(l).toHaveAttribute('href', q); };
    await shown('keys ›', /mkp=\d+/);
    await shown('‹ keys', /mkp=\d+/);
    await shown('environments ›', /mep=\d+/);
    await shown('‹ environments', /mep=\d+/);
  });
  test('[UC-VERSION-HISTORY] edge: ?compare=a..b opens the one version-diff view, and the revision pickers suggest versions', async ({ page }) => {
    await open(page, `#/services/shipping-rates/contract`);
    for (const n of ['a', 'b']) { const s = await suggest(page, view(page).locator(`input[name=${n}]`).first(), '1.'); expect(s.length, `the ${n} picker suggests versions for a version prefix`).toBeGreaterThan(0); }
    // A defaults to the first version when nothing runs, and the list offers it under a word prefix too
    expect(await suggest(page, view(page).locator('input[name=a]').first(), 'fi')).toContain('first version');
    // a version's A/B button picks A, then B opens the compare of the two on the service's Changes tab (R13-28, RC94)
    // the current contract opens no version group (more than two): a group's header expands it, its steps and A/B buttons
    const group = async (g: string) => { const h = view(page).locator('a.vgh', { hasText: `${g.split('.')[0]}.x › ${g}` }); if ((await h.getAttribute('aria-expanded')) !== 'true') await h.click(); };
    await group('1.1');
    await view(page).getByRole('button', { name: 'A/B: pick 1.1.0 for compare' }).click();
    await expect.poll(() => page.evaluate(() => location.hash)).toContain('ca=1.1.0');
    await group('2.0');
    await view(page).getByRole('button', { name: 'A/B: pick 2.0.1 for compare' }).click();
    await expect.poll(() => page.evaluate(() => decodeURIComponent(location.hash))).toBe('#/services/shipping-rates/changes?compare=1.1.0..2.0.1');
    await expect(view(page).locator('h2').filter({ hasText: 'What changed from 1.1.0 to 2.0.1' })).toBeVisible({ timeout: 5000 });
  });
  test('[UC-VERSION-HISTORY] happy: the history jumps to what runs, the last breaking and the first version, and compares what runs with the latest', async ({ page }) => {
    await open(page, `#/services/${SVC}/contract`);
    for (const l of ['Running now', 'Last breaking', 'First version']) await expect(view(page).getByRole('link', { name: l, exact: true }), `the ${l} chip`).toBeVisible();
    await view(page).getByRole('link', { name: /^Running in \S+ vs latest$/ }).click();
    await expect(view(page).locator('h2').filter({ hasText: /^What changed from / })).toBeVisible();
  });
});

// ---- the explain-cause marks (▲ ? ✕ ... explain cause) on every page that draws them ----
const MARKS: [string, string, string][] = [
  ['', 'service', `#/services/${SVC}`], ['', 'contract', `#/services/${SVC}/contract`], ['', 'revision', '#/services/shipping-rates/v/2.0.0'],
  ['', 'compare', '#/services/payments-api/changes?compare=3.0.0..4.0.0'], ['', 'cluster', '#/clusters/eu-prod'], ['', 'external', '#/externals/stripe'],
  ['', 'golden-path', '#/golden-paths/http-service'], ['', 'offering', '#/offerings/postgresql'], ['', 'owner', '#/teams/payments'],
  ['', 'domain', '#/domains/payments'], ['', 'target', '#/targets/5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11/prod/Deployment/orders-service'],
  ['', 'repository', '#/repositories/github.com/trianalab/orders-service'], ['', 'service-inferred', `#/services/${INF}`],
];
// On an isometric page the model's state badge is its problem mark (the 2D body it replaces stays hidden); a model whose
// label the label pass hid shows its badge with the label, on hover or focus, as the 3D copy draws it
const isoReveal = async (page: Page, m: Locator) => {
  const model = view(page).locator('.iso-n:has(.bdg.pmark)').first();
  if (!(await m.isVisible()) && await model.count()) await model.hover();
};
test.describe('UC-EXPLAIN-CAUSE', () => {
  test('[UC-EXPLAIN-CAUSE] edge: on a phone an isometric model shows its problem mark once zoomed in and focused, and it explains its cause', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await open(page, '#/domains/payments');
    // a phone draws the scene far out, marks and labels hidden (the copy's semantic zoom): zoom in until they show
    const svg = view(page).locator('svg.iso-svg').first();
    for (let i = 0; i < 6 && /lod-far/.test((await svg.getAttribute('class')) ?? ''); i++) await view(page).getByRole('button', { name: 'Zoom in' }).first().click();
    await expect(svg).not.toHaveClass(/lod-far/);
    const model = view(page).locator('.iso-n:has(.bdg.pmark)').first();
    // a keyboard reaches the model (no hover on a phone): focus it, then step out and back so it is keyboard focus
    await model.focus(); await page.keyboard.press('Shift+Tab'); await page.keyboard.press('Tab');
    const m = model.locator('.bdg.pmark');
    await expect(m, 'the model shows its explain-cause mark').toBeVisible({ timeout: 3000 });
    await expect(m).toHaveAttribute('aria-label', /explain cause$/);
    await m.click();
    await expect(page.locator('.drill'), 'the mark opens the drill of its cause').toBeVisible({ timeout: 5000 });
  });
  for (const [id, r, hash] of MARKS) {
    test(`[UC-EXPLAIN-CAUSE] happy: a problem mark on ${r} explains its cause`, async ({ page }) => {
      await open(page, hash);
      const check = async () => {
        const m = view(page).locator('[role=button][aria-label*="explain cause"], button[aria-label*="explain cause"], button:has-text("explain cause")').filter({ visible: true }).first();
        await isoReveal(page, m);
        await expect(m, `${r} draws an explain-cause mark`).toBeVisible({ timeout: 3000 });
        const h = await page.evaluate(() => location.hash);
        await m.click();
        await expect.poll(async () => (await page.evaluate(() => location.hash)) !== h || (await page.locator('#drill-root *:visible, [role=dialog]:visible, .drill:visible').count()) > 0, { timeout: 3000, message: 'the mark opens the drill or the explanation' }).toBe(true);
      };
      if (id) await known(id, check); else { await check(); await expect(page.locator('.drill'), `the drill opens over ${r}`).toBeVisible({ timeout: 5000 }); }
    });
  }
  test('[UC-EXPLAIN-CAUSE] edge: a drill opened on Home names its cause and can be closed', async ({ page }) => {
    await draws(page, '#/?drill=checks%3Aorders-service%3Aruntime');
    // the runtime drill lists the failing checks of the service's own targets, each in words with "<CODE> in <env>" under it
    const checks = page.locator('.drill .focusd a.fn[href*="df="]');
    await expect(checks.filter({ hasText: /[A-Z][a-z]+(?: [a-z]+)+ in [a-z]/ }).first(), 'the drill names a failing check').toBeVisible({ timeout: 10000 });
    // the first check's cause is open on arrival; selecting another check's mark opens its cause instead
    const why = page.locator('.drill .dcause .dc-why');
    await expect(why).toBeInViewport();
    if (await checks.count() > 1) {
      const before = await why.innerText();
      // the checks draw worst first: the second mark selects the check drawn second, whatever its index in the answer
      const df = /df=\d+/.exec((await checks.nth(1).getAttribute('href')) ?? '')![0];
      await page.locator('.drill [role=button][aria-label*="explain cause"]').nth(1).click();
      await expect.poll(() => page.evaluate(() => decodeURIComponent(location.hash)), { message: 'the mark selects its check' }).toContain(df);
      await expect.poll(() => why.innerText(), { message: 'the open cause is the selected check' }).not.toBe(before);
    }
    // the page behind the drill is inert: out of the tab order and the accessibility tree
    expect(await page.evaluate(() => (document.getElementById('shell-wrap') as HTMLElement & { inert: boolean }).inert)).toBe(true);
  });
  // #600 M15o: Why? answers on open wherever it is pressed: the cause in words and the next step are on screen
  // with no further click, in a panel sized to its content
  const explained = async (page: Page) => {
    const c = page.locator('.drill .dcause').first();
    await expect(c.locator('.dc-why'), 'the cause in words is open').toBeInViewport({ timeout: 10000 });
    await expect(c.locator('.dc-next'), 'the next step is open').toBeInViewport();
    expect((await c.locator('.dc-why').innerText()).trim().length, 'the cause says something').toBeGreaterThan(10);
    expect((await page.locator('.drill').boundingBox())!.width, 'a panel, not the whole screen').toBeLessThan(page.viewportSize()!.width);
  };
  test('[UC-EXPLAIN-CAUSE] happy: Why? on a Home Fix row opens the cause and the next step', async ({ page }) => {
    await open(page, '#/');
    await page.locator('#me-queue #mq-fix ~ ol .mq-acts [data-why]').first().click();
    await explained(page);
  });
  test('[UC-EXPLAIN-CAUSE] happy: Why? on a service page opens the cause and the next step', async ({ page }) => {
    await open(page, '#/services/billing-cycles');
    await btn(view(page), 'Why?').click();
    await explained(page);
    await expect(page.locator('.drill .dcause .dc-why').first(), 'the lifecycle cause the service page lists').toContainText('the version that replaces it');
  });
  test('[UC-EXPLAIN-CAUSE] happy: Why? on a held change in Delivery opens the cause and the next step', async ({ page }) => {
    await open(page, '#/delivery');
    await view(page).locator('button.tk-held', { hasText: /readiness \d+/ }).first().click();
    await btn(dlg(page), 'Why?').click();
    await explained(page);
    await expect(page.locator('.drill .dcause h3').first()).toHaveText(/not ready for production/i);
  });

});

// ---- search suggestions: every input that suggests (controls-baseline.json, suggest: true) ----
const HERE = path.dirname(fileURLToPath(import.meta.url));
const MOCK = JSON.parse(fs.readFileSync(path.join(HERE, '..', 'controls-baseline.json'), 'utf8')) as Record<string, Record<string, { kind: string; suggest?: boolean }>>;
const DASH: Record<string, string> = { home: '#/', 'home-team': '#/?group=team', 'home-env': '#/?group=env', 'home-security': '#/?show=all&lens=security', 'home-externals': '#/?fold=externals', graph: '#/?full=1', contract: `#/services/${SVC}/contract`, revision: '#/services/shipping-rates/v/2.0.0', 'offering-create': '#/offerings/postgresql/create?step=1' };
// any other route the baseline records is at its route-map.yaml address
for (const r of (yaml.load(fs.readFileSync(path.join(HERE, '..', 'route-map.yaml'), 'utf8')) as { routes: { id: string; dashboard: string }[] }).routes) DASH[r.id] ??= r.dashboard;
const SUGGEST_DEFECT: Record<string, string> = {};
// the extra crawl routes (x-*) are the crawler's: it checks their suggestions against the baseline
// a field the crawler's reader is not offered on purpose (known-defects.yaml crawler: got missing, e.g. offering-accept's
// Owner, team platform's) is kept in the baseline as a finding, never a field this reader can type in
const OFF = ((yaml.load(fs.readFileSync(path.join(HERE, '..', 'known-defects.yaml'), 'utf8')) as { crawler?: { match: string; got?: string }[] }).crawler ?? []).filter((c) => c.got === 'missing').map((c) => new RegExp(c.match));
const SUGGESTS = Object.entries(MOCK).filter(([rk]) => rk.endsWith('@1440') && !rk.startsWith('x-')).flatMap(([rk, cs]) => Object.entries(cs).filter(([k, c]) => c.suggest && !k.includes(' > ') && !OFF.some((re) => re.test(`${rk} ${k}`))).map(([k]) => [rk.split('@')[0], k] as [string, string]));
const input = (page: Page, key: string) => { const l = key.slice(5); return /^(a|b|svc|j)$/.test(l) ? view(page).locator(`input[name=${l}]`).first() : l === 'Search' ? page.locator('#q') : field(page).getByPlaceholder(new RegExp('^' + l.replaceAll('*', '.*'))).or(field(page).getByLabel(new RegExp('^' + l.replaceAll('*', '.*')))).first(); };
// a field of the page, or of the dialog its address opens (offering-accept's ?accept=1 opens Declare over the page)
const field = (page: Page) => page.locator('#dlg-root .dlg').or(view(page));
test.describe('UC-SEARCH-SUGGEST', () => {
  for (const [r, key] of SUGGESTS) {
    test(`[UC-SEARCH-SUGGEST] happy: ${r} ${key} suggests matches for a prefix`, async ({ page }) => {
      expect(DASH[r], `${r} has a dashboard address in this spec`).toBeTruthy();
      await open(page, DASH[r]);
      const f = input(page, key);
      await expect(f, `${r} has the field ${key}`).toBeEditable();
      const run = async () => { const s = await suggest(page, f, /^text:[ab]$/.test(key) ? '1.' : 'pa'); expect(s.length, `${key} on ${r} suggests`).toBeGreaterThan(0); };
      const d = SUGGEST_DEFECT[key];
      if (d) await known(d, run); else await run();
    });
  }
  test('[UC-SEARCH-SUGGEST] edge: a prefix that matches nothing says so instead of an empty list', async ({ page }) => {
    await open(page, '#/');
    const s = await suggest(page, page.locator('#q'), 'zzzq'); expect(s.join(' ') || (await page.locator('[data-nomatch]').first().innerText({ timeout: 5000 }).catch(() => '')), 'no match is said (kit/NoMatch)').toMatch(/no .*match|nothing/i);
  });
});

// ---- Settings and its overlays (#/settings) ----
test.describe('UC-SETTINGS', () => {
  test('[UC-SETTINGS] happy: the guided form finds a setting, edits Level and Scope, opens its Code and its History', async ({ page }) => {
    await open(page, '#/settings/advanced', { as: 'pat' });
    await expect(title(page)).toContainText('Settings');
    await expect(view(page)).toContainText('Pacto governs itself');
    const find = fld(view(page), 'Find a setting'); await edits(find, 'scope'); await expect(view(page)).toContainText(/Whole cluster|One namespace/); await find.fill('');
    await expect(view(page), 'the settings come in groups with their counts').toContainText('Settings by group, more under Advanced', { timeout: 3000 }); // one figure, one place: no count of settings
    const level = view(page).locator('[data-sg=profile]');
    await selects(level.getByRole('combobox', { name: /^Pacto mode$/ }));
    await selects(level.getByRole('combobox', { name: /^Scope$/ }));
    // the header's Code is the one Code entry (#600 M16 phase 13e): it shows the settings YAML, and no Form | Code switch
    // repeats it under the tabs
    await expect(view(page).getByRole('group', { name: /^(Edit|Show) as$/ })).toHaveCount(0);
    await view(page).locator('.ph .code-btn').click({ timeout: 3000 }); await expect(dlg(page)).toContainText('settings.yaml'); await page.keyboard.press('Escape');
    await view(page).locator('[data-sg=history] summary').click({ timeout: 3000 }); await expect(view(page).locator('[data-sg=history]')).toContainText(/version \d+ is current/);
    await act(page, 'Reset overrides to default'); /* a removal sits under the header's More (#600 M16 phase 4) */ await expect(dlg(page)).toBeVisible({ timeout: 3000 });
  });
  test('[UC-SETTINGS] edge: the overlays: expose the dashboard, export as chart, agent access and break-glass', async ({ page }) => {
    await open(page, '#/settings');
    // Expose the dashboard sits inside the Settings version chip (#600 M16)
    await view(page).locator('.selfm > summary').click({ timeout: 3000 });
    await view(page).locator('summary', { hasText: 'Expose the dashboard' }).click({ timeout: 3000 });
    await toggles(view(page).getByRole('checkbox', { name: /^Expose the UI/ })); await expect(view(page).locator('[data-xu]')).toContainText(/login/i);
    await open(page, '#/settings/advanced', { as: 'pat' });
    // the chart is read from every cluster with the caller's own kubeconfig, so Download gives the command that writes it
    await btn(view(page), 'Download the chart').click({ timeout: 3000 }); await expect(view(page).locator('#set-export')).toContainText('pacto export helm -o pacto-installation');
    await expect(view(page), 'the settings audit log').toContainText(/Audit log\s*the newest three/, { timeout: 3000 });
    await open(page, '#/settings/agents', { as: 'pat' });
    await btn(view(page), /^Revoke agent access /).click({ timeout: 3000 }); await expect(dlg(page)).toBeVisible({ timeout: 3000 });
    // a person outside team platform sees agent access read-only (flow audit C1); team platform adds one
    await open(page, '#/settings/agents', { as: 'alice' });
    // round 3 W34 (RC58): the same form, which goes to team platform as a draft, with one permission sentence
    const give = view(page).getByRole('link', { name: /Give an agent read-only access/ }).or(view(page).getByRole('button', { name: /Give an agent read-only access/ }));
    await expect(give).toHaveCount(1);
    await expect.poll(async () => ((await view(page).innerText()).match(/view only|goes to them as a draft/gi) ?? []).length, 'one permission sentence').toBe(1);
    await open(page, '#/settings/agents', { as: 'pat' });
    await navigates(page, () => view(page).getByRole('link', { name: /Give an agent read-only access/ }).or(view(page).getByRole('button', { name: /Give an agent read-only access/ })).first().click({ timeout: 3000 }));
    await expect(view(page).locator('.crumb'), 'the agent flow is a page of Settings (flow audit C2)').toContainText('Settings');
    // emergency access: Settings keeps only the on/off rule; a request and its open grants live on a Stage (#600 M16)
    await open(page, '#/settings/safety');
    const bg = view(page).locator('#breakglass');
    await expect(bg.getByRole('button', { name: /^Request/ }), 'no second request form').toHaveCount(0);
    await expect(bg).toContainText('More > Emergency access');
    await expect(view(page).locator('[data-skey="delivery.breakGlass.enabled"]')).toHaveCount(1);
    // connecting a system is a data source; Settings > Connections only turns Pacto's reads on and links there (P2)
    await open(page, '#/settings/connections');
    await expect(view(page).locator('details[data-sg="integrations"] .set-own a')).toHaveAttribute('href', '#/sources');
    await expect(view(page).locator('[data-skey="dashboard.backstage.url"]')).toHaveCount(0);
  });
});

// ---- Repositories (#/repositories/<repo>) ----
const REPO = '#/repositories/github.com/trianalab/payments-service';
test.describe('UC-REPO-BADGE', () => {
  test('[UC-REPO-BADGE] happy: a repository shows its CI connection, its publish and CI runs, and its badges', async ({ page }) => {
    await draws(page, REPO);
    await expect(view(page).locator('[data-arrives], .arrives'), 'the page is not an arrives-with stub').toHaveCount(0, { timeout: 3000 });
    // the server serves no CI caller text: the fold names the caller and gives pacto ci init, which writes it
    await expect(view(page).locator('#r-ci summary').first()).toContainText('CI connection'); await expect(view(page).locator('#r-ci')).toContainText('pacto ci init');
    // its runs on the retired pacto-actions fill more than a page of 20: the pager pages them
    await expect(view(page).locator('#r-runs summary').first()).toContainText('Publish and CI runs');
    // R5-23 (RC40): the runs are drawn as one mark each first, each leading to its record; the rows are behind Show as a list
    await expect(view(page).locator('#r-runs [data-run-strip] a[href^="#/metrics/runs"]').first()).toBeVisible();
    await view(page).locator('#r-runs [data-run-list] summary').click();
    // a run row leads to its record in Metrics; the external CI run is a secondary link in a new tab
    await expect(view(page).locator('#r-runs li .k a[href^="#/metrics/runs"]').first()).toBeVisible();
    await expect(view(page).locator('#r-runs a[target="_blank"]', { hasText: 'CI run' }).first()).toHaveAttribute('rel', /noopener/);
    await view(page).locator('#r-runs button[aria-label="Next page"]').click({ timeout: 3000 });
    await expect(view(page).locator('#r-runs .pager')).toContainText('page 2 of');
    // the Badges fold opens closed; the demo opts the payments team's services in, so it reads on
    await view(page).locator('#r-badges summary').click();
    // who may show a badge is the dashboard.badges setting: the fold links there instead of a toggle (#600 M15l P11)
    await expect(view(page).locator('#r-badges a[data-badgeset]')).toHaveAttribute('href', '#/settings?q=dashboard.badges');
    // the CI step is one instruction (pacto ci init) and CI publisher trust is linked by its own name (P12)
    await expect(view(page).locator('#r-ci a', { hasText: 'Connect CI publisher trust' })).toHaveAttribute('href', '#/sources/connect?kind=ci&step=2');
    await btn(view(page), /^Copy https:/).click({ timeout: 3000 });
  });
  test('[UC-REPO-BADGE] edge: an unknown repository is said so', async ({ page }) => {
    await unknownEntity(page, '#/repositories/github.com/nobody/no-such-repo-e2e');
  });
});

// ---- the vulnerability page and the security lens ----
const CVE = '#/vulnerabilities/CVE-2026-48213';
test.describe('UC-SECURITY-LENS', () => {
  test('[UC-SECURITY-LENS] happy: the lens lists the open advisories and drills to the advisory', async ({ page }) => {
    await open(page, '#/?show=all&lens=security');
    await expect(page.locator('#modebar'), 'the lens names the open advisories').toContainText(/open advisor/);
    { const l = page.locator('#sec-lens').first(); await expect(l, 'the security lens toggle is shown').toBeVisible({ timeout: 3000 }); expect(await l.evaluate((x) => x.getAttribute('aria-pressed') === 'true' || x.getAttribute('aria-checked') === 'true' || (x as HTMLInputElement).checked === true), 'the security lens is on').toBe(true); }
    await navigates(page, () => page.locator('#modebar a[href^="#/vulnerabilities/"]').first().click({ timeout: 3000 }));
  });
  test('[UC-SECURITY-LENS] happy: an advisory lists who it affects and offers plan, VEX, exception and notify', async ({ page }) => {
    await draws(page, CVE);
    await expect(view(page).locator('[data-arrives], .arrives'), 'the page is not an arrives-with stub').toHaveCount(0, { timeout: 3000 });
    // the verdicts read in words; each keeps its refusal code in data-code, as every refusal does since refusals in words
    await expect(view(page).locator('[data-code=VulnerabilityBlocksPromotion], [data-code=SbomMissing]').first(), 'the affected services with their verdicts').toBeVisible({ timeout: 3000 });
    await navigates(page, () => view(page).getByRole('link', { name: 'Plan the upgrade' }).first().click({ timeout: 3000 }));
    await open(page, CVE);
    await navigates(page, () => view(page).getByRole('link', { name: 'Download a VEX document' }).first().click({ timeout: 3000 }));
    await open(page, CVE);
    await navigates(page, () => view(page).getByRole('link', { name: /^Add an / }).first().click({ timeout: 3000 }));
    await open(page, CVE);
    await changes(page, view(page), () => btn(view(page), /^Notify \d+ owners?$/).click({ timeout: 3000 }));
  });
  test('[UC-SECURITY-LENS] happy: the ladders draw the vulnerabilities gate the production Stages declare', async ({ page }) => {
    await open(page, '#/build/path');
    await view(page).locator('[data-mgate$=">prod"]').first().click();
    await expect(view(page).locator('.mt-card [data-gopen$="|vuln"]').first()).toBeVisible({ timeout: 5000 });
  });
  test('[UC-SECURITY-LENS] edge: an unknown advisory is said so', async ({ page }) => {
    await unknownEntity(page, '#/vulnerabilities/CVE-0000-00000');
  });
});

// ---- Build writes: drag a gate onto a line, create offering, golden path, environment, ladder or gate ----
test.describe('UC-BUILD-WRITE', () => {
  test('[UC-BUILD-WRITE] happy: a step of Path to production takes a check and a \'+\' takes an environment, into the draft', async ({ page }) => {
    await open(page, '#/build/path', { as: 'pat' });
    await expect(view(page)).toContainText('Environments are where services run');
    await view(page).locator('[data-mgate$=">prod-us"]').first().click();
    const card = view(page).locator('.mt-card');
    await selects(card.getByLabel('Kind of gate').filter({ visible: true }).first());
    await changes(page, card, () => card.locator('[data-gadd]').first().click({ timeout: 3000 }));
    await open(page, '#/build/path', { as: 'pat' });
    await changes(page, view(page), () => view(page).locator('[data-mins]').first().click({ timeout: 3000 }));
    await expect(view(page).locator('[data-envc-name]'), "'+' opens the environment panel's create mode").toBeVisible();
  });
  // the goals are the product's own (gate.mjs fails a goal src/app does not name); environments, ladders and gates live on
  // Path to production.
  // Each walk fills what its goal needs (a pick, a name, a rule, an identity, an edit) and reaches Review and publish,
  // where the draft is planned through /api/block/plan and the plan can be published.
  // each Continue waits for the next step to draw before the next one is pressed
  const cont = async (page: Page, n: number) => { for (let i = 0; i < n; i++) { const at = Number(new URL(page.url()).hash.match(/step=(\d)/)?.[1] ?? 1); await view(page).locator(`[data-cfnext="${at}"]`).click({ timeout: 3000 }); await expect(page, `step ${at + 1} draws`).toHaveURL(new RegExp(`step=${at + 1}`), { timeout: 5000 }); await expect(view(page).locator(`[data-cfstep="${at + 1}"], [data-cfnext="${at + 1}"], [data-cfpublish]`).first()).toBeVisible({ timeout: 5000 }); } };
  // the first thing Pacto found (the found tab draws once the catalog is read)
  const pickFirst = async (page: Page) => { const v = view(page); await expect(v.locator('[data-cftab="found"]')).toBeVisible(); await v.locator('[data-cfpick^="found|"]').first().click({ timeout: 8000 }); };
  // reaches Review and publish with the draft planned through /api/block/plan, and the plan can be published
  const planned = async (page: Page, plans: () => Promise<number>, publish: RegExp) => {
    await expect(page.locator('main')).toContainText(/Review and publish|Publish the platform map/);
    await expect.poll(plans, { timeout: 8000, message: 'the draft is planned through /api/block/plan' }).toBeGreaterThan(0);
    const drawer = page.locator('[data-cf-drawer]');
    await expect((await drawer.count()) ? drawer.locator('[data-cf-publish]') : btn(view(page), publish), 'the plan can be published').toBeEnabled({ timeout: 8000 });
  };
  const walks: [string, (page: Page, plans: () => Promise<number>) => Promise<void>][] = [
    // an environment is the create mode of its panel, a gate a check on a step: both end at the one Review and publish
    ['an environment', async (page, plans) => { await open(page, '#/build/path?focus=new:env', { as: 'pat' }); await view(page).locator('[data-envc-name]').fill('perf-e2e'); await view(page).locator('[data-envc-add]').click({ timeout: 3000 }); await page.locator('[data-bk-bar] [data-cf-review]').click(); await planned(page, plans, /^(Publish|Send for approval)/); }],
    ['a gate', async (page, plans) => { await open(page, '#/build/path', { as: 'pat' }); await view(page).locator('[data-mgate$=">prod-us"]').first().click({ timeout: 3000 }); const card = view(page).locator('.mt-card'); await card.locator('select[data-gsel]').first().evaluate((x: HTMLSelectElement) => { x.value = 'runtime'; x.dispatchEvent(new Event('change', { bubbles: true })); }); await card.locator('[data-gadd]').first().click({ timeout: 3000 }); await card.locator('[data-gr-save]').click({ timeout: 3000 }); await page.locator('[data-bk-bar] [data-cf-review]').click(); await planned(page, plans, /^(Publish|Send for approval)/); }],
    ['an agent access', async (page, plans) => { await open(page, '#/build/new?goal=agent&step=1', { as: 'pat' }); /* agent access is the platform team's: who is off it proposes it */ await cont(page, 2); await addId(page); await cont(page, 1); await planned(page, plans, /^Publish agents-read-only$/); }],
    ['a ladder', async (page, plans) => { await open(page, `#/build/path?focus=${encodeURIComponent('ladder:test>prod')}`, { as: 'pat' }); await view(page).getByRole('button', { name: /^Move .* later$/ }).and(view(page).locator(':enabled')).first().click({ timeout: 3000 }); await page.locator('[data-bk-bar] [data-cf-review]').click(); await planned(page, plans, /^(Publish|Send for approval)/); }],
  ];
  // the block flow publishes the plan reviewed, then the page reads again at once (pacto:refresh), never only on the poll
  test('[UC-BUILD-WRITE] happy: publishing an agent access through its block flow makes the page read again', async ({ page }) => {
    await page.addInitScript(() => {
      const w = window as unknown as { __refresh: number; __reads: number }; w.__refresh = 0; w.__reads = 0;
      // the demo engine asks for a read of its own as its promoter moves (boot.js relays it): only the page's own count
      addEventListener('pacto:refresh', () => { if (!/boot\.js/.test(new Error().stack ?? '')) w.__refresh++; });
      // the demo serves the API inside the tab: count the reads its engine serves after the refresh
      let real: ((...a: unknown[]) => unknown) | undefined;
      Object.defineProperty(window, '__pactoServe', { configurable: true, get: () => real && ((m: string, p: string, ...r: unknown[]) => { if (w.__refresh && m === 'GET' && /^\/api\//.test(p)) w.__reads++; return real!(m, p, ...r); }), set: (f) => { real = f; } });
    });
    let refreshed = false, netReads = 0;
    page.on('request', (q) => { if (refreshed && q.method() === 'GET' && /\/api\//.test(q.url())) netReads++; });
    // who grants agents access is team platform (cold test 12 B8: the server refuses anyone else's publish)
    await open(page, '#/build/new?goal=agent&step=1', { as: 'pat' });
    await fld(view(page), /^Name/).fill('perf-e2e-refresh');
    await cont(page, 2); await addId(page); await cont(page, 1);
    const pub = btn(view(page), /^Publish perf-e2e-refresh$/);
    await expect(pub, 'the reviewed plan can be published').toBeEnabled({ timeout: 8000 });
    refreshed = true; // a live dashboard reads over the network: count its reads from the publish on
    await publishes(page, pub);
    // R5-04: the result is the one Review and publish's (ChangeFlow), named from the planned change
    await expect(view(page).locator('[data-cf-result="Published"]'), 'the publish answers').toContainText('perf-e2e-refresh is published', { timeout: 15_000 });
    await expect.poll(() => page.evaluate(() => (window as unknown as { __refresh: number }).__refresh), { message: 'the block flow asks the page to read again' }).toBe(1);
    await expect.poll(async () => netReads + (await page.evaluate(() => (window as unknown as { __reads: number }).__reads)), { timeout: 8000, message: 'the page reads the fleet again' }).toBeGreaterThan(0);
  });
  // what Pacto found running (an inferred offering) is offered through the one offer wizard (R17-12, RC101): The catalog's
  // accept opens Offer to teams with the found offering picked. A found template is saved as a golden path through the
  // wizard's one Review and publish instead (R5-04, RC50): offerings.spec UC-GP-ACCEPT walks it
  test('[UC-BUILD-WRITE] edge: offering what Pacto found opens the offer wizard with it picked', async ({ page }) => {
    await open(page, '#/build/catalog', { as: 'pat' }); /* team platform offers what Pacto found (flow audit C1) */
    await view(page).locator('[data-bk-accept]').first().click({ timeout: 8000 });
    await expect(title(page)).toHaveText('Offer to teams');
    await expect(view(page).getByRole('heading', { level: 3, name: / picked$/ }), 'the found offering is the pick').toBeVisible();
  });
  for (const [what, walk] of walks) {
    test(`[UC-BUILD-WRITE] edge: creating ${what} plans through /api/block/plan before it publishes`, async ({ page }) => {
      // the demo serves the API inside the tab (no network request): count the plans at its engine's entry point too; a
      // person off the platform team plans a proposal (POST /api/block/drafts/ask/plan, kit/propose.ts)
      await page.addInitScript(() => {
        let real: ((...a: unknown[]) => unknown) | undefined; const w = window as unknown as { __plans?: number };
        Object.defineProperty(window, '__pactoServe', { configurable: true, get: () => real && ((m: string, p: string, ...r: unknown[]) => { if (/^\/api\/block\/(drafts\/ask\/)?plan\b/.test(p)) w.__plans = (w.__plans || 0) + 1; return real!(m, p, ...r); }), set: (f) => { real = f; } });
      });
      let netPlans = 0; page.on('request', (q) => { if (/\/api\/block\/(drafts\/ask\/)?plan\b/.test(q.url())) netPlans++; });
      await walk(page, async () => netPlans + (await page.evaluate(() => (window as unknown as { __plans?: number }).__plans || 0)));
    });
  }
});

// ---- Path to production: reorder, insert, remove, follow a rule; code in Advanced ----
test.describe('UC-ENVIRONMENTS', () => {
  test('[UC-ENVIRONMENTS] edge: environments reorder, add, remove, follow a rule and group, field by field', async ({ page }) => {
    // main (test → prod) has services that follow it, so Delete ladder meets LadderInUse; dev → staging → prod has none
    await open(page, `#/build/path?focus=${encodeURIComponent('ladder:test>prod')}`, { as: 'pat' });
    const v = view(page);
    await expect(v.locator('.ladp')).toBeVisible();
    await changes(page, v, () => v.getByRole('button', { name: /^Move .* later$/ }).and(v.locator(':enabled')).first().click({ timeout: 3000 }));
    await changes(page, v, () => v.getByRole('button', { name: /^Move .* earlier$/ }).and(v.locator(':enabled')).first().click({ timeout: 3000 }));
    await changes(page, v, () => v.getByRole('button', { name: /^Remove .* from .*/ }).first().click({ timeout: 3000 }));
    // a select draws as the kit's combobox: the native select under it is hidden, so the visible control is the one to use
    const vis = (label: string | RegExp) => v.getByLabel(label).filter({ visible: true }).first();
    await selects(vis('Services that follow it'));
    { const r = vis('Services that follow it'); const lb = await r.getAttribute('aria-controls'); await r.click({ timeout: 3000 }); await page.locator(`#${lb} [role=option]`, { hasText: 'domain =' }).click({ timeout: 3000 }); await edits(vis(/^Value$/), 'payments'); }
    // Delete ladder goes into the draft; the platform map plan refuses it while services follow it (LadderInUse), shown at
    // the ladder the panel keeps drawn (R15-forms: the server's verdict, never a client rule); Discard keeps the ladder
    { await btn(v, 'Delete ladder').click({ timeout: 3000 }); await expect(v.locator('.ladp [data-ferr="ladder"] [data-refusal]').first(), 'Delete ladder is refused at its panel with LadderInUse while services follow it').toHaveAttribute('data-code', 'LadderInUse', { timeout: 5000 }); await page.locator('[data-bk-bar] [data-bk-discard]').click({ timeout: 3000 }); }
    // '+' between two steps opens the environment panel's create mode, named and placed there
    // a named environment goes into the draft with its Add, as the environment panel's create mode adds it everywhere
    { await v.locator('.ladp [data-ld-ins]').nth(1).click({ timeout: 3000 }); await edits(v.locator('[data-envc-name]'), 'perf-e2e'); await v.locator('[data-envc-add]').click({ timeout: 3000 }); }
    await expect(page.locator('[data-bk-bar] [data-cf-review]'), 'the edit waits in the unsaved changes bar').toBeVisible({ timeout: 3000 });
  });
  test('[UC-ENVIRONMENTS] edge: code mode shows the platform map as editable YAML and goes back to Visual', async ({ page }) => {
    await open(page, '#/build/advanced');
    const y = view(page).getByLabel('Platform map declarations, YAML');
    await expect(y, 'the YAML is shown').toBeVisible({ timeout: 3000 });
    { await expect(y).toBeEditable({ timeout: 3000 }); await expect(y).toHaveValue(/ladder|environment|offering/i); }
    await navigates(page, () => view(page).getByRole('link', { name: 'Build' }).first().click({ timeout: 3000 }));
  });
});
test.describe('UC-SHARE-CATALOG', () => {
  test('[UC-SHARE-CATALOG] edge: removing an imported catalog asks first and is refused while its blocks are in use', async ({ page }) => {
    await open(page, '#/build/registry', { as: 'pat' });
    await expect(view(page)).toContainText('What is in your registry?');
    await act(page, 'Remove imported catalog'); /* a removal sits under the header's More (#600 M16 phase 4) */ await expect(dlg(page)).toBeVisible({ timeout: 3000 });
    await expect(dlg(page), 'the confirm lists the blocks from it in use').toContainText(/Blocks from it in use/, { timeout: 3000 });
    await expect(dlg(page).locator('[data-refusal]').first(), 'removal is refused with CatalogInUse, the code kept for tools and never shown (flow audit B6)').toHaveAttribute('data-code', 'CatalogInUse', { timeout: 10000 });
  });
});
test.describe('UC-CONNECT-SOURCE', () => {
  test('[UC-CONNECT-SOURCE] edge: The platform names it Connect a data source, as Data sources does (#600 M15l P13)', async ({ page }) => {
    await open(page, '#/build');
    await view(page).locator('[data-bk-door="platform"]').click({ timeout: 3000 });
    await expect(page).toHaveURL(/#\/build\/path$/);
    const go = view(page).locator('[data-bk-plane-go="source"]');
    await expect(go).toHaveText('Connect a data source', { timeout: 5000 });
    await expect(go).toHaveAttribute('href', '#/sources/connect?step=1');
    // the platform page also links Agent permissions beside it (the platform door holds both)
    await expect(view(page).locator('[data-bk-plane-go="agent"]')).toHaveText('Agent permissions');
    await expect(view(page).locator('[data-bk-plane]')).not.toContainText('four short steps');
  });
});
test.describe('UC-WELCOME', () => {
  test('[UC-WELCOME] edge: search offers New agent access, which starts the agent access form (#600 M15l P9)', async ({ page }) => {
    await open(page, '#/');
    await page.keyboard.press('Control+k');
    await page.locator('#sq').fill('agent access');
    await expect(page.locator('#sres [role=option]').filter({ hasText: 'New agent access' })).toHaveAttribute('data-h', '#/build/new?goal=agent&step=1');
  });
});
