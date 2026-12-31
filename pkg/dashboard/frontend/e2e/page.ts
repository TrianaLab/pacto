import { expect, type Page } from '@playwright/test';

/*
 * Readiness waits and touch checks the browser specs share. `page.ts`, not `*.spec.ts`, so Playwright does not collect
 * it as a test file. Every wait is on something the app itself reports, never on a guess at how long it takes.
 */

/**
 * appReady opens `path` and returns once the dashboard can answer: the wasm engine has resolved `window.__pactoReady`
 * (boot.js sets it, and every API call queues behind it) and the page has drawn its heading.
 */
export async function appReady(page: Page, path = '/'): Promise<void> {
  await page.goto(path);
  await page.evaluate(() => (window as unknown as { __pactoReady?: Promise<void> }).__pactoReady);
  await loaded(page);
}

/**
 * settle waits for the page to stop moving, so an audit samples it at rest: a fade's
 * mid-flight opacity transiently dips muted text below the AA ratio and reports a
 * contrast failure against a colour the reader never sees.
 *
 * Two consecutive quiet samples rather than one: a test gates on a heading, the list
 * under it arrives later, and an entrance that begins between the samples resets the
 * count. Every product animation is finite by design (an alarm pulses a few times, never
 * an infinite loop, precisely so this can be a real wait), so the
 * deadline is a backstop against a bug, not the normal path.
 */
export async function settle(page: Page): Promise<void> {
  const deadline = Date.now() + 6_000;
  const moving = () => page.evaluate(() => (document.getAnimations?.() ?? []).some((a) => a.playState === 'running'));
  let quiet = 0;
  while (quiet < 2 && Date.now() < deadline) {
    quiet = (await moving()) ? 0 : quiet + 1;
    await page.waitForTimeout(200); // the sampling interval, not a guess at an end
  }
}

/** The route has drawn its answer: a heading, and nothing still loading but what the page reads after it draws
 *  ([data-after-draw], Home's platform blocks). It checks
 *  every 25 ms: expect.poll's default steps (100, 250, 500, 1000 ms) rounded a
 *  route change up to the next step, so one route timed anywhere from 90 to 850 ms. */
export async function loaded(page: Page) {
  await expect(page.locator('h1').first()).toBeVisible({ timeout: 30_000 });
  await expect.poll(() => page.evaluate(() =>
    !document.querySelector('[aria-busy="true"]:not([data-after-draw], [data-after-draw] *)') &&
    ![...document.querySelectorAll('main *')].some((el) => /^Loading\b/.test((el.textContent ?? '').trim()) && (el as HTMLElement).offsetParent !== null && el.children.length === 0)),
  { timeout: 30_000, intervals: [25] }).toBe(true);
}

/**
 * touchProblems is the SPEC 23 touch rule: on a coarse pointer every visible control and
 * every link outside running text is at least 44x44px. A link inside a sentence keeps its
 * line (WCAG 2.5.8 exempts inline targets). It reports nothing on a fine pointer. min lowers the size for the
 * dashboard, which draws 32px controls: there it is WCAG 2.5.8's 24px. scope narrows it to one part of the page (the
 * demo story's chrome).
 */
export async function touchProblems(page: Page, min = 44, scope = 'body'): Promise<string[]> {
  return page.evaluate(([min, scope]) => {
    if (!matchMedia('(pointer: coarse)').matches) return [];
    const out: string[] = [];
    const hidden = (el: Element) => {
      // Behind an open modal dialog (the problem drill) the page is inert and covered: the reader sees only the dialog.
      const modal = document.querySelector('dialog:modal');
      if (modal && !modal.contains(el)) return true;
      for (let p: Element | null = el; p && p !== document.body; p = p.parentElement) {
        const cs = getComputedStyle(p);
        if (cs.display === 'none' || cs.visibility === 'hidden') return true;
        if (cs.position === 'absolute' && (cs.clip === 'rect(0px, 0px, 0px, 0px)' || cs.clipPath === 'inset(50%)')) return true;
        if (p.tagName === 'DETAILS' && !(p as HTMLDetailsElement).open && !el.closest('summary')) return true;
      }
      return false;
    };
    // In a sentence: an inline link whose nearest block also holds words of its own, or
    // a link in running text (a paragraph that is not a .go row of links, a caption).
    const inSentence = (a: Element) => {
      if (a.closest('p:not(.go), figcaption, .t-meta, .lead, .dist-scope')) return true;
      if (!/^inline$/.test(getComputedStyle(a).display)) return false;
      let blk = a.parentElement;
      while (blk && /^inline/.test(getComputedStyle(blk).display)) blk = blk.parentElement;
      return !!blk && (blk.textContent ?? '').replace(/\s+/g, '').length > (a.textContent ?? '').replace(/\s+/g, '').length;
    };
    const sel = 'a[href], button, select, input:not([type=hidden]):not([type=checkbox]):not([type=radio]), summary, [role=button]';
    for (const el of document.querySelectorAll(`${scope} :is(${sel})`)) {
      const r = el.getBoundingClientRect();
      if (!r.width || !r.height || hidden(el) || el.closest('[popover]:not(:popover-open), dialog:not([open])')) continue;
      if (el.tagName === 'A' && inSentence(el)) continue;
      if (r.width < min - 0.5 || r.height < min - 0.5) {
        const t = (el.textContent || el.getAttribute('aria-label') || '').trim().replace(/\s+/g, ' ').slice(0, 32);
        out.push(`a ${Math.round(r.width)}x${Math.round(r.height)}px touch target, under ${min}x${min}: <${el.tagName.toLowerCase()}> "${t}"`);
      }
    }
    return [...new Set(out)];
  }, [min, scope] as const);
}

/** storyAtRest waits until the demo story stops scrolling the window to keep what it points at in view, and no finite
 * animation runs: the coach fades in each time it moves beside its target, and a frame read mid-fade (axe's contrast)
 * reads its text over half its background. A looping animation (a spinner) never ends, so it is no movement to wait on. */
export async function storyAtRest(page: Page): Promise<void> {
  let y = -1;
  for (let still = 0, i = 0; still < 3 && i < 20; i++) {
    const now = await page.evaluate(() => (document.getAnimations().some((a) => a.playState === 'running' && a.effect?.getComputedTiming().iterations !== Infinity) ? -2 : scrollY));
    still = now === y && now !== -2 ? still + 1 : 0;
    y = now;
    await page.waitForTimeout(200); // the sampling interval, not a guess at an end
  }
}

/**
 * storyProblems is the demo story's rule that its chrome never covers what it points at: the coach line and the phone
 * thumb bar stay clear of the spotlit control, then of its result. An element taller than the room left above the
 * chrome needs only its top edge in that room. The story brings the element into view on each frame, detection and
 * window size, so the rule gives it a moment before it reports.
 */
export async function storyProblems(page: Page): Promise<string[]> {
  const read = () => page.evaluate(() => {
    const spot = document.querySelector('[data-testid="story-spotlight"]');
    if (!spot) return [];
    const PAD = 6; // Spotlight.svelte draws its outline 6px outside the element
    const s = spot.getBoundingClientRect();
    const el = { top: s.top + PAD, bottom: s.bottom - PAD, left: s.left + PAD, right: s.right - PAD };
    const chrome = [...document.querySelectorAll('[data-testid="story-coach"], [data-testid="story-thumb"]')]
      .filter((c) => getComputedStyle(c).display !== 'none' && c.getClientRects().length > 0);
    const fixed = chrome.filter((c) => getComputedStyle(c.closest('.dock') ?? c).position === 'fixed').map((c) => c.getBoundingClientRect().top);
    const room = Math.min(innerHeight, ...fixed);
    const out: string[] = [];
    if (el.bottom - el.top > room) {
      if (el.top < 0 || el.top >= room) out.push(`the spotlit element starts at ${Math.round(el.top)}px, outside the ${Math.round(room)}px above the story chrome`);
      return out;
    }
    for (const c of chrome) {
      const r = c.getBoundingClientRect();
      if (r.left < el.right && r.right > el.left && r.top < el.bottom && r.bottom > el.top) {
        out.push(`<${c.getAttribute('data-testid')}> (${Math.round(r.top)} to ${Math.round(r.bottom)}px) covers the spotlit element (${Math.round(el.top)} to ${Math.round(el.bottom)}px)`);
      }
    }
    return out;
  });
  if (!(await page.getByTestId('story-spotlight').count())) return [];
  await storyAtRest(page);
  let out = await read();
  for (let i = 0; i < 10 && out.length; i++) {
    await page.waitForTimeout(200);
    out = await read();
  }
  return out;
}

/**
 * spotProblems is the rule for every step of every demo (#600 M16 phase 12b): the element the story points at
 * ([data-story-target]) shows, unclipped by any box and inside the window; the topmost element at its centre is it or
 * inside it; the spotlight outlines it to within 2px; and the coach line never covers it. An element taller than the
 * room between the top bar and the coach's strip is held to its visible part.
 */
export async function spotProblems(page: Page, where: string): Promise<string[]> {
  return page.evaluate((where) => {
    const t = document.querySelector('[data-story-target]');
    const spot = document.querySelector('[data-testid="story-spotlight"]');
    const cs = getComputedStyle(document.documentElement);
    const top = parseFloat(cs.scrollPaddingTop) || 0, room = innerHeight - (parseFloat(cs.scrollPaddingBottom) || 0);
    if (!t) return [`${where}: no target`];
    if (!spot) {
      // why the story keeps it dark, so a failure on a runner names its cause (what covers or clips the target, or the room)
      const r = t.getBoundingClientRect();
      const hit = document.elementsFromPoint(r.left + r.width / 2, (Math.max(r.top, top) + Math.min(r.bottom, room)) / 2).find((e) => !e.closest('#pacto-story-root, .sx-coach-host'));
      let clip = '';
      for (let p = t.parentElement; p && p !== document.body && !clip; p = p.parentElement) {
        if (getComputedStyle(p).overflowY === 'visible') continue;
        const b = p.getBoundingClientRect();
        if (r.top < b.top - 1 || r.bottom > b.bottom + 1) clip = ` clipped by ${p.tagName.toLowerCase()}.${p.className} (${Math.round(b.top)} to ${Math.round(b.bottom)}px)`;
      }
      return [`${where}: no spotlight on <${t.tagName.toLowerCase()}> "${(t.textContent ?? '').trim().slice(0, 40)}" (${Math.round(r.top)} to ${Math.round(r.bottom)}px down, ${Math.round(r.left)} to ${Math.round(r.right)}px across, room ${Math.round(top)} to ${Math.round(room)}px of ${innerHeight}, top element <${hit?.tagName.toLowerCase()} class="${hit?.className}">, the story says ${document.documentElement.dataset.storyDark || 'nothing'})${clip}`];
    }
    const out: string[] = [];
    const r = t.getBoundingClientRect(), s = spot.getBoundingClientRect(), PAD = 6;
    const tall = r.height > room - top;
    const vis = { top: Math.max(r.top, top), bottom: Math.min(r.bottom, room) };
    if (!tall && (r.top < 0 || r.bottom > innerHeight + 1 || r.left < 0 || r.right > innerWidth + 1)) out.push(`${where}: the target (${Math.round(r.top)} to ${Math.round(r.bottom)}px) is outside the ${innerHeight}px window`);
    for (let p = t.parentElement; p && p !== document.body; p = p.parentElement) {
      if (getComputedStyle(p).overflowY === 'visible') continue;
      const b = p.getBoundingClientRect();
      if (vis.top < b.top - 1 || vis.bottom > b.bottom + 1) { out.push(`${where}: the target is clipped by ${p.tagName.toLowerCase()}.${p.className}`); break; }
    }
    const hit = document.elementsFromPoint(r.left + r.width / 2, (vis.top + vis.bottom) / 2).find((e) => !e.closest('#pacto-story-root, .sx-coach-host'));
    if (!hit || !(hit === t || t.contains(hit))) out.push(`${where}: <${hit?.tagName.toLowerCase()} class="${hit?.className}"> covers the target`);
    const want = tall ? { top: vis.top, h: vis.bottom - vis.top } : { top: r.top, h: r.height };
    if (Math.abs(s.top + PAD - want.top) > 2 || Math.abs(s.left + PAD - r.left) > 2 || Math.abs(s.width - 2 * PAD - r.width) > 2 || Math.abs(s.height - 2 * PAD - want.h) > 2) {
      out.push(`${where}: the spotlight (${Math.round(s.top + PAD)}+${Math.round(s.height - 2 * PAD)}px) is not on the target (${Math.round(want.top)}+${Math.round(want.h)}px)`);
    }
    const c = document.querySelector('[data-testid="story-coach"]')?.getBoundingClientRect();
    if (c && c.width && c.left < r.right && c.right > r.left && c.top < vis.bottom && c.bottom > vis.top) out.push(`${where}: the coach line covers the target`);
    return out;
  }, where);
}

// What the reader types where a demo's step asks for a name.
const TYPED: Record<string, string> = { 'request:pick': 'settlement-reports', 'environment:name': 'staging', 'offer:pick': 'jobs-queue' };

/**
 * walkDemo walks one demo the way a reader does: on each step it waits for the spotlight to rest, checks it
 * (spotProblems), then acts only on what the story points at, clicking a control or typing a name, until the step is
 * detected; a step that only shows something (a drawing, a sentence) waits. It checks the result the same way, presses
 * Next and returns the steps it walked, ending on the ending card. Problems are collected, never thrown mid-walk.
 */
export async function walkDemo(page: Page, id: string, problems: string[], shots?: string): Promise<string[]> {
  const T = 90_000;
  const frame = () => new URL(page.url()).searchParams.get('frame');
  const coach = page.getByTestId('story-coach');
  const next = coach.getByRole('button', { name: 'Next' });
  const spot = page.getByTestId('story-spotlight');
  await page.goto(id === 'fix' ? '/?story' : `/?story=${id}`);
  if (id === 'fix') await page.getByTestId('story-start').click({ timeout: 60_000 });
  const seen: string[] = [];
  for (let n = 0; n < 10; n++) {
    await expect.poll(frame, { timeout: 60_000 }).not.toMatch(/^(open|null)?$/);
    const f = frame()!;
    if (f === 'explore') break;
    seen.push(f);
    const check = async (phase: string) => {
      await expect(spot).toBeVisible({ timeout: T });
      await storyAtRest(page);
      let out = await spotProblems(page, `${id} ${f} ${phase}`);
      for (let i = 0; i < 10 && out.length; i++) { await page.waitForTimeout(200); out = await spotProblems(page, `${id} ${f} ${phase}`); }
      // a click that ended the step (the page moved on, the step is detected) leaves no next control to check
      if (phase.startsWith('target ') && (await next.isVisible())) return;
      problems.push(...out);
      if (shots) await page.screenshot({ path: `${shots}/${id}-${seen.length}-${f}-${phase}.png` });
    };
    await check('target');
    // a text field is typed into, even one that is a combobox (the service picker): a reader types a name, then picks it;
    // a box to tick (a gate the reader accepts) is clicked
    // a control still working on the reader's click (disabled, aria-busy: Discarding…) is watched, never clicked again: a
    // second click would land on whatever the step points at next (the changes bar, under it Review and publish)
    const kind = () => page.locator('[data-story-target]').evaluate((e) => (e.matches(':disabled, [aria-busy=true]') ? 'watch' : e.matches('input:not([type=button]):not([type=checkbox]):not([type=radio])') ? 'type' : e.matches('a[href], button, summary, [role=option], [role=combobox], input[type=checkbox], input[type=radio]') ? 'click' : 'watch')).catch(() => 'none');
    for (let i = 0; i < 6 && !(await next.isVisible()); i++) {
      const tag = await kind();
      if (tag === 'click') await page.locator('[data-story-target]').click();
      // a reader replaces what a field holds (a name Pacto proposed), then types
      else if (tag === 'type') { const t = page.locator('[data-story-target]'); await t.fill(''); await t.pressSequentially(TYPED[`${id}:${f}`] ?? '', { delay: 30 }); }
      else {
        // something to watch (a drawing, a sentence): the step is detected, or asks for a control once the page has one
        await expect.poll(async () => (await next.isVisible()) || (await kind()) === 'click', { timeout: T }).toBe(true);
        if (!(await next.isVisible())) await check(`target ${i + 2}`);
        continue;
      }
      // the step moves on to its next control, or is detected
      await page.waitForTimeout(300); // the sampling interval after a click, not a guess at an end
      await expect.poll(async () => (await next.isVisible()) || (await spot.isVisible()), { timeout: T }).toBe(true);
      if (!(await next.isVisible())) await check(`target ${i + 2}`);
    }
    await expect(next).toBeVisible({ timeout: T });
    // the result shows once the page has drawn it; a step whose result is gone (a page left behind) shows none
    if (await spot.waitFor({ state: 'visible', timeout: 5_000 }).then(() => true, () => false)) await check('result');
    await next.click();
    await expect.poll(frame, { timeout: T }).not.toBe(f);
  }
  await expect(page.getByTestId('story-ending')).toBeVisible({ timeout: T });
  return seen;
}

// The budgets are the reference machine's, where they were measured. As the Go budgets do
// (internal/testutil/budgetclock.go), each run times a fixed reference workload in the page
// (string building, hashing, sorting and JSON, the fastest of 15) and widens the boot budgets
// by how many times slower than REFERENCE_MS this machine runs it, clamped to [1, 4] and
// logged: a CI runner twice as slow gets twice the boot budget, a faster machine never a
// tighter one, and a regression of the engine's own boot still fails. The download is the
// throttled network's, never scaled. REFERENCE_MS: the reference machine, 2026-12-11.
// Measured on the reference machine on 2026-12-12 (the fastest of 15): desktop Chromium 7.6 ms, the iPhone WebKit 7.0 ms.
export const REFERENCE_MS = { desktop: 7.6, webkit: 7.0 } as const; // each engine runs the workload at its own speed
const MAX_FACTOR = 4;

/** How many times slower than the reference machine this one runs the reference workload, in [1, MAX_FACTOR]. */
export async function machineFactor(page: Page, engine: keyof typeof REFERENCE_MS): Promise<number> {
  const ref = REFERENCE_MS[engine];
  const ms = await page.evaluate(() => {
    let best = Infinity;
    for (let run = 0; run < 15; run++) {
      const t = performance.now();
      const recs: { key: string; hash: number }[] = [];
      for (let i = 0; i < 20000; i++) {
        const key = `domain-${i % 97}/service-${i}`;
        let h = 0x811c9dc5;
        for (let j = 0; j < key.length; j++) h = Math.imul(h ^ key.charCodeAt(j), 16777619);
        recs.push({ key, hash: h >>> 0 });
      }
      recs.sort((a, b) => a.hash - b.hash || (a.key < b.key ? -1 : 1));
      if (JSON.parse(JSON.stringify(recs)).length !== recs.length) throw new Error('reference workload');
      best = Math.min(best, performance.now() - t);
    }
    return best;
  });
  const factor = ref > 0 ? Math.min(Math.max(ms / ref, 1), MAX_FACTOR) : 1;
  console.log(`reference workload ${ms.toFixed(1)} ms (reference ${ref} ms): machine factor ${factor.toFixed(2)}`);
  return factor;
}
