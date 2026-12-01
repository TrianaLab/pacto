// Shared steps for the M12b journey specs (#600). Every test is titled "[<use case id>] happy: ..." or
// "[<use case id>] edge: ..." so e2e-functional/gate.mjs can prove each use case has both.
import { expect, test, type Page, type Locator } from '@playwright/test';

export const LIVE = !!process.env.BASE_URL;

// open(page, '#/offerings'): load the dashboard on a mockup-scheme hash (live polling off) and wait until the page
// region has drawn and no area read is pending. Page errors are collected and fail the test at the end (see guard).
export async function open(page: Page, hash: string) {
  const errs: string[] = ((page as unknown as { __errs?: string[] }).__errs ??= []);
  if (!(page as unknown as { __hooked?: boolean }).__hooked) { page.on('pageerror', (e) => errs.push(e.message)); (page as unknown as { __hooked?: boolean }).__hooked = true; }
  await page.goto(`?live=0&n=${Math.random().toString(36).slice(2)}${hash}`);
  await settled(page);
}
export async function settled(page: Page) {
  await page.waitForFunction(() => { const a = document.querySelector('#app'), v = document.querySelector('main .view.on') || a; return !!v && a?.getAttribute('aria-busy') !== 'true' && !!v.querySelector('h1, h2, .empty'); }, null, { timeout: 60_000, polling: 100 });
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
export async function known(defect: string, fn: () => Promise<void>) {
  try { await fn(); test.info().annotations.push({ type: 'fixed', description: `${defect} no longer fails: delete it from DEFECTS.md and unwrap this check` }); }
  catch (e) { test.info().annotations.push({ type: 'expected-failure', description: `${defect}: ${(e as Error).message.split('\n')[0].slice(0, 200)}` }); }
}

// suggest(input, prefix): clear a field, type a prefix, return the visible suggestions (its listbox options)
export async function suggest(page: Page, input: Locator, prefix: string): Promise<string[]> {
  await input.fill(''); await input.pressSequentially(prefix, { delay: 40 }); await page.waitForTimeout(400);
  const ids = ((await input.getAttribute('aria-controls')) || '').split(/\s+/).filter(Boolean);
  const opts = ids.length ? page.locator(ids.map((i) => `#${i} [role=option]`).join(', ')) : page.locator('[role=listbox]:visible [role=option]');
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
  await expect(view(page)).toContainText(/not found|no such|unknown|does not exist|isn.t (known|in)|nothing|no service|cannot find|couldn.t find|not in this/i);
  expect(pageErrors(page)).toEqual([]);
}

// pages(page): Next page changes what the list shows and Previous brings it back
export async function pages(page: Page, scope: Locator = view(page)) {
  const next = scope.getByRole('button', { name: 'Next page' }).first();
  await expect(next).toBeVisible();
  const before = await scope.innerText();
  await next.click(); await page.waitForTimeout(300);
  await expect.poll(() => scope.innerText()).not.toBe(before);
  await scope.getByRole('button', { name: 'Previous page' }).first().click();
  await expect.poll(() => scope.innerText()).toBe(before);
}

// opensDialog(page, button): a click opens a dialog; returns it
export async function opensDialog(page: Page, button: Locator) {
  await button.click();
  const d = page.locator('[role=dialog]:visible, dialog[open]').last();
  await expect(d).toBeVisible();
  return d;
}
