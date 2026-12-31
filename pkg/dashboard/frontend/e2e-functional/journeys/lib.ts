// Shared steps for the M12b journey specs (#600). Every test is titled "[<use case id>] happy: ..." or
// "[<use case id>] edge: ..." so e2e-functional/gate.mjs can prove each use case has both.
import { expect, test as base, type Page, type Locator } from '@playwright/test';
import fs from 'fs';
import path from 'path';
import { fileURLToPath } from 'url';
import * as yaml from 'js-yaml';
import { lint, hrefLint } from '../copy-lint.mjs';

export const LIVE = !!process.env.BASE_URL;
// fx(name): a demo fixture's name on the dashboard the journey runs against. The live kind demo publishes the story's
// services and the organization export-fleet writes, not the WebAssembly demo's hand-written bundles, so a journey that
// runs live (tests/acceptance/kind/delivery-demo.sh crud_beat) names the kind fixture that plays the same part.
const KIND: Record<string, string> = {
  'payments-service': 'payments-reconciler', // a team and a contact route, as payments-service has
};
export const fx = (name: string): string => (LIVE ? KIND[name] : undefined) ?? name;
export { expect };

// The guard every journey runs under (blind audit 2026-12-03, suite change 4): a page error or a console error (the
// engine exiting, "Pacto engine failed to load", a chunk that did not load) fails the test, unless known-defects.yaml
// `console:` names it with its DEFECTS.md row, which then shows as an expected failure.
const KD = yaml.load(fs.readFileSync(path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'known-defects.yaml'), 'utf8')) as { console?: { defect: string; match: string }[]; lint?: { defect: string; match: string; got?: string }[] };
// The copy a person reads where the journey ends (the view and any open dialog), for copy-lint.mjs: the end states of a
// flow are pages the crawler never loads. Text inside pre, code, textarea and the Code view is a file, not copy.
const COPY = () => {
  const vis = (x: Element) => (x as HTMLElement).checkVisibility?.({ visibilityProperty: true }) && x.getBoundingClientRect().width > 0 && !x.closest('[aria-hidden=true], [inert]');
  const skip = 'pre, code, textarea, .codeview, [contenteditable=true], .visually-hidden, .sr-only, .mtx th'; // .mtx th: a config key name
  const roots = [document.querySelector('main .view.on') || document.querySelector('#app'), ...document.querySelectorAll('[role=dialog]:not([hidden]), dialog[open], .drawer.on, .drw.on, #dlg-root > *')].filter(Boolean) as Element[];
  const parts: string[] = [], prose: string[] = [], heads: string[] = [], hrefs: string[] = [];
  for (const r of roots) { const w = document.createTreeWalker(r, NodeFilter.SHOW_TEXT); for (let n = w.nextNode(); n; n = w.nextNode()) { const e = n.parentElement; if (!e || e.closest(skip) || !vis(e)) continue; const t = (n.textContent || '').trim(); if (t) { parts.push(t); if (!e.closest('.mono')) prose.push(t); } }
    for (const h of r.querySelectorAll('h1, h2, h3, [role=dialog] > header, .dlg-h, dialog > h2')) if (vis(h)) heads.push((h as HTMLElement).innerText.trim());
    for (const a of r.querySelectorAll('a[href]')) if (vis(a)) hrefs.push(a.getAttribute('href') || ''); }
  // a free-text field that names an entity (an owner team, a cluster, an environment, a service, an offering): every one is
  // the shared EntityPick, fed from the fleet (maintainer finding, the U04 class), so a typed value that names nothing fails
  const free: string[] = [];
  for (const r of roots) for (const i of r.querySelectorAll<HTMLInputElement>('input:not([type]), input[type=text]')) { const l = (i.labels?.[0]?.querySelector('span') ?? i.labels?.[0])?.textContent?.trim() ?? i.getAttribute('aria-label') ?? ''; if (vis(i) && !i.dataset.entityPick && /^(owner( team| \(team\))?|team|cluster|environment|service( that declares it)?|offering)$/i.test(l)) free.push(l); }
  return { text: parts.join(' \u2063 '), prose: prose.join(' \u2063 '), heads, hrefs, free, at: location.hash.split('?')[0] || '#/' };
};
// R12-08 (RC88): an effect that writes what it reads loops until Svelte stops it (effect_update_depth_exceeded). That is never
// an expected failure: no allow-console annotation and no known-defects.yaml row lets it pass, at any console level
const DEPTH = /effect_update_depth_exceeded/;
export const test = base.extend<{ guard: void }>({
  guard: [async ({ page }, use) => {
    const errs: string[] = [];
    page.on('pageerror', (e) => errs.push('pageerror: ' + e.message.slice(0, 200)));
    page.on('console', (m) => { if (m.type() === 'error' || DEPTH.test(m.text())) errs.push('console: ' + m.text().slice(0, 200)); });
    await use();
    const open: string[] = [];
    // copy lint where the journey ends: each hit is keyed "<hash path> lint:<rule>" and known-defects.yaml lint: names the
    // DEFECTS.md row of the finding it is (match over the key, got over the sample), never the use case
    const c = page.isClosed() ? null : await page.evaluate(COPY).catch(() => null);
    // a test that breaks the page on purpose names the copy it expects (annotation allow-lint: <regex over the key>)
    const allowLint = test.info().annotations.filter((a) => a.type === 'allow-lint').map((a) => new RegExp(a.description || '^$'));
    if (c) {
      for (const l of c.free) open.push(`${c.at} entity-free-text: ${l}`);
      const hits = [...lint(c), ...[...new Set(c.hrefs)].map((h) => ({ rule: hrefLint(h), sample: h })).filter((h) => h.rule)] as { rule: string; sample: string }[];
      for (const h of hits.filter((x) => !allowLint.some((r) => r.test(`${c.at} lint:${x.rule}`)))) { const key = `${c.at} lint:${h.rule}`; const k = (KD.lint || []).find((x) => new RegExp(x.match).test(key) && (!x.got || new RegExp(x.got).test(h.sample))); if (k) test.info().annotations.push({ type: 'expected-failure', description: `${k.defect}: ${key}: ${h.sample}` }); else open.push(`${key}: ${h.sample}`); }
    }
    // a test that breaks the page on purpose names the error it causes (annotation allow-console: <regex>)
    const allow = test.info().annotations.filter((a) => a.type === 'allow-console').map((a) => new RegExp(a.description || '^$'));
    for (const e of new Set(errs)) { if (DEPTH.test(e)) { open.push(e); continue; } if (allow.some((r) => r.test(e))) continue; const k = (KD.console || []).find((c) => new RegExp(c.match).test(e)); if (k) test.info().annotations.push({ type: 'expected-failure', description: `${k.defect}: ${e}` }); else open.push(e); }
    expect(open, 'no page error, no console error and no copy-lint hit (copy-lint.mjs)').toEqual([]);
  }, { auto: true }],
});

// open(page, '#/offerings'): load the dashboard on a hash (live polling off) and wait until the page
// region has drawn and no area read is pending. Page errors are collected and fail the test at the end (see guard).
// as: the demo persona to act as (?as=, the browser demo's simulated sign-in; alice by default). pat is team platform,
// the team that removes platform objects. Live Kind signs in its own user and ignores it.
export async function open(page: Page, hash: string, { as = '' }: { as?: string } = {}) {
  const errs: string[] = ((page as unknown as { __errs?: string[] }).__errs ??= []);
  if (!(page as unknown as { __hooked?: boolean }).__hooked) { page.on('pageerror', (e) => errs.push(e.message)); (page as unknown as { __hooked?: boolean }).__hooked = true; }
  await page.goto(`?live=0${as ? `&as=${as}` : ''}&n=${Math.random().toString(36).slice(2)}${hash}`);
  await settled(page);
}
export async function settled(page: Page) {
  // the demo draws its heading before its engine boots (boot.js sets __pactoServe once it answers; a live dashboard runs no
  // boot.js): a heading alone is not a settled page
  await page.waitForFunction(() => { const a = document.querySelector('#app'), v = document.querySelector('main .view.on') || a; const w = window as unknown as { __pactoServe?: unknown; __pactoReady?: unknown }; return !!v && a?.getAttribute('aria-busy') !== 'true' && !!v.querySelector('h1, h2, .empty') && (typeof w.__pactoServe === 'function' || w.__pactoReady === undefined); }, null, { timeout: 60_000, polling: 100 });
  // a page draws its heading before its reads land: every part still reading says so (kit/Waiting, data-waiting), so a
  // settled page is one with no part reading. A read past its bound stays as it is: the test's own checks judge that page.
  await page.waitForFunction(() => !document.querySelector('main .view.on [data-waiting]'), null, { timeout: 20_000, polling: 100 }).catch(() => {});
  // a part that reads when it mounts and draws nothing meanwhile (an interface's own actions on How it is built, U28 on a
  // hosted runner) is settled by the page's one busy signal, the one every detector waits on (data/core.ts and
  // data/fact.svelte.ts __pactoFactsBusy): no read on its way, held for two polls so a read one answer starts is seen
  await page.evaluate(() => { (window as unknown as { __jIdle?: number }).__jIdle = 0; }).catch(() => {});
  await page.waitForFunction(() => { const w = window as unknown as { __pactoFactsBusy?: () => boolean; __jIdle?: number }; if (w.__pactoFactsBusy?.()) { w.__jIdle = 0; return false; } w.__jIdle = (w.__jIdle ?? 0) + 1; return w.__jIdle >= 2; }, null, { timeout: 20_000, polling: 100 }).catch(() => {});
}
// nodeAt(page, name): where the fleet view draws name, in page pixels, once it does: the map lays out a frame or more
// after the view settles, so a first read can find no node yet
export async function nodeAt(page: Page, name: string): Promise<{ x: number; y: number }> {
  let at: { x: number; y: number } | null = null;
  await expect.poll(async () => (at = await page.evaluate((n) => (window as unknown as { __perf: { nodeAt: (n: string) => { x: number; y: number } | null } }).__perf.nodeAt(n), name)), { message: `the drawing draws ${name}`, timeout: 15_000 }).not.toBeNull();
  return at!;
}
export const view = (page: Page): Locator => page.locator('main .view.on').first();
export const title = (page: Page) => view(page).locator('h1').first();
export const pageErrors = (page: Page) => ((page as unknown as { __errs?: string[] }).__errs ?? []);

// api(page, method, path, body): call the dashboard API through the page (the demo routes it into its engine, the live
// dashboard over HTTP with the session), returning the status and the parsed body.
export async function api(page: Page, method: string, path: string, body?: unknown): Promise<{ status: number; body: any }> {
  return page.evaluate(async ([m, p, b]) => {
    const r = await fetch('.' + p, { method: m as string, headers: b ? { 'content-type': 'application/json' } : {}, body: b ? JSON.stringify(b) : undefined });
    const t = await r.text(); let j: unknown = t; try { j = JSON.parse(t); } catch { /* text */ }
    return { status: r.status, body: j };
  }, [method, path, body] as const);
}
// the stable refusal code of an API answer, wherever the problem document carries it
export const codeOf = (b: any): string => String(b?.code ?? b?.refusal?.code ?? b?.errors?.[0]?.code ?? b?.detail?.match?.(/\b[A-Z][a-zA-Z]+[A-Z][a-zA-Z]+\b/)?.[0] ?? b?.title ?? '');

// known(defect, fn): a check that fails today because of an open product defect (e2e-functional/DEFECTS.md). A
// failure is recorded as an annotation and the test passes; once the fix lands the check passes and the annotation
// says the entry can go. The gate turns green as fixes land, never red.
// A failure that is a navigation error or a page that never drew is a broken check, not the defect: it fails the test.
export async function known(defect: string, fn: () => Promise<void>) {
  try { await fn(); test.info().annotations.push({ type: 'fixed', description: `${defect} no longer fails: delete it from DEFECTS.md and unwrap this check` }); }
  catch (e) {
    const m = (e as Error).message;
    if (/page\.goto|net::ERR_|Target page, context or browser has been closed|waitForFunction: Timeout 60000ms/.test(m)) throw new Error(`broken check ${defect}: ${m.split('\n')[0]}`);
    test.info().annotations.push({ type: 'expected-failure', description: `${defect}: ${m.split('\n')[0].slice(0, 200)}` });
  }
}

// suggest(input, prefix): clear a field, type a prefix, return the visible suggestions (its listbox options)
export async function suggest(page: Page, input: Locator, prefix: string): Promise<string[]> {
  await input.fill(''); await input.pressSequentially(prefix, { delay: 40 }); await page.waitForTimeout(400);
  const ids = ((await input.getAttribute('aria-controls')) || '').split(/\s+/).filter(Boolean);
  const opts = ids.length ? page.locator(ids.map((i) => `#${i} [role=option]`).join(', ')) : page.locator('[role=listbox]:visible [role=option]');
  // the suggestions read the fleet first: on a slow runner they arrive after the pause, so they are waited for, never forever
  await opts.first().waitFor({ state: 'attached', timeout: 5000 }).catch(() => {});
  return (await opts.allTextContents()).map((s) => s.trim()).filter(Boolean);
}

// edits(field, value): the field takes the value
export async function edits(field: Locator, value: string) {
  await expect(field).toBeEditable({ timeout: 5000 });
  await field.fill(value); await expect(field).toHaveValue(value);
}

// draws(page, hash): the route draws a heading and no page error; returns the heading text
export async function draws(page: Page, hash: string) {
  await open(page, hash);
  const h = await title(page).textContent();
  expect(h?.trim(), `${hash} has a heading`).toBeTruthy();
  expect(pageErrors(page), `${hash} raised no page error`).toEqual([]);
  return h!.trim();
}

// unknownEntity(page, hash): an address naming nothing gives an honest answer (a not-found or empty state), never a
// crash, a blank region or invented data
export async function unknownEntity(page: Page, hash: string) {
  await open(page, hash);
  await expect(view(page)).toContainText(/not found|no such|unknown|does not exist|isn.t (known|in)|nothing|\bNo [a-z]+( [a-z]+)? (named )?[a-z0-9.:/-]*e2e|\bNo [a-z]+ named|cannot find|couldn.t find|not in this/i);
  expect(pageErrors(page)).toEqual([]);
}

// pages(page): the first visible, enabled Next page of a pager changes what the list shows; its own Previous page brings
// the first page back
export async function pages(page: Page, scope: Locator = view(page)) {
  const next = scope.locator('button[aria-label="Next page"]:not([disabled])').filter({ visible: true }).first();
  await expect(next).toBeVisible({ timeout: 5000 });
  const pager = await next.getAttribute('data-pager');
  const before = await scope.innerText();
  await next.click();
  await expect.poll(() => scope.innerText(), { timeout: 5000 }).not.toBe(before);
  const prev = pager ? scope.locator(`button[aria-label="Previous page"][data-pager="${pager}"]`).first() : scope.getByRole('button', { name: 'Previous page' }).first();
  await prev.click();
  await expect.poll(() => scope.innerText(), { timeout: 5000 }).toBe(before);
}
// pagesIfLong(page): a list longer than one page pages (pages()); a list that fits one page shows no enabled pager
export async function pagesIfLong(page: Page, scope: Locator = view(page)) {
  if (await scope.locator('button[aria-label="Next page"]:not([disabled])').filter({ visible: true }).count()) return pages(page, scope);
  test.info().annotations.push({ type: 'note', description: 'the list fits one page: no enabled pager' });
}
// ctl(page, name): a visible control by its text or label (button, link, summary, menu item), whatever its role
export const ctl = (page: Page, name: string | RegExp) => view(page).locator('a, button, summary, [role=button], [role=menuitem], [role=tab]').filter({ hasText: name }).filter({ visible: true }).first();
// act(page, name): click an action, opening the page's "More actions" menu first when the action lives in it
// (an open menu floats on its own layer at the end of the page on a wide screen: body > .ovm-l)
export const menuItem = (page: Page, name: string | RegExp) => page.locator('body > .ovm-l, main .view.on .ovm-l').locator('button, a, [role=menuitem]').filter({ hasText: name }).filter({ visible: true }).first();
// inMore(page, sel): click a control the page header keeps under More (#600 M16 phase 4); an open menu floats on its own
// layer, so the control is found on the page once More is open
export async function inMore(page: Page, sel: string) {
  await view(page).locator('.ph-more > button').click();
  await page.locator(sel).filter({ visible: true }).first().click();
}
// #706 W3 P2: what a block's panel adds to it (a backup, an attachable) sits in its More settings fold: open it, then the control
export async function blockAct(page: Page, sel: string) {
  const fold = view(page).locator('.cb-side [data-sf-more]:not([open]) > summary');
  if (await fold.count()) await fold.first().click();
  return view(page).locator(sel);
}
export async function act(page: Page, name: string | RegExp) {
  const direct = ctl(page, name);
  if (!(await direct.count())) { const more = view(page).locator('button[aria-label="More actions"]').filter({ visible: true }).first(); if (await more.count()) { await more.click(); return menuItem(page, name).click(); } }
  await ctl(page, name).click();
}
// problemDoc(r): a refusal is a problem document with a reason (and a stable code where the API has one), never the
// router's plain "404 page not found" for a route the server does not have
export function refusedWithReason(r: { status: number; body: any }) {
  expect(r.status, JSON.stringify(r.body).slice(0, 200)).toBeGreaterThanOrEqual(400);
  expect(typeof r.body, `a problem document, not "${String(r.body).slice(0, 60)}"`).toBe('object');
  expect(String(r.body?.code ?? r.body?.detail ?? r.body?.title ?? '')).not.toBe('');
}

// opensDialog(page, button): a click opens a dialog; returns it
export async function opensDialog(page: Page, button: Locator) {
  await button.click();
  const d = page.locator('[role=dialog]:visible, dialog[open]').last();
  await expect(d).toBeVisible();
  return d;
}

// signInAgain completes the fresh sign-in every publish asks for (cold test 2, M10): the demo's sign-in, drawn inside the dialog or drawer that asked, then
// the publish goes on. A live dashboard signs in its own way, so there it only answers the dialog when one opens.
export async function signInAgain(page: Page) {
  const s = page.locator('#pacto-signin');
  if (LIVE && !(await s.waitFor({ state: 'visible', timeout: 3000 }).then(() => true, () => false))) return;
  await s.getByRole('button', { name: /^Sign in again/ }).click({ timeout: 15_000 });
  await expect(s).toBeHidden();
}
// publishes(page, button): click a publish button and sign in again, as every publish asks
// pickOwner(scope, team): the owner a new service names. A person on several teams has no owner default (/api/me owner,
// 0a22349c59), so the form starts on Choose one and a journey picks the team from the known teams (U04), as a person does;
// a form that already names an owner keeps it.
export async function pickOwner(scope: Locator, team = 'payments') {
  const o = scope.locator('[name="svc.owner"]');
  if (await o.count() && !(await o.inputValue())) await o.selectOption(team, { force: true });
}

export async function publishes(page: Page, button: Locator, o?: Parameters<Locator['click']>[0]) {
  await button.click(o);
  await signInAgain(page);
}

// acceptGates(dialog): once the confirm step has drawn, tick each gate Pacto cannot tell or that fails
// (cold test 7 C1): Approve stays disabled until each is ticked
export async function acceptGates(dlg: Locator) {
  await dlg.locator('[data-confirm], .btn.primary').first().waitFor();
  for (const b of await dlg.locator('[data-accept-gate]').all()) await b.check();
}

// offerFound (R17-12, RC101): offers a found offering the one way, the offer wizard with it picked (its old ?accept=1 address
// lands there): Choices and Where and who walked, the owner set when one is given, and the Review and publish's publish button
export async function offerFound(page: Page, name: string, { as = '', owner = '' }: { as?: string; owner?: string } = {}): Promise<Locator> {
  await open(page, `#/build/offer/${encodeURIComponent(name)}?accept=1`, { as });
  await expect(page).toHaveURL(new RegExp(`#/build/new\\?goal=offer&step=1&use=found%3A${name}`), { timeout: 15_000 });
  for (const step of [1, 2]) { await view(page).locator(`[data-cfnext="${step}"]`).click(); await settled(page); }
  if (owner) { const o = view(page).locator('[data-cff="owner"]'); await o.fill(owner); await o.blur(); }
  await view(page).locator('[data-cfnext="3"]').click(); await settled(page);
  return view(page).locator('[data-cf-publish]');
}

// offerFromInterface(page, name, choices?): Offer to teams from the demo's postgresql interface, walked to its signed
// Publish with cloudnativepg (it needs no platform value) and every environment: choices runs on the Choices step
// (W3 P3, D2). The pick names the draft after it, moved to a free name once Pacto read it is taken: the name is typed
// once that settled.
export async function offerFromInterface(page: Page, name: string, choices?: () => Promise<void>, { envs = true }: { envs?: boolean } = {}): Promise<string[]> {
  await open(page, '#/build/new?goal=offer&step=1', { as: 'pat' });
  await view(page).locator('[data-cftab="iface"]').click();
  await view(page).locator('[data-cfpick="iface|postgresql"]').click();
  const f = view(page).locator('[data-cff="name"]');
  await expect(f).not.toHaveValue('', { timeout: 20_000 }); await settled(page);
  await expect(async () => { await f.fill(name); await f.press('Tab'); await settled(page); await expect(f).toHaveValue(name, { timeout: 1500 }); }).toPass({ timeout: 20_000 });
  const next = async (n: number) => expect(async () => { await view(page).locator('[data-cfnext]').click(); await expect(page).toHaveURL(new RegExp(`step=${n}`), { timeout: 1500 }); }).toPass({ timeout: 30_000 });
  await next(2);
  await choices?.();
  await next(3);
  const ad = view(page).locator('[data-cfadapter="default"]');
  await expect.poll(() => ad.locator('option').count(), { timeout: 20_000 }).toBeGreaterThan(1);
  await ad.selectOption((await ad.locator('option', { hasText: /cloudnativepg/ }).first().getAttribute('value'))!, { force: true });
  const picked: string[] = [];
  if (envs) for (const b of await view(page).locator('[data-avail-on]:not([disabled])').all()) { picked.push((await b.textContent())!.replace(/^✓ /, '').trim()); if ((await b.getAttribute('aria-pressed')) !== 'true') await b.click(); }
  await next(4);
  return picked;
}
